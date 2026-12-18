package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

type OpenAIProvider struct {
	cfg    *config.ProviderConfig
	client *http.Client
	name   string
}

func NewOpenAIProvider(cfg *config.ProviderConfig, name string) *OpenAIProvider {
	return &OpenAIProvider{
		cfg:    cfg,
		client: NewPooledHTTPClient(cfg.TimeoutSeconds),
		name:   name,
	}
}

func (p *OpenAIProvider) Name() string                   { return p.name }
func (p *OpenAIProvider) Model() string                  { return p.cfg.Model }
func (p *OpenAIProvider) Config() *config.ProviderConfig { return p.cfg }

func (p *OpenAIProvider) buildPayload(req ChatRequest, stream bool) ([]byte, error) {
	msgs := req.NormalizedMessages()
	wireMsgs := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		wireMsgs = append(wireMsgs, map[string]string{
			"role":    m.Role,
			"content": m.Content,
		})
	}

	reqBody := map[string]any{
		"model":    p.cfg.Model,
		"messages": wireMsgs,
		"stream":   stream,
	}
	if req.Temperature != nil {
		reqBody["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		reqBody["max_tokens"] = *req.MaxTokens
	}
	if req.TopP != nil {
		reqBody["top_p"] = *req.TopP
	}
	if len(req.Stop) > 0 {
		reqBody["stop"] = req.Stop
	}
	if p.cfg.ReasoningEffort != "" {
		reqBody["reasoning_effort"] = p.cfg.ReasoningEffort
	}
	return json.Marshal(reqBody)
}

func (p *OpenAIProvider) endpointURL() string {
	base := strings.TrimRight(p.cfg.BaseURL, "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

func (p *OpenAIProvider) applyHeaders(httpReq *http.Request) {
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "OmniRoute-Gateway/1.0")
	if p.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	if strings.Contains(p.cfg.BaseURL, "openrouter.ai") {
		httpReq.Header.Set("HTTP-Referer", "https://github.com/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway")
		httpReq.Header.Set("X-Title", "OmniRoute LLM Gateway")
	}
}

func (p *OpenAIProvider) Complete(ctx context.Context, req ChatRequest) (*Response, error) {
	if p.cfg.InitialResponseTimeoutMs > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(p.cfg.InitialResponseTimeoutMs)*time.Millisecond)
		defer cancel()
	}
	bodyData, err := p.buildPayload(req, false)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL(), bytes.NewReader(bodyData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	p.applyHeaders(httpReq)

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
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("no choices returned in response")
	}

	inTok := result.Usage.PromptTokens
	outTok := result.Usage.CompletionTokens
	text := result.Choices[0].Message.Content
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("%s returned empty completion", p.name)
	}
	if inTok == 0 {
		inTok = EstimateTokens(req.LastUserPrompt())
	}
	if outTok == 0 {
		outTok = EstimateTokens(text)
	}
	modelName := result.Model
	if modelName == "" {
		modelName = p.cfg.Model
	}
	finish := result.Choices[0].FinishReason
	if finish == "" {
		finish = "stop"
	}

	return &Response{
		Text:         text,
		InputTokens:  inTok,
		OutputTokens: outTok,
		Provider:     p.name,
		Model:        modelName,
		FinishReason: finish,
	}, nil
}

var errFirstTextTimeout = errors.New("timed out waiting for first stream text")

func (p *OpenAIProvider) Stream(ctx context.Context, req ChatRequest, out chan<- Chunk) (resultErr error) {
	var firstTextTimer *time.Timer
	if p.cfg.InitialResponseTimeoutMs > 0 {
		attemptCtx, cancel := context.WithCancelCause(ctx)
		ctx = attemptCtx
		firstTextTimer = time.AfterFunc(time.Duration(p.cfg.InitialResponseTimeoutMs)*time.Millisecond, func() {
			cancel(errFirstTextTimeout)
		})
		defer func() {
			firstTextTimer.Stop()
			if context.Cause(attemptCtx) == errFirstTextTimeout {
				resultErr = errFirstTextTimeout
			}
			cancel(nil)
		}()
	}
	bodyData, err := p.buildPayload(req, true)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpointURL(), bytes.NewReader(bodyData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	p.applyHeaders(httpReq)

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
	emittedText, finished := false, false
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
		if dataStr == "" {
			continue
		}
		if dataStr == "[DONE]" {
			finished = true
			break
		}

		var chunk struct {
			Error   json.RawMessage `json:"error"`
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}

		if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
			return fmt.Errorf("invalid %s stream event: %w", p.name, err)
		}
		if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
			return fmt.Errorf("%s returned a stream error", p.name)
		}

		var c Chunk
		if len(chunk.Choices) > 0 {
			c.Text = chunk.Choices[0].Delta.Content
			c.FinishReason = chunk.Choices[0].FinishReason
			finished = finished || c.FinishReason != ""
		}
		if chunk.Usage != nil {
			c.InputTokens = chunk.Usage.PromptTokens
			c.OutputTokens = chunk.Usage.CompletionTokens
		}
		if c.Text != "" && !emittedText {
			if firstTextTimer != nil && !firstTextTimer.Stop() {
				return errFirstTextTimeout
			}
			emittedText = true
		}
		if c.Text != "" || c.InputTokens > 0 || c.OutputTokens > 0 || c.FinishReason != "" {
			select {
			case out <- c:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading stream: %w", err)
	}
	if !emittedText {
		return fmt.Errorf("%s stream ended without emitting content", p.name)
	}
	if !finished {
		return fmt.Errorf("%s stream ended before completion", p.name)
	}
	return nil
}
