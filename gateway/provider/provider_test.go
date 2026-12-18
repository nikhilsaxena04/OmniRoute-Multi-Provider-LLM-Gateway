package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nikhilsaxena04/omni-router/config"
)

func TestMessage_UnmarshalMultimodalArrayAndString(t *testing.T) {
	raw := `[
		{"role":"system","content":"Be concise."},
		{"role":"user","content":[{"type":"text","text":"Hello"},{"type":"text","text":"World"}]}
	]`
	var msgs []Message
	if err := json.Unmarshal([]byte(raw), &msgs); err != nil {
		t.Fatalf("failed to unmarshal multimodal messages: %v", err)
	}
	if len(msgs) != 2 || msgs[1].Content != "Hello\nWorld" {
		t.Fatalf("unexpected decoded messages: %+v", msgs)
	}
}

func TestClaudeAndGeminiNativeStreaming(t *testing.T) {
	// 1. Mock Anthropic SSE Server
	claudeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "secret-claude" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":11}}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Claude \"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"streams!\"}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":4}}\n\n")
		fmt.Fprint(w, "data: {\"type\":\"message_stop\"}\n\n")
	}))
	defer claudeSrv.Close()

	cp := NewClaudeProvider(&config.ProviderConfig{
		BaseURL: claudeSrv.URL,
		Model:   "claude-3-5-haiku-latest",
		APIKey:  "secret-claude",
		Type:    "claude",
	}, "claude_test")

	claudeOut := make(chan Chunk, 8)
	if err := cp.Stream(context.Background(), ChatRequest{Prompt: "hi"}, claudeOut); err != nil {
		t.Fatalf("claude stream failed: %v", err)
	}
	close(claudeOut)
	var claudeText string
	for c := range claudeOut {
		claudeText += c.Text
	}
	if claudeText != "Claude streams!" {
		t.Fatalf("unexpected claude stream text: %q", claudeText)
	}

	// 2. Mock Gemini SSE Server (verifies x-goog-api-key header, no URL key leak!)
	geminiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "" {
			t.Errorf("API key should not appear in Gemini URL query string")
		}
		if r.Header.Get("x-goog-api-key") != "secret-gemini" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Gemini \"}]}}]}\n\n")
		fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"streams!\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":9,\"candidatesTokenCount\":3}}\n\n")
	}))
	defer geminiSrv.Close()

	gp := NewGeminiProvider(&config.ProviderConfig{
		BaseURL: geminiSrv.URL,
		Model:   "gemini-2.5-flash",
		APIKey:  "secret-gemini",
		Type:    "gemini",
	}, "gemini_test")

	gemOut := make(chan Chunk, 8)
	if err := gp.Stream(context.Background(), ChatRequest{Prompt: "hi"}, gemOut); err != nil {
		t.Fatalf("gemini stream failed: %v", err)
	}
	close(gemOut)
	var gemText string
	for c := range gemOut {
		gemText += c.Text
	}
	if gemText != "Gemini streams!" {
		t.Fatalf("unexpected gemini stream text: %q", gemText)
	}
}
