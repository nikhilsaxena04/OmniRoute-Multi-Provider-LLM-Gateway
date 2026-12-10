package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/router"
)

// ModelsHandler serves GET /v1/models for OpenAI SDKs, Cursor, Cline, Open WebUI, and LangChain discovery.
type ModelsHandler struct {
	Router *router.Router
}

func (h *ModelsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use GET)")
		return
	}

	now := time.Now().Unix()
	models := []map[string]any{
		{
			"id":          "auto",
			"object":      "model",
			"created":     now,
			"owned_by":    "omniroute",
			"description": "Priority + cost-aware router with automatic circuit-breaker failover",
		},
		{
			"id":          "fastest",
			"object":      "model",
			"created":     now,
			"owned_by":    "omniroute",
			"description": "EWMA lowest-latency dynamic routing across healthy providers",
		},
		{
			"id":          "cheapest",
			"object":      "model",
			"created":     now,
			"owned_by":    "omniroute",
			"description": "Lowest token-cost healthy provider",
		},
	}

	for _, snap := range h.Router.Snapshots() {
		models = append(models, map[string]any{
			"id":            snap.Name,
			"object":        "model",
			"created":       now,
			"owned_by":      snap.Type,
			"upstream":      snap.Model,
			"tier":          snap.Tier,
			"circuit_state": snap.CircuitState,
			"input_per_1m":  snap.InputPer1M,
			"output_per_1m": snap.OutputPer1M,
			"description":   snap.Description,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   models,
	})
}

// EmbeddingsHandler exposes POST /v1/embeddings in OpenAI format using the gateway's active Embedder.
type EmbeddingsHandler struct {
	Embedder cache.Embedder
}

func (h *EmbeddingsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use POST)")
		return
	}
	if h.Embedder == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "server_error", "No embedding backend configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var raw struct {
		Model string          `json:"model"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Invalid JSON payload")
		return
	}

	var inputs []string
	var single string
	if err := json.Unmarshal(raw.Input, &single); err == nil {
		inputs = []string{single}
	} else if err := json.Unmarshal(raw.Input, &inputs); err != nil || len(inputs) == 0 {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "'input' must be a string or array of strings")
		return
	}

	data := make([]map[string]any, 0, len(inputs))
	totalTokens := 0
	for i, text := range inputs {
		vec, err := h.Embedder.Embed(r.Context(), text)
		if err != nil {
			writeJSONError(w, http.StatusBadGateway, "embedding_error", err.Error())
			return
		}
		totalTokens += (len(text) + 3) / 4
		data = append(data, map[string]any{
			"object":    "embedding",
			"index":     i,
			"embedding": vec,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"model":  h.Embedder.Name(),
		"data":   data,
		"usage": map[string]int{
			"prompt_tokens": totalTokens,
			"total_tokens":  totalTokens,
		},
	})
}

// StatusHandler powers the live control-plane Switchboard UI and operational checks.
type StatusHandler struct {
	Router           *router.Router
	Cache            *cache.Engine
	Config           *config.Config
	StartedAt        time.Time
	SkippedProviders map[string]string
}

func (h *StatusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use GET)")
		return
	}

	var cacheStats cache.Stats
	if h.Cache != nil {
		cacheStats = h.Cache.Stats()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":            "online",
		"uptime_seconds":    int64(time.Since(h.StartedAt).Seconds()),
		"auth_enabled":      h.Config.GatewayAPIKey != "",
		"strategy":          h.Config.Routing.Strategy,
		"cost_threshold":    h.Config.Routing.CostThreshold,
		"healthy_providers": h.Router.HealthyCount(),
		"providers":         h.Router.Snapshots(),
		"skipped_providers": h.SkippedProviders,
		"cache":             cacheStats,
	})
}

// CacheAdminHandler serves GET /v1/cache/stats and DELETE /v1/cache.
type CacheAdminHandler struct {
	Cache *cache.Engine
}

func (h *CacheAdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Cache == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "server_error", "Cache engine not initialized")
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(h.Cache.Stats())
	case http.MethodDelete:
		partition := r.URL.Query().Get("partition")
		removed, err := h.Cache.Clear(r.Context(), partition)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "cache_error", err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"cleared":        true,
			"entries_purged": removed,
		})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Use GET for stats or DELETE to purge cache")
	}
}

// CircuitAdminHandler serves POST /v1/admin/circuit to trip or reset provider circuits live (Chaos testing & ops).
type CircuitAdminHandler struct {
	Router *router.Router
}

func (h *CircuitAdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use POST)")
		return
	}
	var body struct {
		Provider string `json:"provider"`
		Action   string `json:"action"` // "trip" | "reset"
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Invalid JSON payload")
		return
	}
	if err := h.Router.SetCircuitState(body.Provider, body.Action); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"provider":  body.Provider,
		"action":    body.Action,
		"providers": h.Router.Snapshots(),
	})
}
