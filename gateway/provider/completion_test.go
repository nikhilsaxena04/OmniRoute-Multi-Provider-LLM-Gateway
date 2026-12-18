package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
)

// Exercise the real adapters without opening sockets or using provider keys.
type fixtureTransport string

func (body fixtureTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
}

func TestProviderCompletionBoundaries(t *testing.T) {
	cfg := &config.ProviderConfig{BaseURL: "https://fixture.invalid", Model: "test"}
	openAI := NewOpenAIProvider(cfg, "openai")
	claude := NewClaudeProvider(cfg, "claude")
	gemini := NewGeminiProvider(cfg, "gemini")
	for _, tc := range []struct {
		p               Provider
		client          *http.Client
		json, text, end string
	}{
		{openAI, openAI.client,
			`{"choices":[{"message":{"content":"part"},"finish_reason":"length"}]}`,
			`{"choices":[{"delta":{"content":"part"}}]}`,
			"data: {\"choices\":[{\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n"},
		{claude, claude.client,
			`{"content":[{"text":"part"}],"stop_reason":"max_tokens"}`,
			`{"type":"content_block_delta","delta":{"text":"part"}}`,
			"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"max_tokens\"}}\n\ndata: {\"type\":\"message_stop\"}\n\n"},
		{gemini, gemini.client,
			`{"candidates":[{"content":{"parts":[{"text":"part"}]},"finishReason":"MAX_TOKENS"}]}`,
			`{"candidates":[{"content":{"parts":[{"text":"part"}]}}]}`,
			"data: {\"candidates\":[{\"finishReason\":\"MAX_TOKENS\"}]}\n\n"},
	} {
		t.Run(tc.p.Name(), func(t *testing.T) {
			req := ChatRequest{Prompt: "test"}
			tc.client.Transport = fixtureTransport(tc.json)
			resp, err := tc.p.Complete(t.Context(), req)
			if err != nil || resp.Text != "part" || resp.FinishReason != "length" {
				t.Errorf("unexpected completion: %+v err=%v", resp, err)
			}
			req.Stream = true
			for _, end := range []string{tc.end, "", "data: {broken\n\n" + tc.end, "data: {\"type\":\"error\",\"error\":{}}\n\n" + tc.end} {
				tc.client.Transport = fixtureTransport("data: " + tc.text + "\n\n" + end)
				out := make(chan Chunk, 8)
				err := tc.p.Stream(context.Background(), req, out)
				close(out)
				if end != tc.end {
					if err == nil {
						t.Errorf("accepted incomplete stream ending %q", end)
					}
					continue
				}
				var text, finish string
				for chunk := range out {
					text += chunk.Text
					finish += chunk.FinishReason
				}
				if err != nil || text != "part" || finish != "length" {
					t.Errorf("stream text=%q finish=%q err=%v", text, finish, err)
				}
			}
		})
	}
}

type responseTransport func(*http.Request) (*http.Response, error)

func (transport responseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestOpenAIInitialResponseTimeoutBeforeText(t *testing.T) {
	p := NewOpenAIProvider(&config.ProviderConfig{
		BaseURL: "https://fixture.invalid", Model: "test", InitialResponseTimeoutMs: 25,
	}, "pollinations_live")
	p.client.Transport = responseTransport(func(req *http.Request) (*http.Response, error) {
		reader, writer := io.Pipe()
		go func() {
			// A role or usage event must leave the first-text timer running.
			_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
			<-req.Context().Done()
			_ = writer.CloseWithError(req.Context().Err())
		}()
		return &http.Response{StatusCode: http.StatusOK, Body: reader}, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err := p.Stream(ctx, ChatRequest{Prompt: "test"}, make(chan Chunk, 4))
	if err != errFirstTextTimeout || !IsRetryableError(err) {
		t.Fatalf("expected retryable initial response timeout, got %v", err)
	}
}
