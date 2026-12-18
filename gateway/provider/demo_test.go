package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/nikhilsaxena04/omni-router/config"
)

func TestDemoProvider_GreetingsWordBoundariesAndUTF8(t *testing.T) {
	fast := NewDemoProvider(&config.ProviderConfig{
		Type:               "demo",
		Model:              "omni-demo-fast",
		SimulatedLatencyMs: 5,
	}, "velocity_wafer_8b")

	for _, greet := range []string{"hola amigo", "hi", "hey!", "yo"} {
		resp, err := fast.Complete(context.Background(), ChatRequest{Prompt: greet})
		if err != nil {
			t.Fatalf("greeting %q failed: %v", greet, err)
		}
		if strings.Contains(resp.Text, "velocity_wafer_8b") || strings.Contains(resp.Text, "keyless simulator") {
			t.Fatalf("expected direct greeting for %q, got %q", greet, resp.Text)
		}
	}

	// Regression: short triggers and code/long prompts must not falsely trigger greetings or substring hits.
	falsePositives := []string{
		"Why is shopping online slower on Mondays?",
		"What did they say about database locks?",
		"How does customer support work?",
		"Which city is farthest north?",
		"How do you bake a sponge cake?",
		"```go\nfunc main() { fmt.Println(\"hi\") }\n```",
		"How do I say hello in Japanese when meeting a colleague?",
	}
	for _, prompt := range falsePositives {
		resp, err := fast.Complete(context.Background(), ChatRequest{Prompt: prompt})
		if err != nil {
			t.Fatalf("prompt %q failed: %v", prompt, err)
		}
		if !strings.Contains(resp.Text, "keyless simulator") {
			t.Fatalf("false positive trigger hit for %q: got %q", prompt, resp.Text)
		}
	}

	// Regression: multi-byte emoji truncation must stay valid UTF-8.
	utf8Prompt := "a" + strings.Repeat("🧪", 40)
	utf8Resp, err := fast.Complete(context.Background(), ChatRequest{Prompt: utf8Prompt})
	if err != nil {
		t.Fatalf("utf8 prompt failed: %v", err)
	}
	if !utf8.ValidString(utf8Resp.Text) {
		t.Fatalf("truncated demo response produced invalid UTF-8: %q", utf8Resp.Text)
	}
}

func TestOpenAIProvider_RejectsEmptyCompletionAndEmptyStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: [DONE]\n\n"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"m1","choices":[{"message":{"content":"   "}}]}`))
	}))
	defer srv.Close()

	p := NewOpenAIProvider(&config.ProviderConfig{
		Type:           "openai",
		BaseURL:        srv.URL,
		Model:          "m1",
		TimeoutSeconds: 5,
	}, "test_openai")

	if _, err := p.Complete(context.Background(), ChatRequest{Prompt: "hello"}); err == nil {
		t.Fatalf("expected error on whitespace-only completion")
	}

	ch := make(chan Chunk, 4)
	if err := p.Stream(context.Background(), ChatRequest{Prompt: "hello", Stream: true}, ch); err == nil {
		t.Fatalf("expected error on empty SSE stream")
	}

	err := NewUpstreamError("pollinations_live", 402, strings.NewReader(`{"status":402,"success":false,"error":{"code":"FREE_LIMIT","message":"Free limit reached: 1 reply every 15s"}}`))
	if !strings.Contains(err.Error(), "HTTP 402: Free limit reached") || strings.Contains(err.Error(), `"FREE_LIMIT"`) {
		t.Fatalf("expected clean extracted upstream error message, got %q", err.Error())
	}

	model400 := NewUpstreamError("pollinations_live", http.StatusBadRequest, strings.NewReader(`{"error":{"message":"Invalid model or alias"}}`))
	if !IsRetryableError(model400) {
		t.Fatalf("expected model/alias 400 to trigger failover")
	}
	parameter400 := NewUpstreamError("pollinations_live", http.StatusBadRequest, strings.NewReader(`{"error":{"message":"temperature unsupported by this model"}}`))
	if IsRetryableError(parameter400) {
		t.Fatal("a parameter error mentioning the model must not retry")
	}
	prompt400 := NewUpstreamError("pollinations_live", http.StatusBadRequest, strings.NewReader(`{"error":{"message":"messages must be non-empty"}}`))
	if IsRetryableError(prompt400) {
		t.Fatalf("expected malformed client prompt 400 not to retry")
	}
}
