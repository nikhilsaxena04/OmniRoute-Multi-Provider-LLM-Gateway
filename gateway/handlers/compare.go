package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/metrics"
	"github.com/nikhilsaxena04/omni-router/middleware"
	"github.com/nikhilsaxena04/omni-router/provider"
)

var compareLogMu sync.Mutex

type CompareRequest struct {
	Prompt      string             `json:"prompt,omitempty"`
	Messages    []provider.Message `json:"messages,omitempty"`
	Providers   []string           `json:"providers,omitempty"` // Optional subset filter
	Temperature *float64           `json:"temperature,omitempty"`
	MaxTokens   *int               `json:"max_tokens,omitempty"`
}

type ProviderResult struct {
	Provider     string             `json:"provider"`
	Model        string             `json:"model"`
	Tier         string             `json:"tier,omitempty"`
	Response     *provider.Response `json:"response,omitempty"`
	Skipped      string             `json:"skipped,omitempty"`
	Error        string             `json:"error,omitempty"`
	Latency      string             `json:"latency"`
	LatencyMs    float64            `json:"latency_ms"`
	TokensPerSec float64            `json:"tokens_per_sec,omitempty"`
	Cost         float64            `json:"cost"`
}

type CompareResponse struct {
	Prompt      string           `json:"prompt"`
	TotalWallMs int64            `json:"total_wall_ms"`
	Results     []ProviderResult `json:"results"`
}

type CompareHandler struct {
	Providers []provider.Provider
	Pricing   *config.PricingConfig
	Logger    *middleware.SupabaseLogger
	Tracer    *middleware.LangfuseTracer
	Demo      *demo.Manager
}

func (h *CompareHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use POST)")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var req CompareRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Invalid JSON body: "+err.Error())
		return
	}

	chatReq := provider.ChatRequest{
		Prompt:      req.Prompt,
		Messages:    req.Messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	}
	if len(chatReq.NormalizedMessages()) == 0 || strings.TrimSpace(chatReq.LastUserPrompt()) == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Either non-empty 'prompt' or 'messages' is required")
		return
	}

	var sid string
	var sessionTrips map[string]bool
	if h.Demo != nil {
		if h.Demo.IsDemoSessionRequest(r) {
			if ok, msg, retrySec := h.Demo.CheckDemoRateLimit(r); !ok {
				writeDemoRateLimitError(w, msg, retrySec)
				return
			}
			if utf8.RuneCountInString(chatReq.LastUserPrompt()) > demo.MaxPromptRunes {
				writeJSONError(w, http.StatusBadRequest, "invalid_request_error", fmt.Sprintf("Prompt exceeds the %d-character public demo limit.", demo.MaxPromptRunes))
				return
			}
			sid = h.Demo.EnsureSession(w, r)
			sessionTrips = h.Demo.TrippedMap(sid)
		} else {
			sid = h.Demo.SessionIDFromRequest(r)
		}
	}

	selected := h.Providers
	if len(req.Providers) > 0 {
		filter := make(map[string]bool, len(req.Providers))
		for _, name := range req.Providers {
			filter[strings.ToLower(strings.TrimSpace(name))] = true
		}
		filtered := make([]provider.Provider, 0, len(req.Providers))
		for _, p := range h.Providers {
			if filter[strings.ToLower(p.Name())] || filter[strings.ToLower(p.Model())] {
				filtered = append(filtered, p)
			}
		}
		if len(filtered) == 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "No selected providers are available")
			return
		}
		selected = filtered
	} else if h.Demo != nil && h.Demo.IsDemoSessionRequest(r) {
		simulated := make([]provider.Provider, 0, len(selected))
		for _, p := range selected {
			if p.Config().IsSimulated() {
				simulated = append(simulated, p)
			}
		}
		if len(simulated) > 0 {
			selected = simulated
		}
	}

	wallStart := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	results := make([]ProviderResult, len(selected))
	var wg sync.WaitGroup

	for i, p := range selected {
		if sessionTrips[p.Name()] {
			results[i] = ProviderResult{Provider: p.Name(), Model: p.Model(), Skipped: "Circuit open in this session"}
			continue
		}
		wg.Add(1)
		go func(idx int, prov provider.Provider) {
			defer wg.Done()

			tier := ""
			if prov.Config() != nil {
				tier = prov.Config().Tier
			}

			start := time.Now()
			resp, err := prov.Complete(ctx, chatReq)
			dur := time.Since(start)
			latMs := float64(dur.Microseconds()) / 1000.0

			if err != nil {
				metrics.RequestsTotal.WithLabelValues("/v1/compare", prov.Name(), "500").Inc()
				metrics.LatencyHistogram.WithLabelValues("/v1/compare", prov.Name()).Observe(dur.Seconds())

				results[idx] = ProviderResult{
					Provider:  prov.Name(),
					Model:     prov.Model(),
					Tier:      tier,
					Error:     err.Error(),
					Latency:   dur.Round(time.Millisecond).String(),
					LatencyMs: latMs,
				}
				return
			}

			metrics.RequestsTotal.WithLabelValues("/v1/compare", prov.Name(), "200").Inc()
			metrics.LatencyHistogram.WithLabelValues("/v1/compare", prov.Name()).Observe(dur.Seconds())

			cost := 0.0
			if h.Pricing != nil {
				cost = h.Pricing.CalculateCost(prov.Name(), resp.InputTokens, resp.OutputTokens)
			}
			resp.Cost = cost
			resp.Provider = prov.Name()
			if resp.Model == "" {
				resp.Model = prov.Model()
			}

			metrics.TokensTotal.WithLabelValues(prov.Name(), "input").Add(float64(resp.InputTokens))
			metrics.TokensTotal.WithLabelValues(prov.Name(), "output").Add(float64(resp.OutputTokens))
			if cost > 0 {
				metrics.CostUSDTotal.WithLabelValues(prov.Name()).Add(cost)
			}

			tps := 0.0
			if dur.Seconds() > 0 && resp.OutputTokens > 0 {
				tps = float64(resp.OutputTokens) / dur.Seconds()
			}

			results[idx] = ProviderResult{
				Provider:     prov.Name(),
				Model:        resp.Model,
				Tier:         tier,
				Response:     resp,
				Latency:      dur.Round(time.Millisecond).String(),
				LatencyMs:    latMs,
				TokensPerSec: tps,
				Cost:         cost,
			}

			promptText := chatReq.LastUserPrompt()
			if h.Logger != nil {
				h.Logger.LogRequest(promptText, prov.Name(), resp.InputTokens, resp.OutputTokens, cost, dur.Milliseconds())
			}
			if h.Tracer != nil {
				h.Tracer.TraceGeneration(promptText, resp.Text, prov.Name(), resp.Model, resp.InputTokens, resp.OutputTokens, cost, dur.Milliseconds())
			}
		}(i, p)
	}

	wg.Wait()

	wallMs := time.Since(wallStart).Milliseconds()
	if h.Demo != nil {
		recs := make([]demo.CompareProviderRecord, 0, len(results))
		for _, res := range results {
			if res.Skipped != "" {
				continue
			}
			recs = append(recs, demo.CompareProviderRecord{
				Provider:  res.Provider,
				Model:     res.Model,
				LatencyMs: res.LatencyMs,
				Error:     res.Error,
			})
		}
		h.Demo.RecordCompare(sid, float64(wallMs), chatReq.LastUserPrompt(), recs)
	}

	outPayload := CompareResponse{
		Prompt:      chatReq.LastUserPrompt(),
		TotalWallMs: wallMs,
		Results:     results,
	}
	jsonResponse, _ := json.Marshal(outPayload)

	// Opt-in mutex-guarded JSONL audit file (off by default to keep containers stateless)
	if logFile := strings.TrimSpace(os.Getenv("COMPARE_LOG_FILE")); logFile != "" {
		go func(path string, payload []byte) {
			compareLogMu.Lock()
			defer compareLogMu.Unlock()
			f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
			if err != nil {
				slog.Warn("Failed to write compare log file", "path", path, "error", err)
				return
			}
			defer f.Close()
			_, _ = f.Write(append(payload, '\n'))
		}(logFile, jsonResponse)
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(jsonResponse)
}
