package router

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/metrics"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/resilience"
)

type sessionTripsKey struct{}

// Virtual model names for an anonymous upstream request and a simulated walkthrough.
const (
	KeylessModel   = "omniroute/keyless"
	SimulatorModel = "omniroute/demo"
)

func IsKeylessModel(model string) bool {
	return strings.EqualFold(strings.TrimSpace(model), KeylessModel)
}

type demoRouteKey struct{}

// WithDemoRouting prefers the built-in demo pool while allowing an explicit provider selection.
func WithDemoRouting(ctx context.Context) context.Context {
	return context.WithValue(ctx, demoRouteKey{}, true)
}

// WithSessionTrips scopes simulated circuit trips to a single request context without mutating global circuits.
func WithSessionTrips(ctx context.Context, tripped map[string]bool) context.Context {
	if len(tripped) == 0 {
		return ctx
	}
	return context.WithValue(ctx, sessionTripsKey{}, tripped)
}

// SessionTripsFromContext returns any session-scoped simulated circuit trips attached to ctx.
func SessionTripsFromContext(ctx context.Context) map[string]bool {
	if ctx == nil {
		return nil
	}
	v, _ := ctx.Value(sessionTripsKey{}).(map[string]bool)
	return v
}

type ProviderEntry struct {
	Provider provider.Provider
	Circuit  *resilience.CircuitBreaker
	Limiter  *resilience.TokenBucket

	mu            sync.RWMutex
	ewmaLatencyMs float64
	totalCalls    int64
	totalErrors   int64
	lastError     string
}

func (e *ProviderEntry) recordStats(latencyMs float64, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.totalCalls++
	if err != nil {
		e.totalErrors++
		e.lastError = err.Error()
		return
	}
	if e.ewmaLatencyMs == 0 {
		e.ewmaLatencyMs = latencyMs
	} else {
		e.ewmaLatencyMs = 0.7*e.ewmaLatencyMs + 0.3*latencyMs
	}
}

func (e *ProviderEntry) Stats() (ewmaMs float64, calls, errs int64, lastErr string) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.ewmaLatencyMs, e.totalCalls, e.totalErrors, e.lastError
}

type ProviderSnapshot struct {
	Name           string  `json:"name"`
	Model          string  `json:"model"`
	Type           string  `json:"type"`
	Tier           string  `json:"tier"`
	Description    string  `json:"description"`
	PriorityRank   int     `json:"priority_rank"`
	CircuitState   string  `json:"circuit_state"`
	RecentFailures int     `json:"recent_failures"`
	InputPer1M     float64 `json:"input_per_1m"`
	OutputPer1M    float64 `json:"output_per_1m"`
	EWMALatencyMs  float64 `json:"ewma_latency_ms"`
	TotalCalls     int64   `json:"total_calls"`
	TotalErrors    int64   `json:"total_errors"`
	LastError      string  `json:"last_error,omitempty"`
	RateRemaining  int     `json:"rate_remaining"`
	RateCapacity   int     `json:"rate_capacity"`
}

type Router struct {
	mu        sync.RWMutex
	cfg       *config.RoutingConfig
	pricing   *config.PricingConfig
	providers map[string]*ProviderEntry
}

func NewRouter(cfg *config.RoutingConfig, pricing *config.PricingConfig, allProviders []provider.Provider) *Router {
	pm := make(map[string]*ProviderEntry, len(allProviders))
	defaultRPM := cfg.ProviderRateLimitRPM
	if defaultRPM <= 0 {
		defaultRPM = 120
	}

	for _, p := range allProviders {
		rpm := defaultRPM
		if p.Config() != nil && p.Config().RateLimitRPM > 0 {
			rpm = p.Config().RateLimitRPM
		}
		burst := rpm / 2
		if burst < 5 {
			burst = 5
		}
		pm[p.Name()] = &ProviderEntry{
			Provider: p,
			// 3 failures inside 60s window opens circuit for 30s
			Circuit: resilience.NewCircuitBreaker(3, 60*time.Second, 30*time.Second),
			Limiter: resilience.NewTokenBucket(burst, rpm/60.0),
		}
		metrics.CircuitState.WithLabelValues(p.Name()).Set(float64(resilience.Closed))
	}

	return &Router{
		cfg:       cfg,
		pricing:   pricing,
		providers: pm,
	}
}

func (r *Router) UpdateConfig(cfg *config.RoutingConfig, pricing *config.PricingConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = cfg
	r.pricing = pricing
}

func (r *Router) HealthyCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	count := 0
	for _, entry := range r.providers {
		if entry.Circuit.CanAttempt() {
			count++
		}
	}
	return count
}

func (r *Router) SetCircuitState(providerName, action string) error {
	r.mu.RLock()
	entry, ok := r.providers[providerName]
	r.mu.RUnlock()
	if !ok {
		return fmt.Errorf("unknown provider %q", providerName)
	}
	switch strings.ToLower(action) {
	case "open", "trip":
		entry.Circuit.ForceOpen()
	case "close", "reset":
		entry.Circuit.Reset()
	default:
		return fmt.Errorf("invalid action %q (use 'trip' or 'reset')", action)
	}
	metrics.CircuitState.WithLabelValues(providerName).Set(float64(entry.Circuit.State()))
	return nil
}

func (r *Router) Snapshots() []ProviderSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ProviderSnapshot, 0, len(r.providers))
	rankMap := make(map[string]int, len(r.cfg.Priorities))
	for i, name := range r.cfg.Priorities {
		rankMap[name] = i + 1
	}

	for name, entry := range r.providers {
		ewma, calls, errs, lastErr := entry.Stats()
		var inPrice, outPrice float64
		if r.pricing != nil {
			if pr, ok := r.pricing.Pricing[name]; ok {
				inPrice = pr.InputPer1M
				outPrice = pr.OutputPer1M
			}
		}
		pcfg := entry.Provider.Config()
		pType, tier, desc := "", "", ""
		if pcfg != nil {
			pType = pcfg.Type
			tier = pcfg.Tier
			desc = pcfg.Description
		}
		out = append(out, ProviderSnapshot{
			Name:           name,
			Model:          entry.Provider.Model(),
			Type:           pType,
			Tier:           tier,
			Description:    desc,
			PriorityRank:   rankMap[name],
			CircuitState:   entry.Circuit.State().String(),
			RecentFailures: entry.Circuit.RecentFailures(),
			InputPer1M:     inPrice,
			OutputPer1M:    outPrice,
			EWMALatencyMs:  ewma,
			TotalCalls:     calls,
			TotalErrors:    errs,
			LastError:      lastErr,
			RateRemaining:  entry.Limiter.Remaining(),
			RateCapacity:   entry.Limiter.Capacity(),
		})
	}

	sort.Slice(out, func(i, j int) bool {
		ri, rj := out[i].PriorityRank, out[j].PriorityRank
		if ri == 0 {
			ri = 999
		}
		if rj == 0 {
			rj = 999
		}
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *Router) priceOf(name string) float64 {
	if r.pricing == nil {
		return 0
	}
	if p, ok := r.pricing.Pricing[name]; ok {
		return p.InputPer1M
	}
	return 0
}

func (r *Router) estimatedLatencyOf(entry *ProviderEntry) float64 {
	ewma, _, _, _ := entry.Stats()
	if ewma > 0 {
		return ewma
	}
	if entry.Provider.Config() != nil && entry.Provider.Config().SimulatedLatencyMs > 0 {
		return float64(entry.Provider.Config().SimulatedLatencyMs)
	}
	return 500.0
}

// buildCandidates constructs the failover execution plan without mutating any Half-Open circuit states,
// and returns any higher-priority (or explicitly targeted) open/tripped providers bypassed before the first healthy candidate.
func (r *Router) buildCandidates(ctx context.Context, requestedModel, strategyOverride string) ([]string, []string) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	sessionTrips := SessionTripsFromContext(ctx)
	reqTarget := strings.TrimSpace(requestedModel)
	keylessOnly := IsKeylessModel(reqTarget)
	simulatorOnly := strings.EqualFold(reqTarget, SimulatorModel)
	if keylessOnly || simulatorOnly {
		reqTarget = ""
	}
	publicDemo := ctx.Value(demoRouteKey{}) == true
	strategy := r.cfg.Strategy
	if strategyOverride != "" {
		strategy = strategyOverride
	}

	// Resolve virtual model aliases ("auto", "fastest", "cheapest", or custom aliases in routing.yaml)
	if r.cfg.Aliases != nil {
		if mapped, ok := r.cfg.Aliases[strings.ToLower(reqTarget)]; ok {
			if strings.HasPrefix(mapped, "strategy:") {
				strategy = strings.TrimPrefix(mapped, "strategy:")
				reqTarget = ""
			} else {
				reqTarget = mapped
			}
		}
	}
	switch strings.ToLower(reqTarget) {
	case "", "auto", "default", "omniroute", "omniroute/auto":
		reqTarget = ""
	case "fastest", "omniroute/fastest":
		strategy = "lowest_latency"
		reqTarget = ""
	case "cheapest", "omniroute/cheapest":
		strategy = "lowest_cost"
		reqTarget = ""
	}

	var pinned string
	if reqTarget != "" {
		if _, ok := r.providers[reqTarget]; ok {
			pinned = reqTarget
		} else {
			for name, entry := range r.providers {
				if strings.EqualFold(entry.Provider.Model(), reqTarget) || strings.EqualFold(name, reqTarget) {
					pinned = name
					break
				}
			}
		}
	}
	// Explicit live choices in the public UI can fail over to another live
	// provider, but must never silently return a scripted response.
	liveOnly := keylessOnly || (publicDemo && pinned != "" && !r.providers[pinned].Provider.Config().IsSimulated())

	// Start from configured priority order and apply strategy sorting before filtering open/tripped circuits,
	// so bypassed higher-priority providers are counted accurately as failovers.
	ranked := make([]string, 0, len(r.cfg.Priorities))
	for _, name := range r.cfg.Priorities {
		entry, ok := r.providers[name]
		if !ok {
			continue
		}
		cfg := entry.Provider.Config()
		if (liveOnly && cfg.IsSimulated()) || (simulatorOnly && !cfg.IsSimulated()) {
			continue
		}
		if keylessOnly && (cfg == nil || cfg.RequiresAuth() || cfg.APIKey != "") {
			continue
		}
		metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
		ranked = append(ranked, name)
	}

	if publicDemo && !liveOnly && !simulatorOnly {
		simulated := make([]string, 0, len(ranked))
		for _, name := range ranked {
			if r.providers[name].Provider.Config().IsSimulated() {
				simulated = append(simulated, name)
			}
		}
		// A custom demo catalog can still run with live providers only.
		if len(simulated) > 0 {
			ranked = simulated
		}
	}

	// Apply strategy sorting
	switch strings.ToLower(strategy) {
	case "lowest_cost", "cost", "cheapest":
		sort.SliceStable(ranked, func(i, j int) bool {
			return r.priceOf(ranked[i]) < r.priceOf(ranked[j])
		})
	case "lowest_latency", "latency", "fastest":
		sort.SliceStable(ranked, func(i, j int) bool {
			return r.estimatedLatencyOf(r.providers[ranked[i]]) < r.estimatedLatencyOf(r.providers[ranked[j]])
		})
	default:
		// "priority" strategy with optional cost_threshold filter + cheapest fallback
		if r.cfg.CostThreshold > 0 {
			under := make([]string, 0, len(ranked))
			over := make([]string, 0, len(ranked))
			for _, name := range ranked {
				if r.priceOf(name) <= r.cfg.CostThreshold {
					under = append(under, name)
				} else {
					over = append(over, name)
				}
			}
			sort.SliceStable(over, func(i, j int) bool {
				return r.priceOf(over[i]) < r.priceOf(over[j])
			})
			ranked = append(under, over...)
		}
	}

	base := make([]string, 0, len(ranked))
	var bypassedOpen []string
	for _, name := range ranked {
		entry := r.providers[name]
		if sessionTrips[name] || !entry.Circuit.CanAttempt() {
			if len(base) == 0 {
				bypassedOpen = append(bypassedOpen, name)
			}
			continue
		}
		base = append(base, name)
	}

	// A pin takes precedence within the eligible routing pool.
	if pinned != "" {
		if !sessionTrips[pinned] && r.providers[pinned].Circuit.CanAttempt() {
			reordered := []string{pinned}
			for _, n := range base {
				if n != pinned {
					reordered = append(reordered, n)
				}
			}
			base = reordered
			bypassedOpen = nil
		} else if len(base) > 0 {
			bypassedOpen = []string{pinned}
		}
	}

	return base, bypassedOpen
}

// recordBypassedFailovers records circuit_open failover telemetry for open/tripped providers skipped before the winning candidate.
func recordBypassedFailovers(bypassed []string) int {
	for _, skipped := range bypassed {
		metrics.FailoversTotal.WithLabelValues(skipped, "circuit_open").Inc()
	}
	return len(bypassed)
}

func (r *Router) ExecuteComplete(ctx context.Context, req provider.ChatRequest, strategyOverride string) (*provider.Response, error) {
	candidates, bypassed := r.buildCandidates(ctx, req.Model, strategyOverride)
	if len(candidates) == 0 {
		if IsKeylessModel(req.Model) {
			return nil, fmt.Errorf("no keyless live providers are available")
		}
		return nil, fmt.Errorf("all providers unavailable")
	}

	var lastErr error
	var keylessFailures []string
	failovers := recordBypassedFailovers(bypassed)

	for idx, name := range candidates {
		r.mu.RLock()
		entry, ok := r.providers[name]
		r.mu.RUnlock()
		if !ok {
			continue
		}

		if !entry.Limiter.Allow() {
			slog.Warn("Provider token bucket exhausted, failing over", "provider", name)
			metrics.RateLimitRejectionsTotal.WithLabelValues("provider:" + name).Inc()
			metrics.FailoversTotal.WithLabelValues(name, "rate_limited").Inc()
			failovers++
			continue
		}

		// Acquire circuit slot (transitions Open -> HalfOpen ONLY when we actually dial this provider)
		if !entry.Circuit.Allow() {
			continue
		}

		slog.Info("Routing request to provider", "provider", name, "attempt", idx+1)
		start := time.Now()
		resp, err := entry.Provider.Complete(ctx, req)
		dur := time.Since(start)
		entry.recordStats(float64(dur.Milliseconds()), err)

		if err != nil {
			if !provider.IsRetryableError(err) {
				entry.Circuit.ReleaseProbe()
				metrics.RequestsTotal.WithLabelValues("/v1/chat/completions", name, "400").Inc()
				metrics.LatencyHistogram.WithLabelValues("/v1/chat/completions", name).Observe(dur.Seconds())
				return nil, err
			}

			entry.Circuit.RecordFailure()
			metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
			metrics.RequestsTotal.WithLabelValues("/v1/chat/completions", name, "500").Inc()
			metrics.LatencyHistogram.WithLabelValues("/v1/chat/completions", name).Observe(dur.Seconds())
			metrics.FailoversTotal.WithLabelValues(name, "upstream_error").Inc()

			slog.Warn("Provider failed, failing over to next candidate",
				"provider", name,
				"circuit_state", entry.Circuit.State().String(),
				"error", err.Error(),
			)
			lastErr = err
			if IsKeylessModel(req.Model) {
				keylessFailures = append(keylessFailures, name+": "+err.Error())
			}
			failovers++
			continue
		}

		entry.Circuit.RecordSuccess()
		metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
		metrics.RequestsTotal.WithLabelValues("/v1/chat/completions", name, "200").Inc()
		metrics.LatencyHistogram.WithLabelValues("/v1/chat/completions", name).Observe(dur.Seconds())

		resp.Provider = name
		if resp.Model == "" {
			resp.Model = entry.Provider.Model()
		}
		resp.FailoverCount = failovers
		return resp, nil
	}

	if len(keylessFailures) > 0 {
		return nil, fmt.Errorf("keyless live providers failed: %s", strings.Join(keylessFailures, "; "))
	}
	if lastErr != nil {
		return nil, fmt.Errorf("all candidate providers failed (last error: %w)", lastErr)
	}
	return nil, fmt.Errorf("all providers rate-limited or unavailable")
}

// StreamResult reports which provider ultimately served the SSE stream and how many failovers occurred.
type StreamResult struct {
	Provider      string
	Model         string
	FailoverCount int
}

// streamAttempt keeps usage local until the first text commits the provider.
// Some adapters report input tokens before any text. If that attempt fails,
// the winning provider must supply its own usage or rely on estimation.
func streamAttempt(ctx context.Context, upstream provider.Provider, req provider.ChatRequest, out chan<- provider.Chunk) (bool, error) {
	attemptCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	chunks := make(chan provider.Chunk, 16)
	var err error
	go func() {
		defer close(chunks)
		err = upstream.Stream(attemptCtx, req, chunks)
	}()

	var pending provider.Chunk
	committed := false
	for chunk := range chunks {
		if !committed {
			if chunk.Text == "" {
				if chunk.InputTokens > 0 {
					pending.InputTokens = chunk.InputTokens
				}
				if chunk.OutputTokens > 0 {
					pending.OutputTokens = chunk.OutputTokens
				}
				continue
			}
			if chunk.InputTokens == 0 {
				chunk.InputTokens = pending.InputTokens
			}
			if chunk.OutputTokens == 0 {
				chunk.OutputTokens = pending.OutputTokens
			}
			committed = true
		}
		select {
		case out <- chunk:
		case <-ctx.Done():
			// Drain the attempt so the producer can finish even under backpressure.
			for range chunks {
			}
			return committed, ctx.Err()
		}
	}
	// The producer closes chunks after assigning err.
	if err == nil && !committed {
		err = fmt.Errorf("%s returned no stream content", upstream.Name())
	}
	return committed, err
}

func (r *Router) ExecuteStream(ctx context.Context, req provider.ChatRequest, strategyOverride string, out chan<- provider.Chunk) (*StreamResult, error) {
	defer close(out)

	candidates, bypassed := r.buildCandidates(ctx, req.Model, strategyOverride)
	if len(candidates) == 0 {
		if IsKeylessModel(req.Model) {
			return nil, fmt.Errorf("no keyless live providers are available")
		}
		return nil, fmt.Errorf("all providers unavailable")
	}

	var lastErr error
	var keylessFailures []string
	failovers := recordBypassedFailovers(bypassed)

	for idx, name := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.mu.RLock()
		entry, ok := r.providers[name]
		r.mu.RUnlock()
		if !ok {
			continue
		}

		if !entry.Limiter.Allow() {
			metrics.RateLimitRejectionsTotal.WithLabelValues("provider:" + name).Inc()
			metrics.FailoversTotal.WithLabelValues(name, "rate_limited").Inc()
			failovers++
			continue
		}

		if !entry.Circuit.Allow() {
			continue
		}

		slog.Info("Routing stream request to provider", "provider", name, "attempt", idx+1)
		start := time.Now()

		emittedAny, streamErr := streamAttempt(ctx, entry.Provider, req, out)
		if err := ctx.Err(); err != nil {
			entry.Circuit.ReleaseProbe()
			metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
			return nil, err
		}
		dur := time.Since(start)
		entry.recordStats(float64(dur.Milliseconds()), streamErr)

		if streamErr != nil {
			if !provider.IsRetryableError(streamErr) {
				entry.Circuit.ReleaseProbe()
				return nil, streamErr
			}
			entry.Circuit.RecordFailure()
			metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
			metrics.RequestsTotal.WithLabelValues("/v1/chat/completions (stream)", name, "500").Inc()
			metrics.LatencyHistogram.WithLabelValues("/v1/chat/completions (stream)", name).Observe(dur.Seconds())

			// If no bytes were flushed yet, transparently fail over to the next healthy provider!
			if !emittedAny {
				metrics.FailoversTotal.WithLabelValues(name, "stream_connect_error").Inc()
				slog.Warn("Stream provider failed before first chunk, failing over", "provider", name, "error", streamErr)
				lastErr = streamErr
				if IsKeylessModel(req.Model) {
					keylessFailures = append(keylessFailures, name+": "+streamErr.Error())
				}
				failovers++
				continue
			}
			return &StreamResult{Provider: name, Model: entry.Provider.Model(), FailoverCount: failovers}, streamErr
		}

		entry.Circuit.RecordSuccess()
		metrics.CircuitState.WithLabelValues(name).Set(float64(entry.Circuit.State()))
		metrics.RequestsTotal.WithLabelValues("/v1/chat/completions (stream)", name, "200").Inc()
		metrics.LatencyHistogram.WithLabelValues("/v1/chat/completions (stream)", name).Observe(dur.Seconds())

		return &StreamResult{
			Provider:      name,
			Model:         entry.Provider.Model(),
			FailoverCount: failovers,
		}, nil
	}

	if len(keylessFailures) > 0 {
		return nil, fmt.Errorf("keyless live providers failed: %s", strings.Join(keylessFailures, "; "))
	}
	if lastErr != nil {
		return nil, fmt.Errorf("all stream providers failed (last error: %w)", lastErr)
	}
	return nil, fmt.Errorf("all stream providers rate-limited or unavailable")
}
