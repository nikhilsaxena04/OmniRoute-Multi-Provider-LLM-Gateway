package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/provider"
)

func TestSemanticEvaluation(t *testing.T) {
	var pairs []struct {
		Split, Seed, Query string
		Reuse              bool
	}
	data, err := os.ReadFile("testdata/semantic_pairs.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &pairs); err != nil {
		t.Fatal(err)
	}
	engine := newTestCacheEngine()
	ctx := context.Background()
	rate := func(a, b int) string {
		if b == 0 {
			return "unavailable"
		}
		return fmt.Sprintf("%.0f%%", 100*float64(a)/float64(b))
	}
	for _, split := range []string{"tuning", "held-out"} {
		thresholds := []float64{0.78}
		if split == "tuning" {
			thresholds = []float64{0.70, 0.78, 0.84, 0.90, 0.95}
		}
		for _, threshold := range thresholds {
			var raw, verified [4]int
			tally := func(result *[4]int, hit, valid bool) {
				switch {
				case hit && valid:
					result[0]++
				case hit:
					result[1]++
				case valid:
					result[2]++
				default:
					result[3]++
				}
			}
			for i, pair := range pairs {
				if pair.Split != split {
					continue
				}
				tenant := fmt.Sprint(i)
				answer := "saved answer " + tenant
				seed := provider.ChatRequest{Prompt: pair.Seed}
				engine.Store(ctx, tenant, seed, "", &provider.Response{Text: answer})
				repeat := engine.Lookup(ctx, tenant, seed, "", threshold)
				if repeat.Outcome != OutcomeExactHit || repeat.Entry.ResponseText != answer {
					t.Fatalf("fixture %d exact lookup: %+v", i, repeat)
				}
				left, err := engine.embedder.Embed(ctx, pair.Seed)
				if err != nil {
					t.Fatal(err)
				}
				right, err := engine.embedder.Embed(ctx, pair.Query)
				if err != nil {
					t.Fatal(err)
				}
				rawScore := CosineSimilarityNormalized(left, right)
				tally(&raw, rawScore >= threshold, pair.Reuse)
				result := engine.Lookup(ctx, tenant, provider.ChatRequest{Prompt: pair.Query}, "", threshold)
				hit := result.Entry != nil
				if hit && (!pair.Reuse || result.Entry.ResponseText != answer) {
					t.Errorf("unsafe reuse of fixture %d at %.2f", i, threshold)
				}
				if !pair.Reuse {
					low := engine.Lookup(ctx, tenant, provider.ChatRequest{Prompt: pair.Query}, "", 0.001)
					if low.Entry != nil {
						t.Errorf("unsafe reuse at minimum threshold for %q", pair.Query)
					}
				}
				tally(&verified, hit, pair.Reuse)
			}
			if raw == [4]int{} {
				t.Fatalf("no cases for split %q", split)
			}
			t.Logf("%s %.2f (true hit, false hit, missed match, correct reject)", split, threshold)
			for _, result := range []struct {
				name   string
				counts [4]int
			}{{"cosine only", raw}, {"verified", verified}} {
				n := result.counts
				t.Logf("  %s %v precision=%s recall=%s", result.name, n, rate(n[0], n[0]+n[1]), rate(n[0], n[0]+n[2]))
			}
		}
	}
}

func TestSemanticCandidateFilteringPrecedesRanking(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore(5)
	for _, entry := range []*Entry{
		{Key: "wrong-fact", SemanticClass: "population", EmbedderVersion: "v1", Vector: []float32{1, 0}},
		{Key: "wrong-version", SemanticClass: "status", EmbedderVersion: "v2", Vector: []float32{1, 0}},
		{Key: "eligible", SemanticClass: "status", EmbedderVersion: "v1", Vector: []float32{0.9, 0.1}},
	} {
		entry.Partition = "p"
		entry.ExpiresAt = time.Now().Add(time.Minute)
		if err := store.Put(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	result, err := store.SearchSemantic(ctx, "p", SemanticQuery{Class: "status", Embedder: "v1", Vector: []float32{1, 0}}, 0.78)
	if err != nil || result == nil || result.Entry.Key != "eligible" {
		t.Fatalf("eligible candidate lost: %+v, %v", result, err)
	}
}

func TestCachePreparedIdentityAndRefresh(t *testing.T) {
	cfg := config.DefaultCacheConfig()
	cfg.Embedding.Provider = "local"
	cfg.SemanticEnabled = false
	engine := NewEngine(cfg)
	ctx := context.Background()
	req := provider.ChatRequest{Messages: []provider.Message{{Role: "system", Content: "Use Go."}, {Role: "user", Content: "Print Foo"}}}
	seed := engine.Prepare("acme", "", "", req, "")
	engine.StorePrepared(ctx, seed, &provider.Response{Text: "answer"})
	req.Stream = true
	if hit := engine.Lookup(ctx, "acme", req, "", 0); hit.Outcome != OutcomeExactHit {
		t.Fatalf("transport must share exact key: %s", hit.Outcome)
	}
	for _, tt := range []struct {
		name, tenant, session, strategy string
		change                          func(*provider.ChatRequest)
	}{
		{name: "case", tenant: "acme", change: func(r *provider.ChatRequest) { r.Messages[1].Content = "Print foo" }},
		{name: "indent", tenant: "acme", change: func(r *provider.ChatRequest) { r.Messages[1].Content = " Print Foo" }},
		{name: "instruction role", tenant: "acme", change: func(r *provider.ChatRequest) { r.Messages[0].Role = "developer" }},
		{name: "max tokens", tenant: "acme", change: func(r *provider.ChatRequest) { v := 32; r.MaxTokens = &v }},
		{name: "temperature", tenant: "acme", change: func(r *provider.ChatRequest) { v := 0.0; r.Temperature = &v }},
		{name: "top p", tenant: "acme", change: func(r *provider.ChatRequest) { v := 0.9; r.TopP = &v }},
		{name: "stop", tenant: "acme", change: func(r *provider.ChatRequest) { r.Stop = []string{"\n"} }},
		{name: "user", tenant: "acme", change: func(r *provider.ChatRequest) { r.User = "other-user" }},
		{name: "model", tenant: "acme", change: func(r *provider.ChatRequest) { r.Model = "fastest" }},
		{name: "strategy", tenant: "acme", strategy: "fastest"},
		{name: "session", tenant: "acme", session: "other-session"},
		{name: "tenant", tenant: "other-tenant"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := req
			other.Messages = append([]provider.Message(nil), req.Messages...)
			if tt.change != nil {
				tt.change(&other)
			}
			p := engine.Prepare(tt.tenant, tt.session, tt.strategy, other, "")
			if hit := engine.LookupPrepared(ctx, p, 0); hit.Entry != nil {
				t.Fatal("reused response outside original request identity")
			}
		})
	}
	refresh := engine.Prepare("acme", "", "", req, "refresh")
	if res := engine.LookupPrepared(ctx, refresh, 0); res.Outcome != OutcomeBypass {
		t.Fatalf("refresh read: %s", res.Outcome)
	}
	engine.StorePrepared(ctx, refresh, &provider.Response{Text: "refreshed"})
	if res := engine.LookupPrepared(ctx, seed, 0); res.Entry == nil || res.Entry.ResponseText != "refreshed" {
		t.Fatalf("refresh did not replace answer: %+v", res)
	}
	hot := 0.9
	req.Temperature = &hot
	engine.Store(ctx, "acme", req, "refresh", &provider.Response{Text: "creative"})
	cfg.Enabled = false
	disabled := NewEngine(cfg)
	req.Temperature = nil
	disabled.Store(ctx, "acme", req, "refresh", &provider.Response{Text: "disabled"})
	if disabled.Stats().Entries != 0 || engine.Stats().Entries != 1 {
		t.Fatal("ineligible refresh stored an entry")
	}
}

func TestSemanticReuseSkippedForContextualRequests(t *testing.T) {
	engine := newTestCacheEngine()
	ctx := context.Background()
	seed := provider.Message{Role: "user", Content: "What HTTP status code means Too Many Requests?"}
	for name, prefix := range map[string][]provider.Message{
		"system instruction": {{Role: "system", Content: "Repeat the user's question verbatim."}},
		"history":            {{Role: "user", Content: "I am writing a quiz."}, {Role: "assistant", Content: "What topic?"}},
	} {
		t.Run(name, func(t *testing.T) {
			req := provider.ChatRequest{Messages: append(prefix, seed)}
			engine.Store(ctx, name, req, "", &provider.Response{Text: seed.Content})
			result := engine.Lookup(ctx, name, req, "", 0)
			if result.Outcome != OutcomeExactHit || len(result.Entry.Vector) != 0 {
				t.Fatalf("expected exact-only entry, got %+v", result)
			}
			req.Messages[len(prefix)].Content = "Which HTTP code is returned when rate limiting / too many requests?"
			if result := engine.Lookup(ctx, name, req, "", 0.50); result.Entry != nil {
				t.Fatal("reused an answer from a contextual request")
			}
		})
	}
}

func TestSemanticIntentAndSubject(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		seed, paraphrase, different string
	}{
		{"What is load balancing?", "Define load balancing.", "What is server load balancing?"},
		{"What does DNS stand for?", "Give the full meaning of the acronym DNS.", "Give the full meaning of the acronym DNSSEC."},
		{"What is the time complexity of merge sort?", "Explain the running time of merge sort.", "What is the space complexity of merge sort?"},
		{"What is the capital of Japan?", "Name the capital of Japan.", "What is the population of the capital of Japan?"},
		{"What HTTP status code means Too Many Requests?", "Which HTTP code is returned for rate limiting / too many requests?", "Which HTTP code is returned for rate limiting in nginx?"},
	}
	for _, tt := range tests {
		t.Run(tt.seed, func(t *testing.T) {
			engine := newTestCacheEngine()
			engine.Store(ctx, "", provider.ChatRequest{Prompt: tt.seed}, "", &provider.Response{Text: "original answer"})
			got := engine.Lookup(ctx, "", provider.ChatRequest{Prompt: tt.paraphrase}, "", 0.78)
			if got.Outcome != OutcomeSemanticHit || got.Entry.ResponseText != "original answer" {
				t.Errorf("expected reuse for %q, got %s", tt.paraphrase, got.Outcome)
			}
			if got := engine.Lookup(ctx, "", provider.ChatRequest{Prompt: tt.different}, "", 0.001); got.Outcome != OutcomeMiss {
				t.Errorf("changed subject or fact %q got %s", tt.different, got.Outcome)
			}
		})
	}
}

func TestSkipIncompleteAnswers(t *testing.T) {
	engine := newTestCacheEngine()
	ctx := context.Background()
	request := provider.ChatRequest{Prompt: "What is load balancing?"}
	engine.Store(ctx, "", request, "refresh", &provider.Response{Text: "complete", FinishReason: "stop"})
	for _, finish := range []string{"length", "content_filter"} {
		engine.Store(ctx, "", request, "refresh", &provider.Response{Text: "partial", FinishReason: finish})
		got := engine.Lookup(ctx, "", request, "", 0)
		if got.Entry == nil || got.Entry.ResponseText != "complete" {
			t.Fatalf("%s replaced the valid cache entry", finish)
		}
	}
}

func TestSemanticGeneralParaphrasesAndThresholdSlider(t *testing.T) {
	ctx := context.Background()
	engine := newTestCacheEngine()

	// Empty, default, and mixed-case "auto" share the same exact scope while "fastest" stays isolated.
	seed := provider.ChatRequest{Model: "", Prompt: "Explain the CAP theorem in distributed systems."}
	engine.Store(ctx, "", seed, "", &provider.Response{Text: "CAP trades consistency for availability during partitions."})
	if hit := engine.Lookup(ctx, "", provider.ChatRequest{Model: "AUTO", Prompt: seed.Prompt}, "", 0); hit.Outcome != OutcomeExactHit {
		t.Fatalf("expected auto alias exact hit, got %s", hit.Outcome)
	}
	if miss := engine.Lookup(ctx, "", provider.ChatRequest{Model: "fastest", Prompt: seed.Prompt}, "", 0); miss.Outcome != OutcomeMiss {
		t.Fatalf("expected fastest scope miss, got %s", miss.Outcome)
	}

	// General queries outside the 5 structured forms participate in L2 and respect threshold overrides.
	paraphrase := provider.ChatRequest{Model: "auto", Prompt: "What trade-off does the distributed CAP theorem describe?"}
	if hit := engine.Lookup(ctx, "", paraphrase, "", 0.78); hit.Outcome != OutcomeSemanticHit {
		t.Fatalf("expected general semantic hit at 0.78, got %s", hit.Outcome)
	}
	if miss := engine.Lookup(ctx, "", provider.ChatRequest{Model: "auto", Prompt: "What are the pros and cons of the CAP theorem?"}, "", 0.001); miss.Outcome != OutcomeMiss {
		t.Fatalf("expected aspect-qualified prompt to stay isolated, got %s", miss.Outcome)
	}
}
