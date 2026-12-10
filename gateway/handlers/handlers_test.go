package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

func TestChatHandler_OpenAIContract_SemanticCache_And_StreamReplay(t *testing.T) {
	h, rtr, _ := buildTestChatHandler()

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

	// Wait briefly for async cache commit
	time.Sleep(25 * time.Millisecond)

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
