package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/metrics"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/resilience"
)

type LookupOutcome string

const (
	OutcomeMiss        LookupOutcome = "MISS"
	OutcomeExactHit    LookupOutcome = "EXACT_HIT"
	OutcomeSemanticHit LookupOutcome = "SEMANTIC_HIT"
	OutcomeBypass      LookupOutcome = "BYPASS"
	OutcomeBypassError LookupOutcome = "BYPASS_ERROR"
)

type LookupResult struct {
	Outcome    LookupOutcome
	Entry      *Entry
	Similarity float64
	Latency    time.Duration
}

type Stats struct {
	Enabled             bool    `json:"enabled"`
	Backend             string  `json:"backend"`
	Embedder            string  `json:"embedder"`
	SimilarityThreshold float64 `json:"similarity_threshold"`
	Entries             int     `json:"entries"`
	ExactHits           int64   `json:"exact_hits"`
	SemanticHits        int64   `json:"semantic_hits"`
	Misses              int64   `json:"misses"`
	Bypasses            int64   `json:"bypasses"`
	HitRatePct          float64 `json:"hit_rate_pct"`
	CostSavedUSD        float64 `json:"cost_saved_usd"`
}

// Engine coordinates L1 exact-match hashing and L2 partition-isolated semantic cosine lookup.
type Engine struct {
	cfg             config.CacheConfig
	store           Store
	embedder        Embedder
	embedderVersion string
	breaker         *resilience.CircuitBreaker

	exactHits      atomic.Int64
	semanticHits   atomic.Int64
	misses         atomic.Int64
	bypasses       atomic.Int64
	savedMicrosUSD atomic.Int64 // 1e-8 USD atomic fixed-point accumulator
}

func NewEngine(cfg config.CacheConfig) *Engine {
	var store Store
	if strings.EqualFold(cfg.Backend, "redis") {
		store = NewRedisStore(cfg.Redis)
	} else {
		store = NewMemoryStore(cfg.MaxEntries)
	}
	embedder := SelectEmbedder(cfg.Embedding)
	slog.Info("Initialized two-tier cache engine",
		"enabled", cfg.Enabled,
		"backend", store.Name(),
		"embedder", embedder.Name(),
		"threshold", cfg.SimilarityThreshold,
	)

	return &Engine{
		cfg:             cfg,
		store:           store,
		embedder:        embedder,
		embedderVersion: sha256Hex(fmt.Sprintf("%q/%q/%d", embedder.Name(), cfg.Embedding.BaseURL, embedder.Dimensions()) + "/features-v1"),
		breaker:         resilience.NewCircuitBreaker(4, 30*time.Second, 15*time.Second),
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

type scopedInstruction struct {
	Position int
	Message  provider.Message
}

// PreparedRequest holds the cache identity and eligibility for both lookup and storage.
type PreparedRequest struct {
	partition string
	key       string
	prompt    string
	class     string
	exact     bool
	semantic  bool
	refresh   bool
}

func (p PreparedRequest) Partition() string { return p.partition }

func canonicalModelScope(model string) string {
	switch m := strings.ToLower(strings.TrimSpace(model)); m {
	case "", "default", "omniroute", "omniroute/auto":
		return "auto"
	case "omniroute/fastest":
		return "fastest"
	case "omniroute/cheapest":
		return "cheapest"
	default:
		return m
	}
}

func (e *Engine) Prepare(tenant, demoSession, strategy string, req provider.ChatRequest, directive string) PreparedRequest {
	directive = strings.ToLower(strings.TrimSpace(directive))
	if e == nil || !e.cfg.Enabled || (!e.cfg.ExactEnabled && !e.cfg.SemanticEnabled) ||
		directive == "bypass" || directive == "no-cache" ||
		directive == "off" || directive == "false" ||
		(req.Temperature != nil && e.cfg.MaxTemperature > 0 && *req.Temperature > e.cfg.MaxTemperature) {
		return PreparedRequest{}
	}
	messages := req.NormalizedMessages()
	prompt := req.LastUserPrompt()
	if strings.TrimSpace(prompt) == "" || len(messages) == 0 {
		return PreparedRequest{}
	}
	var instructions []scopedInstruction
	for i, m := range messages {
		if m.Role == "system" || m.Role == "developer" {
			instructions = append(instructions, scopedInstruction{i, m})
		}
	}
	class := ""
	if e.cfg.SemanticEnabled {
		class = semanticClass(messages)
	}

	scope, err := json.Marshal(struct {
		Version                                int
		Tenant, Session, Model, Strategy, User string
		Instructions                           []scopedInstruction
		Temperature, TopP                      *float64
		MaxTokens                              *int
		Stop                                   []string
	}{
		Version:      2,
		Tenant:       strings.TrimSpace(tenant),
		Session:      demoSession,
		Model:        canonicalModelScope(req.Model),
		Strategy:     strings.ToLower(strings.TrimSpace(strategy)),
		User:         req.User,
		Instructions: instructions,
		Temperature:  req.Temperature,
		TopP:         req.TopP,
		MaxTokens:    req.MaxTokens,
		Stop:         req.Stop,
	})
	if err != nil {
		return PreparedRequest{}
	}
	partition := "v2-" + sha256Hex(string(scope))
	conversation, _ := json.Marshal(messages) // Message contains only strings.
	return PreparedRequest{
		partition: partition,
		key:       sha256Hex(partition + string(conversation)),
		prompt:    prompt,
		class:     class,
		exact:     e.cfg.ExactEnabled,
		semantic:  class != "",
		refresh:   directive == "refresh",
	}
}

func (e *Engine) Lookup(ctx context.Context, tenantID string, req provider.ChatRequest, cacheDirective string, thresholdOverride float64) LookupResult {
	return e.LookupPrepared(ctx, e.Prepare(tenantID, "", "", req, cacheDirective), thresholdOverride)
}

func (e *Engine) LookupPrepared(ctx context.Context, prepared PreparedRequest, thresholdOverride float64) LookupResult {
	start := time.Now()
	if prepared.refresh || (!prepared.exact && !prepared.semantic) {
		e.bypasses.Add(1)
		metrics.CacheRequestsTotal.WithLabelValues("exact", "bypass").Inc()
		return LookupResult{Outcome: OutcomeBypass, Latency: time.Since(start)}
	}

	timeout := time.Duration(e.cfg.LookupTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 300 * time.Millisecond
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Tier 1: L1 Exact-Match Lookup (<1ms, $0 embedding cost)
	if prepared.exact {
		t1 := time.Now()
		ent, ok, err := e.store.GetExact(lookupCtx, prepared.key)
		metrics.CacheLookupDuration.WithLabelValues("exact").Observe(time.Since(t1).Seconds())
		if err != nil {
			metrics.CacheRequestsTotal.WithLabelValues("exact", "error").Inc()
			return LookupResult{Outcome: OutcomeBypassError, Latency: time.Since(start)}
		}
		if ok && ent != nil && ent.Partition == prepared.partition && ent.Key == prepared.key {
			e.exactHits.Add(1)
			e.recordSavings("exact", ent.OriginalCost)
			metrics.CacheRequestsTotal.WithLabelValues("exact", "hit").Inc()
			return LookupResult{
				Outcome:    OutcomeExactHit,
				Entry:      ent,
				Similarity: 1.0,
				Latency:    time.Since(start),
			}
		}
		metrics.CacheRequestsTotal.WithLabelValues("exact", "miss").Inc()
	}

	// Tier 2: L2 semantic vector lookup for supported single-turn questions
	if !prepared.semantic || !e.breaker.Allow() {
		if !prepared.semantic && e.cfg.SemanticEnabled {
			metrics.CacheRequestsTotal.WithLabelValues("semantic", "ineligible").Inc()
		}
		e.misses.Add(1)
		return LookupResult{Outcome: OutcomeMiss, Latency: time.Since(start)}
	}

	t2 := time.Now()
	vec, err := e.embedder.Embed(lookupCtx, prepared.prompt)
	if err != nil {
		e.breaker.RecordFailure()
		metrics.CacheRequestsTotal.WithLabelValues("semantic", "error").Inc()
		slog.Warn("Semantic embedder failed (failing open to upstream LLM)", "error", err)
		return LookupResult{Outcome: OutcomeBypassError, Latency: time.Since(start)}
	}
	e.breaker.RecordSuccess()

	threshold := e.cfg.SimilarityThreshold
	if thresholdOverride > 0 && thresholdOverride <= 1.0 {
		threshold = thresholdOverride
	}

	query := SemanticQuery{Class: prepared.class, Embedder: e.embedderVersion, Vector: vec}
	match, err := e.store.SearchSemantic(lookupCtx, prepared.partition, query, threshold)
	metrics.CacheLookupDuration.WithLabelValues("semantic").Observe(time.Since(t2).Seconds())
	if err != nil {
		metrics.CacheRequestsTotal.WithLabelValues("semantic", "error").Inc()
		return LookupResult{Outcome: OutcomeBypassError, Latency: time.Since(start)}
	}

	if match != nil && match.Entry != nil {
		e.semanticHits.Add(1)
		e.recordSavings("semantic", match.Entry.OriginalCost)
		metrics.CacheRequestsTotal.WithLabelValues("semantic", "hit").Inc()
		metrics.CacheSimilarityHistogram.Observe(match.Similarity)
		return LookupResult{
			Outcome:    OutcomeSemanticHit,
			Entry:      match.Entry,
			Similarity: match.Similarity,
			Latency:    time.Since(start),
		}
	}

	e.misses.Add(1)
	metrics.CacheRequestsTotal.WithLabelValues("semantic", "miss").Inc()
	return LookupResult{Outcome: OutcomeMiss, Latency: time.Since(start)}
}

// Store saves an eligible completion in the enabled cache tiers.
func (e *Engine) Store(ctx context.Context, tenantID string, req provider.ChatRequest, cacheDirective string, resp *provider.Response) {
	e.StorePrepared(ctx, e.Prepare(tenantID, "", "", req, cacheDirective), resp)
}

func (e *Engine) StorePrepared(ctx context.Context, prepared PreparedRequest, resp *provider.Response) {
	if (!prepared.exact && !prepared.semantic) || resp == nil || strings.TrimSpace(resp.Text) == "" {
		return
	}

	// Replays report a completed answer. Never save a truncated or filtered reply.
	if resp.FinishReason != "" && resp.FinishReason != "stop" {
		return
	}
	var vec []float32
	if prepared.semantic && e.breaker.CanAttempt() {
		embedCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		if v, err := e.embedder.Embed(embedCtx, prepared.prompt); err == nil {
			vec = v
		}
		cancel()
	}

	if !prepared.exact && len(vec) == 0 {
		return
	}
	now := time.Now()
	ent := &Entry{
		Key:             prepared.key,
		Partition:       prepared.partition,
		Prompt:          prepared.prompt,
		ResponseText:    resp.Text,
		Provider:        resp.Provider,
		Model:           resp.Model,
		InputTokens:     resp.InputTokens,
		OutputTokens:    resp.OutputTokens,
		OriginalCost:    resp.Cost,
		Vector:          vec,
		SemanticClass:   prepared.class,
		EmbedderVersion: e.embedderVersion,
		CreatedAt:       now,
		ExpiresAt:       now.Add(e.cfg.TTLDuration()),
	}

	storeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := e.store.Put(storeCtx, ent); err != nil {
		slog.Warn("Cache write failed", "backend", e.store.Name(), "error", err)
		return
	}
	metrics.CacheEntriesGauge.Set(float64(e.store.Count()))
}

func (e *Engine) Clear(ctx context.Context, partition string) (int, error) {
	if e == nil {
		return 0, nil
	}
	n, err := e.store.Clear(ctx, partition)
	metrics.CacheEntriesGauge.Set(float64(e.store.Count()))
	return n, err
}

func (e *Engine) CountPartitions(partitions []string) int {
	if e == nil || e.store == nil {
		return 0
	}
	if pc, ok := e.store.(interface{ CountPartitions([]string) int }); ok {
		return pc.CountPartitions(partitions)
	}
	return 0
}

func (e *Engine) Stats() Stats {
	if e == nil {
		return Stats{}
	}
	exact := e.exactHits.Load()
	sem := e.semanticHits.Load()
	miss := e.misses.Load()
	byp := e.bypasses.Load()
	totalLookups := exact + sem + miss
	hitRate := 0.0
	if totalLookups > 0 {
		hitRate = float64(exact+sem) * 100.0 / float64(totalLookups)
	}
	return Stats{
		Enabled:             e.cfg.Enabled,
		Backend:             e.store.Name(),
		Embedder:            e.embedder.Name(),
		SimilarityThreshold: e.cfg.SimilarityThreshold,
		Entries:             e.store.Count(),
		ExactHits:           exact,
		SemanticHits:        sem,
		Misses:              miss,
		Bypasses:            byp,
		HitRatePct:          hitRate,
		CostSavedUSD:        float64(e.savedMicrosUSD.Load()) / 1e8,
	}
}

func (e *Engine) recordSavings(tier string, costUSD float64) {
	if costUSD <= 0 {
		return
	}
	e.savedMicrosUSD.Add(int64(costUSD * 1e8))
	metrics.CostSavedUSDTotal.WithLabelValues(tier).Add(costUSD)
}
