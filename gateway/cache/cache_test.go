package cache

import (
	"context"
	"testing"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
)

func newTestCacheEngine() *Engine {
	cfg := config.DefaultCacheConfig()
	cfg.Embedding.Provider = "local"
	cfg.SimilarityThreshold = 0.80
	return NewEngine(cfg)
}

func TestTwoTierCache_ExactAndSemanticParaphrase(t *testing.T) {
	eng := newTestCacheEngine()
	ctx := context.Background()

	seedReq := provider.ChatRequest{
		Model: "auto",
		Messages: []provider.Message{
			{Role: "system", Content: "Answer concisely."},
			{Role: "user", Content: "What HTTP status code means 'Too Many Requests'?"},
		},
	}

	// 1. Cold lookup -> MISS
	miss := eng.Lookup(ctx, "tenant-a", seedReq, "", 0)
	if miss.Outcome != OutcomeMiss {
		t.Fatalf("expected initial MISS, got %s", miss.Outcome)
	}

	// Store upstream response
	eng.Store(ctx, "tenant-a", seedReq, "", &provider.Response{
		Text:         "HTTP 429 means Too Many Requests.",
		InputTokens:  12,
		OutputTokens: 8,
		Cost:         0.00015,
		Provider:     "velocity_wafer_8b",
		Model:        "wafer-llama-3.3-8b",
	})

	// 2. Identical repeat -> L1 EXACT_HIT
	exact := eng.Lookup(ctx, "tenant-a", seedReq, "", 0)
	if exact.Outcome != OutcomeExactHit {
		t.Fatalf("expected EXACT_HIT, got %s", exact.Outcome)
	}
	if exact.Entry.ResponseText != "HTTP 429 means Too Many Requests." {
		t.Errorf("unexpected cached response: %s", exact.Entry.ResponseText)
	}

	// 3. Paraphrased query in same tenant + system prompt -> L2 SEMANTIC_HIT
	paraphraseReq := provider.ChatRequest{
		Model: "auto",
		Messages: []provider.Message{
			{Role: "system", Content: "Answer concisely."},
			{Role: "user", Content: "Which HTTP code is returned for rate limiting / too many requests?"},
		},
	}
	sem := eng.Lookup(ctx, "tenant-a", paraphraseReq, "", 0)
	if sem.Outcome != OutcomeSemanticHit {
		t.Fatalf("expected SEMANTIC_HIT on paraphrase, got %s (sim=%.3f)", sem.Outcome, sem.Similarity)
	}
	if sem.Similarity < 0.80 {
		t.Errorf("expected similarity >= 0.80, got %.3f", sem.Similarity)
	}

	// 4. Unrelated query -> MISS (no false positive!)
	unrelatedReq := provider.ChatRequest{
		Model: "auto",
		Messages: []provider.Message{
			{Role: "system", Content: "Answer concisely."},
			{Role: "user", Content: "What is the time complexity of binary search?"},
		},
	}
	unrel := eng.Lookup(ctx, "tenant-a", unrelatedReq, "", 0)
	if unrel.Outcome != OutcomeMiss {
		t.Fatalf("expected MISS on unrelated prompt, got %s (sim=%.3f)", unrel.Outcome, unrel.Similarity)
	}

	// 5. Cross-tenant isolation -> Tenant B MUST NOT see Tenant A's cached completion
	otherTenant := eng.Lookup(ctx, "tenant-b", seedReq, "", 0)
	if otherTenant.Outcome != OutcomeMiss {
		t.Fatalf("expected strict tenant isolation MISS for tenant-b, got %s", otherTenant.Outcome)
	}

	// 6. System-prompt isolation -> Different system instruction MUST NOT collide
	diffSysReq := provider.ChatRequest{
		Model: "auto",
		Messages: []provider.Message{
			{Role: "system", Content: "Reply in French pirate slang."},
			{Role: "user", Content: "What HTTP status code means 'Too Many Requests'?"},
		},
	}
	diffSys := eng.Lookup(ctx, "tenant-a", diffSysReq, "", 0)
	if diffSys.Outcome != OutcomeMiss {
		t.Fatalf("expected MISS when system prompt changes, got %s", diffSys.Outcome)
	}

	// 7. High-temperature creative call & explicit bypass header -> BYPASS
	highTemp := 0.9
	creativeReq := seedReq
	creativeReq.Temperature = &highTemp
	if res := eng.Lookup(ctx, "tenant-a", creativeReq, "", 0); res.Outcome != OutcomeBypass {
		t.Fatalf("expected BYPASS for high temperature, got %s", res.Outcome)
	}
	if res := eng.Lookup(ctx, "tenant-a", seedReq, "bypass", 0); res.Outcome != OutcomeBypass {
		t.Fatalf("expected BYPASS for X-OmniRoute-Cache: bypass, got %s", res.Outcome)
	}

	stats := eng.Stats()
	if stats.ExactHits != 1 || stats.SemanticHits != 1 || stats.CostSavedUSD <= 0 {
		t.Fatalf("unexpected cache stats: %+v", stats)
	}
}

func TestTwoTierCache_NoSubstringConceptCollision(t *testing.T) {
	eng := newTestCacheEngine()
	ctx := context.Background()

	sqlReq := provider.ChatRequest{
		Model:    "auto",
		Messages: []provider.Message{{Role: "user", Content: "What is SQL?"}},
	}
	eng.Store(ctx, "tenant-a", sqlReq, "", &provider.Response{
		Text: "SQL stands for Structured Query Language.", Provider: "velocity_wafer_8b", Model: "omni-demo-fast",
	})

	nosqlRes := eng.Lookup(ctx, "tenant-a", provider.ChatRequest{
		Model:    "auto",
		Messages: []provider.Message{{Role: "user", Content: "What is NoSQL?"}},
	}, "", 0)
	if nosqlRes.Outcome != OutcomeMiss {
		t.Fatalf("expected MISS for NoSQL after caching SQL, got %s (sim=%.3f)", nosqlRes.Outcome, nosqlRes.Similarity)
	}
}
