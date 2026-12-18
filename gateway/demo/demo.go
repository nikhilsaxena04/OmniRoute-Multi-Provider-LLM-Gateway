package demo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nikhilsaxena04/omni-router/resilience"
)

const (
	SessionCookieName = "omniroute_demo_sid"
	MaxPromptRunes    = 2000
	maxSessions       = 2000
	sessionTTL        = 2 * time.Hour
	maxProviderSample = 200
	maxEventsPerSess  = 60
	dailyLimitPerIP   = 200
	rpmLimitPerIP     = 20.0
	burstPerIP        = 10.0
)

// RequestEvent represents a single real gateway event streamed to the session Logs drawer and Cache log.
type RequestEvent struct {
	ID            string  `json:"id"`
	Timestamp     string  `json:"timestamp"`
	Route         string  `json:"route"`
	Method        string  `json:"method"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model,omitempty"`
	Cache         string  `json:"cache,omitempty"`
	Similarity    float64 `json:"similarity,omitempty"`
	Prompt        string  `json:"prompt,omitempty"`
	MatchedPrompt string  `json:"matched_prompt,omitempty"`
	LatencyMs     float64 `json:"latency_ms"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	CostSavedUSD  float64 `json:"cost_saved_usd,omitempty"`
	FailoverCount int     `json:"failover_count,omitempty"`
	Status        int     `json:"status"`
	Message       string  `json:"message,omitempty"`
}

// ProviderStat holds per-provider telemetry within a session.
type ProviderStat struct {
	Calls     int64
	Errors    int64
	Latencies []float64
	LastError string
	ModelID   string
}

func (ps *ProviderStat) record(latencyMs float64, modelID string, errStr string) {
	ps.Calls++
	if modelID != "" {
		ps.ModelID = modelID
	}
	if errStr != "" {
		ps.Errors++
		ps.LastError = errStr
		return
	}
	ps.Latencies = append(ps.Latencies, latencyMs)
	if len(ps.Latencies) > maxProviderSample {
		ps.Latencies = ps.Latencies[len(ps.Latencies)-maxProviderSample:]
	}
}

func (ps *ProviderStat) percentiles() (p50, p95 *float64) {
	if len(ps.Latencies) == 0 {
		return nil, nil
	}
	cp := make([]float64, len(ps.Latencies))
	copy(cp, ps.Latencies)
	sort.Float64s(cp)
	p50v := percentileSorted(cp, 0.50)
	p95v := percentileSorted(cp, 0.95)
	return &p50v, &p95v
}

func percentileSorted(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return round2(sorted[0])
	}
	idx := q * float64(len(sorted)-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return round2(sorted[lo])
	}
	frac := idx - float64(lo)
	return round2(sorted[lo]*(1-frac) + sorted[hi]*frac)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// Session stores isolated state for one demo visitor.
type Session struct {
	mu               sync.Mutex
	id               string
	lastSeen         time.Time
	requests         int64
	l1Hits           int64
	l2Hits           int64
	misses           int64
	cachedLatSumMs   float64
	cachedCount      int64
	upstreamLatSumMs float64
	upstreamCount    int64
	usdSaved         float64
	tripped          map[string]bool
	partitions       map[string]struct{}
	providers        map[string]*ProviderStat
	events           []RequestEvent
	subscribers      map[chan RequestEvent]struct{}
}

func newSession(id string) *Session {
	return &Session{
		id:          id,
		lastSeen:    time.Now(),
		tripped:     make(map[string]bool),
		partitions:  make(map[string]struct{}),
		providers:   make(map[string]*ProviderStat),
		subscribers: make(map[chan RequestEvent]struct{}),
	}
}

func (s *Session) emitLocked(ev RequestEvent) {
	if ev.ID == "" {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		ev.ID = hex.EncodeToString(b)
	}
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().Format("15:04:05")
	}
	s.events = append([]RequestEvent{ev}, s.events...)
	if len(s.events) > maxEventsPerSess {
		s.events = s.events[:maxEventsPerSess]
	}
	for ch := range s.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

type ipBucket struct {
	mu       sync.Mutex
	minute   *resilience.TokenBucket
	dayCount int
	dayStart time.Time
}

func newIPBucket(now time.Time) *ipBucket {
	return &ipBucket{
		minute:   resilience.NewTokenBucket(burstPerIP, rpmLimitPerIP/60.0),
		dayStart: now,
	}
}

func (b *ipBucket) allow(now time.Time) (ok bool, reason string, retryAfterSec int) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if now.Sub(b.dayStart) >= 24*time.Hour {
		b.dayStart = now
		b.dayCount = 0
	}
	if b.dayCount >= dailyLimitPerIP {
		rem := int(24*time.Hour.Seconds() - now.Sub(b.dayStart).Seconds())
		if rem < 1 {
			rem = 1
		}
		return false, "Daily public demo quota reached (200 requests/day per IP). Deploy locally with `make run` for unlimited usage.", rem
	}
	if !b.minute.Allow() {
		return false, "Demo rate limit reached (20 requests/minute per IP). Please wait a moment and try again.", 5
	}
	b.dayCount++
	return true, "", 0
}

// PublicStats holds process-wide real aggregate metrics for the landing page.
type PublicStats struct {
	RequestsServed   int64    `json:"requests_served"`
	AvgCachedMs      *float64 `json:"avg_cached_ms"`
	FailoversHandled int64    `json:"failovers_handled"`
}

// SessionProviderSnapshot is the per-provider view returned by GET /api/stats.
type SessionProviderSnapshot struct {
	Name        string   `json:"name"`
	DisplayName string   `json:"display_name"`
	ModelID     string   `json:"model_id"`
	Tier        string   `json:"tier"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Calls       int64    `json:"calls"`
	Errors      int64    `json:"errors"`
	P50Ms       *float64 `json:"p50_ms"`
	P95Ms       *float64 `json:"p95_ms"`
	State       string   `json:"state"`
	LastError   string   `json:"last_error,omitempty"`
	InputPer1M  float64  `json:"input_per_1m"`
	OutputPer1M float64  `json:"output_per_1m"`
}

// SessionStatsSnapshot is returned by GET /api/stats.
type SessionStatsSnapshot struct {
	DemoMode      bool                      `json:"demo_mode"`
	SessionScoped bool                      `json:"session_scoped"`
	Requests      int64                     `json:"requests"`
	L1Hits        int64                     `json:"l1_hits"`
	L2Hits        int64                     `json:"l2_hits"`
	Misses        int64                     `json:"misses"`
	HitRate       *float64                  `json:"hit_rate"`
	AvgCachedMs   *float64                  `json:"avg_cached_ms"`
	AvgUpstreamMs *float64                  `json:"avg_upstream_ms"`
	USDSaved      float64                   `json:"usd_saved"`
	CacheEntries  int                       `json:"cache_entries"`
	Providers     []SessionProviderSnapshot `json:"providers"`
	RecentEvents  []RequestEvent            `json:"recent_events"`
}

// Manager coordinates per-visitor demo sandboxes, IP demo limits, and real public aggregates.
type Manager struct {
	DemoMode bool

	mu        sync.Mutex
	sessions  map[string]*Session
	ipBuckets map[string]*ipBucket

	statsStore    PublicStatsStore
	statsFlushMu  sync.Mutex
	pendingMu     sync.Mutex
	totals        publicStatsSnapshot
	pending       publicStatsSnapshot
	inFlight      publicStatsBatch
	nextStatsRead time.Time
	flushCh       chan struct{}
}

func NewManager(demoMode bool) *Manager {
	return &Manager{
		DemoMode:  demoMode,
		sessions:  make(map[string]*Session),
		ipBuckets: make(map[string]*ipBucket),
	}
}

// AttachStatsStore loads persisted lifetime totals and flushes future increments asynchronously.
func (m *Manager) AttachStatsStore(store PublicStatsStore) error {
	if m == nil || store == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	snap, loadErr := store.Load(ctx)
	if errors.Is(loadErr, os.ErrNotExist) {
		loadErr = nil
	}
	m.pendingMu.Lock()
	m.totals.add(snap)
	m.statsStore = store
	m.flushCh = make(chan struct{}, 1)
	m.pendingMu.Unlock()

	go func() {
		for range m.flushCh {
			time.Sleep(300 * time.Millisecond)
			for {
				fctx, fcancel := context.WithTimeout(context.Background(), 4*time.Second)
				err := m.FlushStats(fctx)
				fcancel()
				if err == nil {
					break
				}
				slog.Warn("Failed to persist public stats", "error", err)
				time.Sleep(15 * time.Second)
			}
		}
	}()
	return loadErr
}

func (m *Manager) recordPublicDelta(d publicStatsSnapshot) {
	m.pendingMu.Lock()
	m.totals.add(d)
	if m.statsStore != nil {
		m.pending.add(d)
	}
	ch := m.flushCh
	m.pendingMu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// FlushStats waits for active writes and then commits a retained batch and any
// counters queued during its retry. A retry always uses the original batch ID.
func (m *Manager) FlushStats(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.statsFlushMu.Lock()
	defer m.statsFlushMu.Unlock()
	for range 2 {
		m.pendingMu.Lock()
		store := m.statsStore
		if m.inFlight.id == "" && m.pending != (publicStatsSnapshot{}) {
			m.inFlight = publicStatsBatch{id: rand.Text(), delta: m.pending}
			m.pending = publicStatsSnapshot{}
		}
		batch := m.inFlight
		m.pendingMu.Unlock()
		if store == nil || batch.id == "" {
			return nil
		}
		if err := store.Add(ctx, batch); err != nil {
			return err
		}
		m.pendingMu.Lock()
		m.inFlight = publicStatsBatch{}
		m.pendingMu.Unlock()
	}
	return nil
}

// RefreshPublicStats reads shared totals in the background while the proof
// strip is in use. A new instance can pick up the old one's final flush.
func (m *Manager) RefreshPublicStats() {
	m.pendingMu.Lock()
	store := m.statsStore
	if _, shared := store.(*upstashStatsStore); !shared || time.Now().Before(m.nextStatsRead) {
		m.pendingMu.Unlock()
		return
	}
	m.nextStatsRead = time.Now().Add(30 * time.Second)
	m.pendingMu.Unlock()

	go func() {
		m.statsFlushMu.Lock()
		defer m.statsFlushMu.Unlock()
		m.pendingMu.Lock()
		unconfirmed := m.inFlight.id != ""
		m.pendingMu.Unlock()
		if unconfirmed {
			// The shared snapshot might include the unacknowledged batch.
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		snap, err := store.Load(ctx)
		if err != nil {
			slog.Warn("Failed to refresh public stats", "error", err)
			return
		}
		m.pendingMu.Lock()
		defer m.pendingMu.Unlock()
		snap.add(m.pending)
		// A stale read or an empty store must not reset displayed totals.
		if snap.RequestsServed >= m.totals.RequestsServed &&
			snap.FailoversHandled >= m.totals.FailoversHandled &&
			snap.CachedCount >= m.totals.CachedCount &&
			snap.CachedLatencyMicros >= m.totals.CachedLatencyMicros {
			m.totals = snap
		}
	}()
}

func isValidSessionID(sid string) bool {
	if len(sid) < 16 || len(sid) > 64 {
		return false
	}
	for _, c := range sid {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func generateSessionID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SessionIDFromRequest extracts a valid session ID from cookie or X-OmniRoute-Session header.
func (m *Manager) SessionIDFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	if c, err := r.Cookie(SessionCookieName); err == nil && isValidSessionID(strings.TrimSpace(c.Value)) {
		return strings.TrimSpace(c.Value)
	}
	if h := strings.TrimSpace(r.Header.Get("X-OmniRoute-Session")); isValidSessionID(h) {
		return h
	}
	return ""
}

// EnsureSession returns an existing or newly issued session ID and sets the cookie if needed.
func (m *Manager) EnsureSession(w http.ResponseWriter, r *http.Request) string {
	sid := m.SessionIDFromRequest(r)
	if sid == "" {
		sid = generateSessionID()
		if w != nil {
			http.SetCookie(w, &http.Cookie{
				Name:     SessionCookieName,
				Value:    sid,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
				MaxAge:   86400,
			})
		}
	}
	m.getOrCreateSession(sid)
	return sid
}

// HasValidSessionCookie returns true if the incoming request already carries a valid demo session cookie.
func (m *Manager) HasValidSessionCookie(r *http.Request) bool {
	return m.SessionIDFromRequest(r) != ""
}

// IsDemoSessionRequest returns true when DemoMode is enabled and the request is a browser/UI session
// (no explicit Authorization / x-api-key header, or carrying a demo session cookie without API key).
func (m *Manager) IsDemoSessionRequest(r *http.Request) bool {
	if m == nil || !m.DemoMode || r == nil {
		return false
	}
	if strings.TrimSpace(r.Header.Get("Authorization")) != "" || strings.TrimSpace(r.Header.Get("x-api-key")) != "" {
		return false
	}
	return true
}

func (m *Manager) getOrCreateSession(sid string) *Session {
	if sid == "" {
		return nil
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()

	if s, ok := m.sessions[sid]; ok {
		s.mu.Lock()
		s.lastSeen = now
		s.mu.Unlock()
		return s
	}

	if len(m.sessions) >= maxSessions {
		for k, v := range m.sessions {
			v.mu.Lock()
			expired := now.Sub(v.lastSeen) > sessionTTL
			v.mu.Unlock()
			if expired {
				delete(m.sessions, k)
			}
		}
		if len(m.sessions) >= maxSessions {
			// Evict oldest seen
			var oldestKey string
			var oldestTime time.Time
			for k, v := range m.sessions {
				v.mu.Lock()
				t := v.lastSeen
				v.mu.Unlock()
				if oldestKey == "" || t.Before(oldestTime) {
					oldestKey = k
					oldestTime = t
				}
			}
			if oldestKey != "" {
				delete(m.sessions, oldestKey)
			}
		}
	}

	s := newSession(sid)
	m.sessions[sid] = s
	return s
}

func clientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
			return strings.TrimSpace(parts[0])
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

// CheckDemoRateLimit enforces per-IP 20 req/min and 200 req/day limits in DemoMode.
func (m *Manager) CheckDemoRateLimit(r *http.Request) (allowed bool, message string, retryAfterSec int) {
	if m == nil || !m.DemoMode {
		return true, "", 0
	}
	ip := clientIP(r)
	now := time.Now()

	m.mu.Lock()
	if len(m.ipBuckets) > 4096 {
		m.ipBuckets = make(map[string]*ipBucket)
	}
	b, ok := m.ipBuckets[ip]
	if !ok {
		b = newIPBucket(now)
		m.ipBuckets[ip] = b
	}
	m.mu.Unlock()

	return b.allow(now)
}

// RegisterPartition tracks a cache partition key belonging to a session so "Clear my cache" only clears that session.
func (m *Manager) RegisterPartition(sid, partition string) {
	if m == nil || sid == "" || partition == "" {
		return
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	s.partitions[partition] = struct{}{}
	s.mu.Unlock()
}

// Partitions returns all cache partition IDs created by this session.
func (m *Manager) Partitions(sid string) []string {
	if m == nil || sid == "" {
		return nil
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.partitions))
	for p := range s.partitions {
		out = append(out, p)
	}
	return out
}

// SetSessionCircuit sets a simulated trip or reset on a provider strictly inside this visitor's session.
func (m *Manager) SetSessionCircuit(sid, providerName, action string) {
	if m == nil || sid == "" {
		return
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()

	act := strings.ToLower(strings.TrimSpace(action))
	switch act {
	case "trip", "open":
		s.tripped[providerName] = true
		s.emitLocked(RequestEvent{
			Route:    "/v1/admin/circuit",
			Method:   "POST",
			Provider: providerName,
			Status:   200,
			Message:  "Simulated outage (session circuit OPEN)",
		})
	case "reset", "close":
		delete(s.tripped, providerName)
		s.emitLocked(RequestEvent{
			Route:    "/v1/admin/circuit",
			Method:   "POST",
			Provider: providerName,
			Status:   200,
			Message:  "Circuit reset (session circuit CLOSED)",
		})
	case "reset_all":
		s.tripped = make(map[string]bool)
		s.emitLocked(RequestEvent{
			Route:    "/v1/admin/circuit",
			Method:   "POST",
			Provider: "all",
			Status:   200,
			Message:  "All session circuits reset to CLOSED",
		})
	}
}

// TrippedMap returns a copy of simulated tripped providers for the session.
func (m *Manager) TrippedMap(sid string) map[string]bool {
	if m == nil || sid == "" {
		return nil
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tripped) == 0 {
		return nil
	}
	cp := make(map[string]bool, len(s.tripped))
	for k, v := range s.tripped {
		if v {
			cp[k] = true
		}
	}
	return cp
}

// RecordCacheClear resets the session's tracked partition list after clearing and logs the event.
func (m *Manager) RecordCacheClear(sid string, purged int) {
	if m == nil || sid == "" {
		return
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.partitions = make(map[string]struct{})
	s.emitLocked(RequestEvent{
		Route:   "/v1/cache",
		Method:  "DELETE",
		Status:  200,
		Message: "Cleared session cache",
		CostUSD: 0,
	})
}

// RecordChat records real request telemetry into both the session stats and public aggregates.
func (m *Manager) RecordChat(sid string, ev RequestEvent) {
	if m == nil {
		return
	}
	delta := publicStatsSnapshot{
		RequestsServed:   1,
		FailoversHandled: int64(ev.FailoverCount),
	}
	if ev.Cache == "EXACT_HIT" || ev.Cache == "SEMANTIC_HIT" {
		delta.CachedCount = 1
		delta.CachedLatencyMicros = int64(ev.LatencyMs * 1000)
	}
	m.recordPublicDelta(delta)

	if sid == "" {
		return
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests++
	switch ev.Cache {
	case "EXACT_HIT":
		s.l1Hits++
		s.cachedLatSumMs += ev.LatencyMs
		s.cachedCount++
		s.usdSaved += ev.CostSavedUSD
	case "SEMANTIC_HIT":
		s.l2Hits++
		s.cachedLatSumMs += ev.LatencyMs
		s.cachedCount++
		s.usdSaved += ev.CostSavedUSD
	default:
		if ev.Status < 400 {
			s.misses++
			s.upstreamLatSumMs += ev.LatencyMs
			s.upstreamCount++
		}
	}

	// Only attribute a provider call when an upstream provider actually handled it (cache miss/bypass)
	if ev.Cache != "EXACT_HIT" && ev.Cache != "SEMANTIC_HIT" && ev.Provider != "" {
		ps, ok := s.providers[ev.Provider]
		if !ok {
			ps = &ProviderStat{}
			s.providers[ev.Provider] = ps
		}
		errStr := ""
		if ev.Status >= 400 {
			errStr = ev.Message
		}
		ps.record(ev.LatencyMs, ev.Model, errStr)
	}

	s.emitLocked(ev)
}

// RecordCompare records real /v1/compare fan-out telemetry into session stats and public aggregates.
func (m *Manager) RecordCompare(sid string, wallMs float64, prompt string, results []CompareProviderRecord) {
	if m == nil {
		return
	}
	m.recordPublicDelta(publicStatsSnapshot{RequestsServed: 1})
	if sid == "" {
		return
	}
	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()

	var winner string
	var winnerMs float64
	for _, r := range results {
		ps, ok := s.providers[r.Provider]
		if !ok {
			ps = &ProviderStat{}
			s.providers[r.Provider] = ps
		}
		ps.record(r.LatencyMs, r.Model, r.Error)
		if r.Error == "" && (winner == "" || r.LatencyMs < winnerMs) {
			winner = r.Provider
			winnerMs = r.LatencyMs
		}
	}

	s.emitLocked(RequestEvent{
		Route:     "/v1/compare",
		Method:    "POST",
		Provider:  winner,
		Prompt:    prompt,
		LatencyMs: wallMs,
		Status:    200,
		Message:   "Multi-provider comparison completed",
	})
}

type CompareProviderRecord struct {
	Provider  string
	Model     string
	LatencyMs float64
	Error     string
}

// PublicStats returns all-time real aggregates for the landing page proof strip.
func (m *Manager) PublicStats() PublicStats {
	if m == nil {
		return PublicStats{}
	}
	m.pendingMu.Lock()
	snap := m.totals
	m.pendingMu.Unlock()
	var avgCached *float64
	if snap.CachedCount > 0 {
		v := round2(float64(snap.CachedLatencyMicros) / float64(snap.CachedCount) / 1000.0)
		avgCached = &v
	}
	return PublicStats{
		RequestsServed:   snap.RequestsServed,
		AvgCachedMs:      avgCached,
		FailoversHandled: snap.FailoversHandled,
	}
}

// Subscribe opens a real-time SSE event channel for the session.
func (m *Manager) Subscribe(sid string) (chan RequestEvent, []RequestEvent, func()) {
	s := m.getOrCreateSession(sid)
	ch := make(chan RequestEvent, 16)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	history := make([]RequestEvent, len(s.events))
	copy(history, s.events)
	s.mu.Unlock()

	unsub := func() {
		s.mu.Lock()
		delete(s.subscribers, ch)
		close(ch)
		s.mu.Unlock()
	}
	return ch, history, unsub
}

// Snapshot builds the session-aware stats payload.
func (m *Manager) Snapshot(sid string, baseProviders []SessionProviderSnapshot, cacheEntries int) SessionStatsSnapshot {
	out := SessionStatsSnapshot{
		DemoMode:      m != nil && m.DemoMode,
		SessionScoped: sid != "",
		CacheEntries:  cacheEntries,
		Providers:     make([]SessionProviderSnapshot, len(baseProviders)),
	}
	copy(out.Providers, baseProviders)

	if m == nil || sid == "" {
		return out
	}

	s := m.getOrCreateSession(sid)
	s.mu.Lock()
	defer s.mu.Unlock()

	out.Requests = s.requests
	out.L1Hits = s.l1Hits
	out.L2Hits = s.l2Hits
	out.Misses = s.misses
	out.USDSaved = s.usdSaved

	totalLookups := s.l1Hits + s.l2Hits + s.misses
	if totalLookups > 0 {
		hr := math.Round((float64(s.l1Hits+s.l2Hits)*100.0/float64(totalLookups))*10) / 10
		out.HitRate = &hr
	}
	if s.cachedCount > 0 {
		v := round2(s.cachedLatSumMs / float64(s.cachedCount))
		out.AvgCachedMs = &v
	}
	if s.upstreamCount > 0 {
		v := round2(s.upstreamLatSumMs / float64(s.upstreamCount))
		out.AvgUpstreamMs = &v
	}

	for i := range out.Providers {
		name := out.Providers[i].Name
		if s.tripped[name] {
			out.Providers[i].State = "OPEN"
		}
		if ps, ok := s.providers[name]; ok {
			out.Providers[i].Calls = ps.Calls
			out.Providers[i].Errors = ps.Errors
			if ps.LastError != "" {
				out.Providers[i].LastError = ps.LastError
			}
			if ps.ModelID != "" {
				out.Providers[i].ModelID = ps.ModelID
			}
			out.Providers[i].P50Ms, out.Providers[i].P95Ms = ps.percentiles()
		} else {
			// Ensure zero calls never reports synthetic latency
			out.Providers[i].Calls = 0
			out.Providers[i].P50Ms = nil
			out.Providers[i].P95Ms = nil
		}
	}

	out.RecentEvents = make([]RequestEvent, len(s.events))
	copy(out.RecentEvents, s.events)
	return out
}
