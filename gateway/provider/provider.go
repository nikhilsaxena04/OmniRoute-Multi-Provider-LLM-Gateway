package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

// Message represents a single OpenAI-compatible conversation turn.
// Content unmarshals both plain strings and OpenAI multimodal content part arrays.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (m *Message) UnmarshalJSON(data []byte) error {
	var raw struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	m.Role = raw.Role
	if len(raw.Content) == 0 || string(raw.Content) == "null" {
		m.Content = ""
		return nil
	}
	// Case 1: standard string content
	var str string
	if err := json.Unmarshal(raw.Content, &str); err == nil {
		m.Content = str
		return nil
	}
	// Case 2: array of content blocks [{"type":"text","text":"..."}]
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw.Content, &parts); err == nil {
		var sb strings.Builder
		for _, p := range parts {
			if p.Text != "" {
				if sb.Len() > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(p.Text)
			}
		}
		m.Content = sb.String()
		return nil
	}
	return fmt.Errorf("unsupported message content format")
}

// ChatRequest is the canonical internal request supporting both OpenAI SDKs and legacy {"prompt": "..."} payloads.
type ChatRequest struct {
	Model       string    `json:"model,omitempty"`
	Messages    []Message `json:"messages,omitempty"`
	Prompt      string    `json:"prompt,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	TopP        *float64  `json:"top_p,omitempty"`
	Stop        []string  `json:"stop,omitempty"`
	User        string    `json:"user,omitempty"`
}

// NormalizedMessages converts legacy prompt payloads into standard user messages.
func (r *ChatRequest) NormalizedMessages() []Message {
	if len(r.Messages) > 0 {
		out := make([]Message, 0, len(r.Messages))
		for _, m := range r.Messages {
			role := strings.ToLower(strings.TrimSpace(m.Role))
			if role == "" {
				role = "user"
			}
			out = append(out, Message{
				Role:    role,
				Content: m.Content,
			})
		}
		return out
	}
	if strings.TrimSpace(r.Prompt) != "" {
		return []Message{{Role: "user", Content: r.Prompt}}
	}
	return nil
}

// SystemPrompt concatenates all system/developer messages.
func (r *ChatRequest) SystemPrompt() string {
	var parts []string
	for _, m := range r.NormalizedMessages() {
		if m.Role == "system" || m.Role == "developer" {
			if strings.TrimSpace(m.Content) != "" {
				parts = append(parts, strings.TrimSpace(m.Content))
			}
		}
	}
	return strings.Join(parts, "\n")
}

// LastUserPrompt returns the final user turn (or concatenated non-system text) for logging & semantic embedding.
func (r *ChatRequest) LastUserPrompt() string {
	msgs := r.NormalizedMessages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == "user" && strings.TrimSpace(msgs[i].Content) != "" {
			return msgs[i].Content
		}
	}
	if len(msgs) > 0 {
		return msgs[len(msgs)-1].Content
	}
	return r.Prompt
}

// Translate native stop reasons for the OpenAI response and cache policy.
// Preserve unknown reasons so they cannot be replayed as completed answers.
func normalizeFinishReason(reason string) string {
	switch reason {
	case "", "end_turn", "stop_sequence", "STOP":
		return "stop"
	case "max_tokens", "MAX_TOKENS":
		return "length"
	case "refusal", "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return "content_filter"
	default:
		return reason
	}
}

type Response struct {
	Text          string  `json:"Text"`
	InputTokens   int     `json:"InputTokens"`
	OutputTokens  int     `json:"OutputTokens"`
	Cost          float64 `json:"Cost"`
	Provider      string  `json:"Provider"`
	Model         string  `json:"Model,omitempty"`
	FinishReason  string  `json:"FinishReason,omitempty"`
	FailoverCount int     `json:"FailoverCount,omitempty"`
}

type Chunk struct {
	Text         string
	InputTokens  int
	OutputTokens int
	FinishReason string
}

// Provider is the unified upstream LLM adapter contract.
// IMPORTANT: Stream implementations MUST NOT close `out`; the caller (Router) owns closing `out`
// so pre-first-byte failovers can seamlessly retry the next healthy provider on the same channel.
type Provider interface {
	Name() string
	Model() string
	Config() *config.ProviderConfig
	Complete(ctx context.Context, req ChatRequest) (*Response, error)
	Stream(ctx context.Context, req ChatRequest, out chan<- Chunk) error
}

// UpstreamError wraps HTTP errors from LLM providers with retryability metadata.
type UpstreamError struct {
	Provider   string
	StatusCode int
	Body       string
}

func (e *UpstreamError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s returned HTTP %d: %s", e.Provider, e.StatusCode, e.Body)
	}
	return fmt.Sprintf("%s returned HTTP %d", e.Provider, e.StatusCode)
}

// Retryable returns true when the router should record a circuit failure and fail over to the next provider.
func (e *UpstreamError) Retryable() bool {
	// 400 / 413 / 422 usually indicate invalid client prompt parameters rather than provider health,
	// unless an upstream rejects its own configured model/alias or returns 401/402/403/404/408/409/429/5xx.
	switch e.StatusCode {
	case http.StatusBadRequest:
		lower := strings.ToLower(e.Body)
		for _, rejection := range []string{"invalid model", "invalid alias", "unknown model", "unknown alias", "model not found", "deployment not found"} {
			if strings.HasPrefix(lower, rejection) {
				return true
			}
		}
		return false
	case http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return false
	default:
		return true
	}
}

func IsRetryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var upErr *UpstreamError
	if errors.As(err, &upErr) {
		return upErr.Retryable()
	}
	return true
}

func NewUpstreamError(providerName string, statusCode int, body io.Reader) error {
	var snippet string
	if body != nil {
		buf, _ := io.ReadAll(io.LimitReader(body, 1024))
		snippet = extractUpstreamErrorMessage(buf)
	}
	return &UpstreamError{
		Provider:   providerName,
		StatusCode: statusCode,
		Body:       snippet,
	}
}

func extractUpstreamErrorMessage(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	var obj struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  string          `json:"detail"`
	}
	if json.Unmarshal([]byte(trimmed), &obj) == nil {
		if len(obj.Error) > 0 {
			var errStr string
			if json.Unmarshal(obj.Error, &errStr) == nil && strings.TrimSpace(errStr) != "" {
				return truncateUTF8(strings.TrimSpace(errStr), 240)
			}
			var nested struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(obj.Error, &nested) == nil && strings.TrimSpace(nested.Message) != "" {
				return truncateUTF8(strings.TrimSpace(nested.Message), 240)
			}
		}
		if strings.TrimSpace(obj.Message) != "" {
			return truncateUTF8(strings.TrimSpace(obj.Message), 240)
		}
		if strings.TrimSpace(obj.Detail) != "" {
			return truncateUTF8(strings.TrimSpace(obj.Detail), 240)
		}
	}
	clean := strings.TrimSpace(strings.ReplaceAll(trimmed, "\n", " "))
	return truncateUTF8(clean, 240)
}

func truncateUTF8(s string, maxRunes int) string {
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i] + "..."
		}
		count++
	}
	return s
}

func NewPooledHTTPClient(timeoutSeconds int) *http.Client {
	headerTimeout := 45 * time.Second
	if timeoutSeconds > 0 {
		headerTimeout = time.Duration(timeoutSeconds) * time.Second
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: headerTimeout,
	}
	return &http.Client{Transport: transport}
}

// EstimateTokens provides a fast fallback token estimate (~4 chars/token) when an upstream omits usage in SSE.
func EstimateTokens(text string) int {
	n := len(strings.TrimSpace(text))
	if n == 0 {
		return 0
	}
	est := (n + 3) / 4
	if est < 1 {
		return 1
	}
	return est
}
