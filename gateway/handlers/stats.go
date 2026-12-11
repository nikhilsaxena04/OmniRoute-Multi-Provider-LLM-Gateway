package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/router"
)

var friendlyProviderNames = map[string]string{
	"pollinations_live":       "Pollinations Live",
	"velocity_wafer_8b":       "Demo Fast",
	"flash_lite_v2":           "Demo Balanced",
	"frontier_reasoner":       "Demo Reasoner",
	"gemini_2_5_flash":        "Gemini 2.5 Flash",
	"groq_llama_70b":          "Groq Llama 3.3 70B",
	"cerebras_llama_8b":       "Cerebras Llama 3.1 8B",
	"openrouter_free_router":  "OpenRouter Free",
	"openrouter_llama_70b_free": "OpenRouter Llama 70B",
	"claude_3_5_haiku":        "Claude 3.5 Haiku",
	"openai_gpt_4o_mini":      "OpenAI GPT-4o mini",
	"deepseek_v3":             "DeepSeek V3",
	"ollama_local":            "Ollama Local",
}

// FriendlyProviderName returns a human-readable title for a configured provider slug.
func FriendlyProviderName(slug string) string {
	if name, ok := friendlyProviderNames[slug]; ok {
		return name
	}
	return slug
}

// StatsHandler serves GET /api/stats (session-aware live telemetry for the dashboard).
type StatsHandler struct {
	Router           *router.Router
	Cache            *cache.Engine
	Config           *config.Config
	Demo             *demo.Manager
	SkippedProviders map[string]string
}

func (h *StatsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use GET)")
		return
	}

	sid := ""
	if h.Demo != nil {
		sid = h.Demo.EnsureSession(w, r)
	}

	snaps := h.Router.Snapshots()
	baseProviders := make([]demo.SessionProviderSnapshot, 0, len(snaps))
	for _, s := range snaps {
		baseProviders = append(baseProviders, demo.SessionProviderSnapshot{
			Name:        s.Name,
			DisplayName: FriendlyProviderName(s.Name),
			ModelID:     s.Model,
			Tier:        s.Tier,
			Type:        s.Type,
			Description: s.Description,
			Calls:       s.TotalCalls,
			Errors:      s.TotalErrors,
			State:       s.CircuitState,
			LastError:   s.LastError,
			InputPer1M:  s.InputPer1M,
			OutputPer1M: s.OutputPer1M,
		})
	}

	cacheEntries := 0
	if h.Cache != nil {
		if h.Demo != nil && h.Demo.DemoMode && sid != "" {
			cacheEntries = h.Cache.CountPartitions(h.Demo.Partitions(sid))
		} else if h.Demo != nil && sid != "" && len(h.Demo.Partitions(sid)) > 0 {
			cacheEntries = h.Cache.CountPartitions(h.Demo.Partitions(sid))
		} else {
			cacheEntries = h.Cache.Stats().Entries
		}
	}

	var stats demo.SessionStatsSnapshot
	if h.Demo != nil {
		stats = h.Demo.Snapshot(sid, baseProviders, cacheEntries)
	} else {
		stats = demo.SessionStatsSnapshot{
			CacheEntries: cacheEntries,
			Providers:    baseProviders,
		}
	}

	embedderName := "local-semantic-384"
	cacheBackend := "memory"
	threshold := 0.78
	if h.Cache != nil {
		cs := h.Cache.Stats()
		if cs.Embedder != "" {
			embedderName = cs.Embedder
		}
		if cs.Backend != "" {
			cacheBackend = cs.Backend
		}
		if cs.SimilarityThreshold > 0 {
			threshold = cs.SimilarityThreshold
		}
	}

	skippedNames := make([]string, 0, len(h.SkippedProviders))
	for slug := range h.SkippedProviders {
		skippedNames = append(skippedNames, FriendlyProviderName(slug))
	}
	sort.Strings(skippedNames)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"demo_mode":            stats.DemoMode,
		"session_scoped":       stats.SessionScoped,
		"requests":             stats.Requests,
		"l1_hits":              stats.L1Hits,
		"l2_hits":              stats.L2Hits,
		"misses":               stats.Misses,
		"hit_rate":             stats.HitRate,
		"avg_cached_ms":        stats.AvgCachedMs,
		"avg_upstream_ms":      stats.AvgUpstreamMs,
		"usd_saved":            stats.USDSaved,
		"cache_entries":        stats.CacheEntries,
		"similarity_threshold": threshold,
		"embedder":             embedderName,
		"cache_backend":        cacheBackend,
		"providers":            stats.Providers,
		"skipped_count":        len(skippedNames),
		"skipped_providers":    skippedNames,
		"recent_events":        stats.RecentEvents,
	})
}

// PublicStatsHandler serves GET /api/stats/public (all-time real aggregates for landing page).
type PublicStatsHandler struct {
	Demo *demo.Manager

	ghMu       sync.Mutex
	ghStars    int
	ghChecked  time.Time
	ghFetching bool
}

func (h *PublicStatsHandler) cachedGitHubStars() int {
	h.ghMu.Lock()
	stars := h.ghStars
	stale := h.ghChecked.IsZero() || time.Since(h.ghChecked) > 30*time.Minute
	fetching := h.ghFetching
	if stale && !fetching {
		h.ghFetching = true
		go func() {
			defer func() {
				h.ghMu.Lock()
				h.ghChecked = time.Now()
				h.ghFetching = false
				h.ghMu.Unlock()
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway", nil)
			if err != nil {
				return
			}
			req.Header.Set("Accept", "application/vnd.github+json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			var payload struct {
				Stars int `json:"stargazers_count"`
			}
			if json.NewDecoder(resp.Body).Decode(&payload) == nil && payload.Stars > 0 {
				h.ghMu.Lock()
				h.ghStars = payload.Stars
				h.ghMu.Unlock()
			}
		}()
	}
	h.ghMu.Unlock()
	return stars
}

func (h *PublicStatsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use GET)")
		return
	}
	var pub demo.PublicStats
	if h.Demo != nil {
		pub = h.Demo.PublicStats()
	}
	resp := map[string]any{
		"requests_served":   pub.RequestsServed,
		"avg_cached_ms":     pub.AvgCachedMs,
		"failovers_handled": pub.FailoversHandled,
	}
	if stars := h.cachedGitHubStars(); stars > 0 {
		resp["github_stars"] = stars
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(resp)
}

// EventsHandler serves GET /api/events as a session-scoped SSE stream for the Logs drawer.
type EventsHandler struct {
	Demo *demo.Manager
}

func (h *EventsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use GET)")
		return
	}
	if h.Demo == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "server_error", "Event stream unavailable")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "server_error", "Streaming unsupported")
		return
	}

	sid := h.Demo.EnsureSession(w, r)
	ch, history, unsub := h.Demo.Subscribe(sid)
	defer unsub()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	if initData, err := json.Marshal(history); err == nil {
		fmt.Fprintf(w, "event: init\ndata: %s\n\n", initData)
		flusher.Flush()
	}

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-ch:
			if !open {
				return
			}
			if b, err := json.Marshal(ev); err == nil {
				fmt.Fprintf(w, "event: log\ndata: %s\n\n", b)
				flusher.Flush()
			}
		case <-ticker.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

