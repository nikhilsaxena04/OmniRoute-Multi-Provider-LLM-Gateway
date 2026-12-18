package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/nikhilsaxena04/omni-router/config"
)

type ClaudeProvider struct {
	cfg    *config.ProviderConfig
	client *http.Client
	name   string
}

func NewClaudeProvider(cfg *config.ProviderConfig, name string) *ClaudeProvider {
	return &ClaudeProvider{
		cfg:    cfg,
		client: NewPooledHTTPClient(cfg.TimeoutSeconds),
		name:   name,
	}
}

func (p *ClaudeProvider) Name() string                   { return p.name }
func (p *ClaudeProvider) Model() string                  { return p.cfg.Model }
func (p *ClaudeProvider) Config() *config.ProviderConfig { return p.cfg }

func (p *ClaudeProvider) buildPayload(req ChatRequest, stream bool) ([]byte, error) {
	systemText := req.SystemPrompt()
	var turns []map[string]string
	for _, m := range req.NormalizedMessages() {
		if m.Role == "system" || m.Role == "developer" {
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "assistant"
		}
		turns = append(turns, map[string]string{
			"role":    role,
			"content": m.Content,
		})
	}
	if len(turns) == 0 {
		turns = []map[string]string{{"role": "user", "content": req.LastUserPrompt()}}
	}

	maxTokens := 2048
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		maxTokens = *req.MaxTokens
	}

	reqBody := map[string]any{
		"model":      p.cfg.Model,
		"max_tokens": maxTokens,
		"messages":   turns,
		"stream":     stream,
	}
	if systemText != "" {
		reqBody["system"] = systemText
	}
	if req.Temperature != nil {
		reqBody["temperature"] = *req.Temperature
	}
	if req.TopP != nil {
		reqBody["top_p"] = *req.TopP
	}
	if len(req.Stop) > 0 {
		reqBody["stop_sequences"] = req.Stop
	}
	return json.Marshal(reqBody)
}

func (p *ClaudeProvider) Complete(ctx context.Context, req ChatRequest) (*Response, error) {
	bodyData, err := p.buildPayload(req, false)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/messages", strings.TrimRight(p.cfg.BaseURL, "/"))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, NewUpstreamError(p.name, resp.StatusCode, resp.Body)
	}

	var result struct {
		Model   string `json:"model"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	if len(result.Content) == 0 {
		return nil, fmt.Errorf("no content returned in response")
	}

	var sb strings.Builder
	for _, block := range result.Content {
		sb.WriteString(block.Text)
	}

	modelName := result.Model
	if modelName == "" {
		modelName = p.cfg.Model
	}

	return &Response{
		Text:         sb.String(),
		InputTokens:  result.Usage.InputTokens,
		OutputTokens: result.Usage.OutputTokens,
		Provider:     p.name,
		Model:        modelName,
		FinishReason: normalizeFinishReason(result.StopReason),
	}, nil
}

func (p *ClaudeProvider) Stream(ctx context.Context, req ChatRequest, out chan<- Chunk) error {
	bodyData, err := p.buildPayload(req, true)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/messages", strings.TrimRight(p.cfg.BaseURL, "/"))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", p.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", "2023-06-01")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return NewUpstreamError(p.name, resp.StatusCode, resp.Body)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "" || dataStr == "[DONE]" {
			continue
		}

		var ev struct {
			Type    string `json:"type"`
			Message *struct {
				Usage struct {
					InputTokens  int `json:"input_tokens"`
					OutputTokens int `json:"output_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Delta *struct {
				StopReason string `json:"stop_reason"`
				Type       string `json:"type"`
				Text       string `json:"text"`
			} `json:"delta"`
			Usage *struct {
				OutputTokens int `json:"output_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(dataStr), &ev); err != nil {
			return fmt.Errorf("invalid claude stream event: %w", err)
		}

		switch ev.Type {
		case "error":
			return fmt.Errorf("claude returned a stream error")
		case "message_start":
			if ev.Message != nil && ev.Message.Usage.InputTokens > 0 {
				select {
				case out <- Chunk{InputTokens: ev.Message.Usage.InputTokens}:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		case "content_block_delta":
			if ev.Delta != nil && ev.Delta.Text != "" {
				select {
				case out <- Chunk{Text: ev.Delta.Text}:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		case "message_delta":
			var finish string
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				finish = normalizeFinishReason(ev.Delta.StopReason)
			}
			outTok := 0
			if ev.Usage != nil {
				outTok = ev.Usage.OutputTokens
			}
			select {
			case out <- Chunk{OutputTokens: outTok, FinishReason: finish}:
			case <-ctx.Done():
				return ctx.Err()
			}
		case "message_stop":
			return nil
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading claude stream: %w", err)
	}
	return fmt.Errorf("claude stream ended before message_stop")
}
