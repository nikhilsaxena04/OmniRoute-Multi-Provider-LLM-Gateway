package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	cfg      config.CacheConfig
	store    Store
	embedder Embedder
	breaker  *resilience.CircuitBreaker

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
		cfg:      cfg,
		store:    store,
		embedder: embedder,
		breaker:  resilience.NewCircuitBreaker(4, 30*time.Second, 15*time.Second),
	}
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func canonicalizeText(s string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(fields, " ")
}

// BuildPartition isolates cache entries across tenants, requested model scopes, and system prompts.
func BuildPartition(tenantID, requestedModel, systemPrompt string) string {
	tenant := strings.TrimSpace(tenantID)
	if tenant == "" {
		tenant = "public"
	}
	modelScope := strings.ToLower(strings.TrimSpace(requestedModel))
	if modelScope == "" || modelScope == "default" || modelScope == "omniroute" {
		modelScope = "auto"
	}
	sysCanonical := canonicalizeText(systemPrompt)
	return sha256Hex(tenant + "|" + modelScope + "|" + sysCanonical)[:24]
}

// BuildExactKey hashes the partition together with every conversation turn in order.
func BuildExactKey(partition string, messages []provider.Message) string {
	var sb strings.Builder
	sb.WriteString(partition)
	for _, m := range messages {
		sb.WriteString("|")
		sb.WriteString(m.Role)
		sb.WriteString(":")
		sb.WriteString(canonicalizeText(m.Content))
	}
	return sha256Hex(sb.String())[:32]
}

func (e *Engine) isEligible(req provider.ChatRequest, cacheDirective string) bool {
	if e == nil || !e.cfg.Enabled {
		return false
	}
	dir := strings.ToLower(strings.TrimSpace(cacheDirective))
	if dir == "bypass" || dir == "no-cache" || dir == "off" || dir == "false" {
		return false
	}
	if req.Temperature != nil && e.cfg.MaxTemperature > 0 && *req.Temperature > e.cfg.MaxTemperature {
		return false
	}
	msgs := req.NormalizedMessages()
	return len(msgs) > 0
}

// Lookup executes L1 Exact -> L2 Semantic lookup with fail-open timeout protection.
func (e *Engine) Lookup(ctx context.Context, tenantID string, req provider.ChatRequest, cacheDirective string, thresholdOverride float64) LookupResult {
	start := time.Now()
	dir := strings.ToLower(strings.TrimSpace(cacheDirective))

	if dir == "refresh" {
		e.bypasses.Add(1)
		metrics.CacheRequestsTotal.WithLabelValues("exact", "bypass").Inc()
		return LookupResult{Outcome: OutcomeBypass, Latency: time.Since(start)}
	}

	if !e.isEligible(req, cacheDirective) {
		e.bypasses.Add(1)
		metrics.CacheRequestsTotal.WithLabelValues("exact", "bypass").Inc()
		return LookupResult{Outcome: OutcomeBypass, Latency: time.Since(start)}
	}

	msgs := req.NormalizedMessages()
	partition := BuildPartition(tenantID, req.Model, req.SystemPrompt())
	exactKey := BuildExactKey(partition, msgs)

	timeout := time.Duration(e.cfg.LookupTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 300 * time.Millisecond
	}
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Tier 1: L1 Exact-Match Lookup (<1ms, $0 embedding cost)
	if e.cfg.ExactEnabled {
		t1 := time.Now()
		ent, ok, err := e.store.GetExact(lookupCtx, exactKey)
		metrics.CacheLookupDuration.WithLabelValues("exact").Observe(time.Since(t1).Seconds())
		if err != nil {
			metrics.CacheRequestsTotal.WithLabelValues("exact", "error").Inc()
			return LookupResult{Outcome: OutcomeBypassError, Latency: time.Since(start)}
		}
		if ok && ent != nil {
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

	// Tier 2: L2 Semantic Vector Similarity Lookup (for single-user-turn or contextual queries)
	nonSystemTurns := 0
	for _, m := range msgs {
		if m.Role != "system" && m.Role != "developer" {
			nonSystemTurns++
		}
	}
	if !e.cfg.SemanticEnabled || nonSystemTurns > 3 || !e.breaker.Allow() {
		e.misses.Add(1)
		return LookupResult{Outcome: OutcomeMiss, Latency: time.Since(start)}
	}

	t2 := time.Now()
	queryText := semanticQueryText(msgs)
	vec, err := e.embedder.Embed(lookupCtx, queryText)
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

	match, err := e.store.SearchSemantic(lookupCtx, partition, vec, threshold)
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

// Store saves a successful upstream completion into both L1 and L2 asynchronously-safe.
func (e *Engine) Store(ctx context.Context, tenantID string, req provider.ChatRequest, cacheDirective string, resp *provider.Response) {
	if resp == nil || strings.TrimSpace(resp.Text) == "" {
		return
	}
	dir := strings.ToLower(strings.TrimSpace(cacheDirective))
	if dir != "refresh" && !e.isEligible(req, cacheDirective) {
		return
	}

	msgs := req.NormalizedMessages()
	partition := BuildPartition(tenantID, req.Model, req.SystemPrompt())
	exactKey := BuildExactKey(partition, msgs)

	var vec []float32
	if e.cfg.SemanticEnabled && e.breaker.CanAttempt() {
		embedCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		if v, err := e.embedder.Embed(embedCtx, semanticQueryText(msgs)); err == nil {
			vec = v
		}
		cancel()
	}

	now := time.Now()
	ent := &Entry{
		Key:          exactKey,
		Partition:    partition,
		Prompt:       req.LastUserPrompt(),
		ResponseText: resp.Text,
		Provider:     resp.Provider,
		Model:        resp.Model,
		InputTokens:  resp.InputTokens,
		OutputTokens: resp.OutputTokens,
		OriginalCost: resp.Cost,
		Vector:       vec,
		CreatedAt:    now,
		ExpiresAt:    now.Add(e.cfg.TTLDuration()),
	}

	storeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := e.store.Put(storeCtx, ent); err == nil {
		metrics.CacheEntriesGauge.Set(float64(e.store.Count()))
	}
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

func semanticQueryText(msgs []provider.Message) string {
	var parts []string
	for _, m := range msgs {
		if m.Role == "system" || m.Role == "developer" {
			continue
		}
		if strings.TrimSpace(m.Content) != "" {
			parts = append(parts, strings.TrimSpace(m.Content))
		}
	}
	return strings.Join(parts, "\n")
}
