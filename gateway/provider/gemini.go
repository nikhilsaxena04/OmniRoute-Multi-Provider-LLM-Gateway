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

type GeminiProvider struct {
	cfg    *config.ProviderConfig
	client *http.Client
	name   string
}

func NewGeminiProvider(cfg *config.ProviderConfig, name string) *GeminiProvider {
	return &GeminiProvider{
		cfg:    cfg,
		client: NewPooledHTTPClient(cfg.TimeoutSeconds),
		name:   name,
	}
}

func (p *GeminiProvider) Name() string                   { return p.name }
func (p *GeminiProvider) Model() string                  { return p.cfg.Model }
func (p *GeminiProvider) Config() *config.ProviderConfig { return p.cfg }

func (p *GeminiProvider) buildPayload(req ChatRequest) ([]byte, error) {
	systemText := req.SystemPrompt()
	var contents []map[string]any
	for _, m := range req.NormalizedMessages() {
		if m.Role == "system" || m.Role == "developer" {
			continue
		}
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		contents = append(contents, map[string]any{
			"role": role,
			"parts": []map[string]string{
				{"text": m.Content},
			},
		})
	}
	if len(contents) == 0 {
		contents = []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": req.LastUserPrompt()}},
			},
		}
	}

	reqBody := map[string]any{
		"contents": contents,
	}
	if systemText != "" {
		reqBody["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": systemText}},
		}
	}

	genCfg := map[string]any{}
	if req.Temperature != nil {
		genCfg["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil && *req.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = *req.MaxTokens
	}
	if req.TopP != nil {
		genCfg["topP"] = *req.TopP
	}
	if len(req.Stop) > 0 {
		genCfg["stopSequences"] = req.Stop
	}
	if len(genCfg) > 0 {
		reqBody["generationConfig"] = genCfg
	}

	return json.Marshal(reqBody)
}

func (p *GeminiProvider) Complete(ctx context.Context, req ChatRequest) (*Response, error) {
	bodyData, err := p.buildPayload(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Pass key via x-goog-api-key header instead of URL query string so keys never leak in error logs
	url := fmt.Sprintf("%s/models/%s:generateContent", strings.TrimRight(p.cfg.BaseURL, "/"), p.cfg.Model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", p.cfg.APIKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, NewUpstreamError(p.name, resp.StatusCode, resp.Body)
	}

	var result struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return nil, fmt.Errorf("no content returned in response")
	}

	var sb strings.Builder
	for _, part := range result.Candidates[0].Content.Parts {
		sb.WriteString(part.Text)
	}

	return &Response{
		Text:         sb.String(),
		InputTokens:  result.UsageMetadata.PromptTokenCount,
		OutputTokens: result.UsageMetadata.CandidatesTokenCount,
		Provider:     p.name,
		Model:        p.cfg.Model,
		FinishReason: normalizeFinishReason(result.Candidates[0].FinishReason),
	}, nil
}

func (p *GeminiProvider) Stream(ctx context.Context, req ChatRequest, out chan<- Chunk) error {
	bodyData, err := p.buildPayload(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/models/%s:streamGenerateContent?alt=sse", strings.TrimRight(p.cfg.BaseURL, "/"), p.cfg.Model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyData))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", p.cfg.APIKey)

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
	finished := false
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

		var ev struct {
			Error      json.RawMessage `json:"error"`
			Candidates []struct {
				FinishReason string `json:"finishReason"`
				Content      struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata *struct {
				PromptTokenCount     int `json:"promptTokenCount"`
				CandidatesTokenCount int `json:"candidatesTokenCount"`
			} `json:"usageMetadata"`
		}
		if err := json.Unmarshal([]byte(dataStr), &ev); err != nil {
			return fmt.Errorf("invalid gemini stream event: %w", err)
		}
		if len(ev.Error) > 0 && string(ev.Error) != "null" {
			return fmt.Errorf("gemini returned a stream error")
		}

		var c Chunk
		if len(ev.Candidates) > 0 {
			if reason := ev.Candidates[0].FinishReason; reason != "" {
				finished = true
				c.FinishReason = normalizeFinishReason(reason)
			}
			for _, part := range ev.Candidates[0].Content.Parts {
				c.Text += part.Text
			}
		}
		if ev.UsageMetadata != nil {
			c.InputTokens = ev.UsageMetadata.PromptTokenCount
			c.OutputTokens = ev.UsageMetadata.CandidatesTokenCount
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
		return fmt.Errorf("error reading gemini stream: %w", err)
	}
	if !finished {
		return fmt.Errorf("gemini stream ended before completion")
	}
	return nil
}
