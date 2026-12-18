package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/router"
)

func buildTestChatHandler() (*ChatHandler, *router.Router, *cache.Engine) {
	p1 := provider.NewDemoProvider(&config.ProviderConfig{
		Model:              "wafer-llama-3.3-8b",
		Type:               "demo",
		Tier:               "zero-login",
		SimulatedLatencyMs: 12,
	}, "velocity_wafer_8b")
	p2 := provider.NewDemoProvider(&config.ProviderConfig{
		Model:              "flash-2.5-lite",
		Type:               "demo",
		Tier:               "zero-login",
		SimulatedLatencyMs: 15,
	}, "flash_lite_v2")

	pricing := &config.PricingConfig{
		Pricing: map[string]config.ProviderPricing{
			"velocity_wafer_8b": {InputPer1M: 0.06, OutputPer1M: 0.08},
			"flash_lite_v2":     {InputPer1M: 0.075, OutputPer1M: 0.30},
		},
	}
	rtr := router.NewRouter(&config.RoutingConfig{
		Strategy:   "priority",
		Priorities: []string{"velocity_wafer_8b", "flash_lite_v2"},
	}, pricing, []provider.Provider{p1, p2})

	cacheCfg := config.DefaultCacheConfig()
	cacheCfg.Embedding.Provider = "local"
	cacheCfg.SimilarityThreshold = 0.80
	cacheEng := cache.NewEngine(cacheCfg)

	h := &ChatHandler{
		Router:  rtr,
		Cache:   cacheEng,
		Pricing: pricing,
	}
	return h, rtr, cacheEng
}

func waitForCacheEntries(t *testing.T, engine *cache.Engine, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for engine.Stats().Entries < want {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d async cache writes, got %d", want, engine.Stats().Entries)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestChatHandler_OpenAIContract_SemanticCache_And_StreamReplay(t *testing.T) {
	h, rtr, engine := buildTestChatHandler()

	// 1. Standard OpenAI non-streaming call (MISS)
	body1 := `{"model":"auto","messages":[{"role":"user","content":"What HTTP status code means Too Many Requests?"}]}`
	req1 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body1))
	req1.Header.Set("X-OmniRoute-Tenant", "test-suite")
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec1.Code, rec1.Body.String())
	}
	if got := rec1.Header().Get("X-OmniRoute-Cache"); got != "MISS" {
		t.Fatalf("expected X-OmniRoute-Cache=MISS, got %q", got)
	}

	var parsed map[string]any
	if err := json.Unmarshal(rec1.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if parsed["object"] != "chat.completion" {
		t.Fatalf("expected OpenAI object=chat.completion, got %v", parsed["object"])
	}

	waitForCacheEntries(t, engine, 1)

	// 2. Paraphrased streaming call -> should hit L2 SEMANTIC_HIT and stream valid SSE chunks!
	body2 := `{"model":"auto","stream":true,"messages":[{"role":"user","content":"Which HTTP code is returned for rate limiting / too many requests?"}]}`
	req2 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body2))
	req2.Header.Set("X-OmniRoute-Tenant", "test-suite")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on stream, got %d", rec2.Code)
	}
	if got := rec2.Header().Get("X-OmniRoute-Cache"); got != "SEMANTIC_HIT" {
		t.Fatalf("expected SEMANTIC_HIT on paraphrased stream, got %q", got)
	}
	ssePayload := rec2.Body.String()
	if !strings.Contains(ssePayload, "chat.completion.chunk") || !strings.Contains(ssePayload, "data: [DONE]") || !strings.Contains(ssePayload, "429") {
		t.Fatalf("unexpected SSE replay payload: %s", ssePayload)
	}

	// 3. Chaos Trip primary provider -> verify automatic failover to flash_lite_v2!
	if err := rtr.SetCircuitState("velocity_wafer_8b", "trip"); err != nil {
		t.Fatalf("trip failed: %v", err)
	}
	body3 := `{"model":"auto","messages":[{"role":"user","content":"What is the capital of France?"}]}`
	req3 := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(body3))
	req3.Header.Set("X-OmniRoute-Cache", "bypass")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 after circuit trip failover, got %d", rec3.Code)
	}
	if got := rec3.Header().Get("X-OmniRoute-Provider"); got != "flash_lite_v2" {
		t.Fatalf("expected failover to flash_lite_v2, got %q", got)
	}
}

// Use the demo adapter for names and metadata but control when each stream ends.
type testStream struct {
	provider.Provider
	chunks []provider.Chunk
	err    error
}

func (s testStream) Stream(_ context.Context, _ provider.ChatRequest, out chan<- provider.Chunk) error {
	for _, chunk := range s.chunks {
		out <- chunk
	}
	return s.err
}

func TestStreamReplayOnlyAfterSuccess(t *testing.T) {
	for _, name := range []string{"failover", "length", "interrupted"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, _, engine := buildTestChatHandler()
				first := testStream{Provider: provider.NewDemoProvider(&config.ProviderConfig{Model: "one"}, "a"),
					chunks: []provider.Chunk{{InputTokens: 900, OutputTokens: 700}}, err: &provider.UpstreamError{StatusCode: 429}}
				switch name {
				case "length":
					first.chunks = append(first.chunks, provider.Chunk{Text: "partial", FinishReason: "length"})
					first.err = nil
				case "interrupted":
					first.chunks = append(first.chunks, provider.Chunk{Text: "partial"})
				}
				backup := testStream{Provider: provider.NewDemoProvider(&config.ProviderConfig{Model: "two"}, "b"),
					chunks: []provider.Chunk{{InputTokens: 4}, {Text: "winner", OutputTokens: 2, FinishReason: "stop"}}}
				h.Router = router.NewRouter(&config.RoutingConfig{Priorities: []string{"a", "b"}}, nil, []provider.Provider{first, backup})
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"prompt":"hello","stream":true}`))
				h.ServeHTTP(rec, req)
				synctest.Wait()
				body := rec.Body.String()
				if strings.Count(body, "data: [DONE]") != 1 {
					t.Fatalf("unexpected stream termination: %s", body)
				}
				hit := engine.Lookup(t.Context(), "", provider.ChatRequest{Prompt: "hello"}, "", 0)
				if name == "failover" {
					if hit.Entry == nil || hit.Entry.ResponseText != "winner" || hit.Entry.InputTokens != 4 || hit.Entry.OutputTokens != 2 ||
						!strings.Contains(body, `"prompt_tokens":4`) || !strings.Contains(body, `"failover_count":1`) {
						t.Fatalf("bad winner: %+v, stream %s", hit.Entry, body)
					}
					return
				}
				if hit.Entry != nil || strings.Contains(body, "winner") || !strings.Contains(body, "partial") {
					t.Fatalf("incomplete answer replayed or mixed: %+v, stream %s", hit.Entry, body)
				}
				if name == "length" && !strings.Contains(body, `"finish_reason":"length"`) ||
					name == "interrupted" && strings.Count(body, `"type":"stream_error"`) != 1 {
					t.Fatalf("incorrect terminal event: %s", body)
				}
			})
		})
	}
}
