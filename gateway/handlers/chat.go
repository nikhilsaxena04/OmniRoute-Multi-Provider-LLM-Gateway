package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/metrics"
	"github.com/nikhilsaxena04/omni-router/middleware"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/router"
)

const demoCacheStrategyPrefix = "demo-pool:v2:"

const maxRequestBodyBytes = 2 * 1024 * 1024 // 2 MB DoS protection cap

type ChatHandler struct {
	Router  *router.Router
	Cache   *cache.Engine
	Pricing *config.PricingConfig
	Logger  *middleware.SupabaseLogger
	Tracer  *middleware.LangfuseTracer
	Demo    *demo.Manager
}

type openAIChatResponse struct {
	ID        string             `json:"id"`
	Object    string             `json:"object"`
	Created   int64              `json:"created"`
	Model     string             `json:"model"`
	Choices   []openAIChatChoice `json:"choices"`
	Usage     openAIUsage        `json:"usage"`
	OmniRoute omniRouteTelemetry `json:"omniroute"`
}

type openAIChatChoice struct {
	Index        int               `json:"index"`
	Message      openAIChatMessage `json:"message"`
	FinishReason string            `json:"finish_reason"`
}

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type omniRouteTelemetry struct {
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	Cache         string  `json:"cache"`
	Similarity    float64 `json:"similarity,omitempty"`
	CostUSD       float64 `json:"cost_usd"`
	CostSavedUSD  float64 `json:"cost_saved_usd,omitempty"`
	FailoverCount int     `json:"failover_count"`
	LatencyMs     int64   `json:"latency_ms"`
}

type openAIStreamChunk struct {
	ID        string               `json:"id"`
	Object    string               `json:"object"`
	Created   int64                `json:"created"`
	Model     string               `json:"model"`
	Choices   []openAIStreamChoice `json:"choices"`
	Usage     *openAIUsage         `json:"usage,omitempty"`
	OmniRoute *omniRouteTelemetry  `json:"omniroute,omitempty"`
}

type openAIStreamChoice struct {
	Index        int               `json:"index"`
	Delta        openAIStreamDelta `json:"delta"`
	FinishReason *string           `json:"finish_reason"`
}

type openAIStreamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

func newCompletionID() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return "chatcmpl-" + hex.EncodeToString(b)
}

func writeJSONError(w http.ResponseWriter, status int, errType, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    errType,
		},
	})
}

func writeDemoRateLimitError(w http.ResponseWriter, msg string, retryAfterSec int) {
	if retryAfterSec > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSec))
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"message":             msg,
			"type":                "rate_limit_error",
			"code":                "demo_rate_limit",
			"retry_after_seconds": retryAfterSec,
		},
	})
}

func (h *ChatHandler) prepareDemoScope(w http.ResponseWriter, r *http.Request, req provider.ChatRequest) (context.Context, string, string, bool) {
	ctx := r.Context()
	rawTenant := strings.TrimSpace(r.Header.Get("X-OmniRoute-Tenant"))
	if h.Demo == nil {
		return ctx, "", rawTenant, true
	}

	if h.Demo.IsDemoSessionRequest(r) {
		if ok, msg, retrySec := h.Demo.CheckDemoRateLimit(r); !ok {
			writeDemoRateLimitError(w, msg, retrySec)
			return ctx, "", rawTenant, false
		}
		if utf8.RuneCountInString(req.LastUserPrompt()) > demo.MaxPromptRunes {
			writeJSONError(w, http.StatusBadRequest, "invalid_request_error", fmt.Sprintf("Prompt exceeds the %d-character public demo limit.", demo.MaxPromptRunes))
			return ctx, "", rawTenant, false
		}
		sid := h.Demo.EnsureSession(w, r)
		ctx = router.WithDemoRouting(router.WithSessionTrips(ctx, h.Demo.TrippedMap(sid)))
		return ctx, sid, rawTenant, true
	}

	return ctx, h.Demo.SessionIDFromRequest(r), rawTenant, true
}

func (h *ChatHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "invalid_request_error", "Method not allowed (use POST)")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	var req provider.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Invalid JSON payload: "+err.Error())
		return
	}

	if len(req.NormalizedMessages()) == 0 || strings.TrimSpace(req.LastUserPrompt()) == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_request_error", "Either non-empty 'messages' (OpenAI format) or 'prompt' is required")
		return
	}

	ctx, sid, tenantID, ok := h.prepareDemoScope(w, r, req)
	if !ok {
		return
	}

	strategy := strings.TrimSpace(r.Header.Get("X-OmniRoute-Strategy"))
	// In public demo mode, keep API-key traffic separate from cookie-only sandbox traffic.
	cacheSession, cacheStrategy := sid, strategy
	if h.Demo != nil && h.Demo.DemoMode {
		if h.Demo.IsDemoSessionRequest(r) {
			// The simulator pool must not replay a response from the previous guest routing policy.
			cacheStrategy = demoCacheStrategyPrefix + strategy
		} else {
			cacheSession = ""
		}
	}
	cacheDirective := r.Header.Get("X-OmniRoute-Cache")
	if router.IsKeylessModel(req.Model) {
		// Asking a live model should always make a fresh upstream request.
		cacheDirective = "bypass"
		if req.MaxTokens == nil || *req.MaxTokens <= 0 || *req.MaxTokens > 256 {
			budget := 256
			req.MaxTokens = &budget
		}
	}
	prepared := h.Cache.Prepare(tenantID, cacheSession, cacheStrategy, req, cacheDirective)
	if cacheSession != "" && prepared.Partition() != "" {
		h.Demo.RegisterPartition(sid, prepared.Partition())
	}
	if req.Stream {
		h.handleStream(w, r.WithContext(ctx), req, sid, strategy, prepared)
	} else {
		h.handleComplete(w, r.WithContext(ctx), req, sid, strategy, prepared)
	}
}

func parseThresholdOverride(r *http.Request) float64 {
	raw := strings.TrimSpace(r.Header.Get("X-OmniRoute-Cache-Threshold"))
	if raw == "" {
		return 0
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f <= 0 || f > 1.0 {
		return 0
	}
	return f
}

func setTelemetryHeaders(w http.ResponseWriter, t omniRouteTelemetry) {
	w.Header().Set("X-OmniRoute-Provider", t.Provider)
	w.Header().Set("X-OmniRoute-Model", t.Model)
	w.Header().Set("X-OmniRoute-Cache", t.Cache)
	if t.Similarity > 0 {
		w.Header().Set("X-OmniRoute-Cache-Similarity", fmt.Sprintf("%.4f", t.Similarity))
	}
	w.Header().Set("X-OmniRoute-Cost-USD", fmt.Sprintf("%.8f", t.CostUSD))
	if t.CostSavedUSD > 0 {
		w.Header().Set("X-OmniRoute-Cost-Saved-USD", fmt.Sprintf("%.8f", t.CostSavedUSD))
	}
	w.Header().Set("X-OmniRoute-Failover-Count", strconv.Itoa(t.FailoverCount))
	w.Header().Set("X-OmniRoute-Latency-Ms", strconv.FormatInt(t.LatencyMs, 10))
}

func isLegacyFormat(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-OmniRoute-Format")), "legacy") ||
		strings.EqualFold(r.URL.Query().Get("format"), "legacy")
}

func (h *ChatHandler) handleComplete(w http.ResponseWriter, r *http.Request, req provider.ChatRequest, sid, strategyOverride string, prepared cache.PreparedRequest) {
	start := time.Now()
	thresholdOverride := parseThresholdOverride(r)

	// 1. Check Two-Tier Cache (L1 Exact -> L2 Semantic)
	cacheOutcome := string(cache.OutcomeBypass)
	if h.Cache != nil {
		res := h.Cache.LookupPrepared(r.Context(), prepared, thresholdOverride)
		cacheOutcome = string(res.Outcome)
		if (res.Outcome == cache.OutcomeExactHit || res.Outcome == cache.OutcomeSemanticHit) && res.Entry != nil {
			durMs := float64(time.Since(start).Microseconds()) / 1000.0
			latencyMs := time.Since(start).Milliseconds()
			ent := res.Entry
			telemetry := omniRouteTelemetry{
				Provider:      ent.Provider,
				Model:         ent.Model,
				Cache:         string(res.Outcome),
				Similarity:    res.Similarity,
				CostUSD:       0,
				CostSavedUSD:  ent.OriginalCost,
				FailoverCount: 0,
				LatencyMs:     latencyMs,
			}
			setTelemetryHeaders(w, telemetry)
			metrics.RequestsTotal.WithLabelValues("/v1/chat/completions", "cache:"+strings.ToLower(string(res.Outcome)), "200").Inc()
			if h.Demo != nil {
				h.Demo.RecordChat(sid, demo.RequestEvent{
					Route:         "/v1/chat/completions",
					Method:        "POST",
					Provider:      ent.Provider,
					Model:         ent.Model,
					Cache:         string(res.Outcome),
					Similarity:    res.Similarity,
					Prompt:        req.LastUserPrompt(),
					MatchedPrompt: ent.Prompt,
					LatencyMs:     durMs,
					CostSavedUSD:  ent.OriginalCost,
					Status:        200,
				})
			}

			w.Header().Set("Content-Type", "application/json")
			if isLegacyFormat(r) {
				_ = json.NewEncoder(w).Encode(&provider.Response{
					Text:         ent.ResponseText,
					InputTokens:  ent.InputTokens,
					OutputTokens: ent.OutputTokens,
					Cost:         0,
					Provider:     ent.Provider,
					Model:        ent.Model,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(openAIChatResponse{
				ID:      newCompletionID(),
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   ent.Model,
				Choices: []openAIChatChoice{{
					Index:        0,
					Message:      openAIChatMessage{Role: "assistant", Content: ent.ResponseText},
					FinishReason: "stop",
				}},
				Usage: openAIUsage{
					PromptTokens:     ent.InputTokens,
					CompletionTokens: ent.OutputTokens,
					TotalTokens:      ent.InputTokens + ent.OutputTokens,
				},
				OmniRoute: telemetry,
			})
			return
		}
	}

	// 2. Route through Circuit-Broken Failover Router
	resp, err := h.Router.ExecuteComplete(r.Context(), req, strategyOverride)
	durMs := float64(time.Since(start).Microseconds()) / 1000.0
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		status := http.StatusBadGateway
		if !provider.IsRetryableError(err) {
			status = http.StatusBadRequest
		}
		if h.Demo != nil {
			h.Demo.RecordChat(sid, demo.RequestEvent{
				Route:     "/v1/chat/completions",
				Method:    "POST",
				Cache:     cacheOutcome,
				Prompt:    req.LastUserPrompt(),
				LatencyMs: durMs,
				Status:    status,
				Message:   err.Error(),
			})
		}
		writeJSONError(w, status, "upstream_provider_error", err.Error())
		return
	}

	if h.Pricing != nil {
		resp.Cost = h.Pricing.CalculateCost(resp.Provider, resp.InputTokens, resp.OutputTokens)
	}
	metrics.TokensTotal.WithLabelValues(resp.Provider, "input").Add(float64(resp.InputTokens))
	metrics.TokensTotal.WithLabelValues(resp.Provider, "output").Add(float64(resp.OutputTokens))
	if resp.Cost > 0 {
		metrics.CostUSDTotal.WithLabelValues(resp.Provider).Add(resp.Cost)
	}

	// 3. Populate Two-Tier Cache & Fire-and-Forget Cloud Observability
	h.storeCompletion(r, prepared, resp)
	promptSummary := req.LastUserPrompt()
	if h.Demo != nil {
		h.Demo.RecordChat(sid, demo.RequestEvent{
			Route:         "/v1/chat/completions",
			Method:        "POST",
			Provider:      resp.Provider,
			Model:         resp.Model,
			Cache:         cacheOutcome,
			Prompt:        promptSummary,
			LatencyMs:     durMs,
			CostUSD:       resp.Cost,
			FailoverCount: resp.FailoverCount,
			Status:        200,
		})
	}
	if h.Logger != nil {
		h.Logger.LogRequest(promptSummary, resp.Provider, resp.InputTokens, resp.OutputTokens, resp.Cost, latencyMs)
	}
	if h.Tracer != nil {
		h.Tracer.TraceGeneration(promptSummary, resp.Text, resp.Provider, resp.Model, resp.InputTokens, resp.OutputTokens, resp.Cost, latencyMs)
	}

	finish := resp.FinishReason
	if finish == "" {
		finish = "stop"
	}
	telemetry := omniRouteTelemetry{
		Provider:      resp.Provider,
		Model:         resp.Model,
		Cache:         cacheOutcome,
		CostUSD:       resp.Cost,
		FailoverCount: resp.FailoverCount,
		LatencyMs:     latencyMs,
	}
	setTelemetryHeaders(w, telemetry)
	w.Header().Set("Content-Type", "application/json")

	if isLegacyFormat(r) {
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	_ = json.NewEncoder(w).Encode(openAIChatResponse{
		ID:      newCompletionID(),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   resp.Model,
		Choices: []openAIChatChoice{{
			Index:        0,
			Message:      openAIChatMessage{Role: "assistant", Content: resp.Text},
			FinishReason: finish,
		}},
		Usage: openAIUsage{
			PromptTokens:     resp.InputTokens,
			CompletionTokens: resp.OutputTokens,
			TotalTokens:      resp.InputTokens + resp.OutputTokens,
		},
		OmniRoute: telemetry,
	})
}

func writeSSEJSON(w http.ResponseWriter, flusher http.Flusher, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}

func (h *ChatHandler) handleStream(w http.ResponseWriter, r *http.Request, req provider.ChatRequest, sid, strategyOverride string, prepared cache.PreparedRequest) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "server_error", "Streaming not supported by response writer")
		return
	}

	start := time.Now()
	thresholdOverride := parseThresholdOverride(r)
	legacySSE := isLegacyFormat(r)
	compID := newCompletionID()
	created := time.Now().Unix()

	// 1. Check Two-Tier Cache for instant SSE replay (<5ms TTFT, $0 cost!)
	cacheOutcome := string(cache.OutcomeBypass)
	if h.Cache != nil {
		res := h.Cache.LookupPrepared(r.Context(), prepared, thresholdOverride)
		cacheOutcome = string(res.Outcome)
		if (res.Outcome == cache.OutcomeExactHit || res.Outcome == cache.OutcomeSemanticHit) && res.Entry != nil {
			ent := res.Entry
			durMs := float64(time.Since(start).Microseconds()) / 1000.0
			telemetry := omniRouteTelemetry{
				Provider:     ent.Provider,
				Model:        ent.Model,
				Cache:        string(res.Outcome),
				Similarity:   res.Similarity,
				CostUSD:      0,
				CostSavedUSD: ent.OriginalCost,
				LatencyMs:    time.Since(start).Milliseconds(),
			}
			if h.Demo != nil {
				h.Demo.RecordChat(sid, demo.RequestEvent{
					Route:         "/v1/chat/completions",
					Method:        "POST",
					Provider:      ent.Provider,
					Model:         ent.Model,
					Cache:         string(res.Outcome),
					Similarity:    res.Similarity,
					Prompt:        req.LastUserPrompt(),
					MatchedPrompt: ent.Prompt,
					LatencyMs:     durMs,
					CostSavedUSD:  ent.OriginalCost,
					Status:        200,
				})
			}
			setTelemetryHeaders(w, telemetry)
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.Header().Set("X-Accel-Buffering", "no")

			if legacySSE {
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", strings.ReplaceAll(ent.ResponseText, "\n", "\\n"))
				flusher.Flush()
				return
			}

			// Replay cached response in clean OpenAI SSE delta chunks
			writeSSEJSON(w, flusher, openAIStreamChunk{
				ID: compID, Object: "chat.completion.chunk", Created: created, Model: ent.Model,
				Choices: []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{Role: "assistant"}}},
			})
			writeSSEJSON(w, flusher, openAIStreamChunk{
				ID: compID, Object: "chat.completion.chunk", Created: created, Model: ent.Model,
				Choices: []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{Content: ent.ResponseText}}},
			})
			stopStr := "stop"
			writeSSEJSON(w, flusher, openAIStreamChunk{
				ID: compID, Object: "chat.completion.chunk", Created: created, Model: ent.Model,
				Choices:   []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{}, FinishReason: &stopStr}},
				Usage:     &openAIUsage{PromptTokens: ent.InputTokens, CompletionTokens: ent.OutputTokens, TotalTokens: ent.InputTokens + ent.OutputTokens},
				OmniRoute: &telemetry,
			})
			fmt.Fprintf(w, "data: [DONE]\n\n")
			flusher.Flush()
			return
		}
	}

	// 2. Live Upstream SSE Stream with Pre-First-Chunk Failover
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set("X-OmniRoute-Cache", cacheOutcome)

	chunkChan := make(chan provider.Chunk, 16)
	type streamOutcome struct {
		res *router.StreamResult
		err error
	}
	doneChan := make(chan streamOutcome, 1)

	go func() {
		res, err := h.Router.ExecuteStream(r.Context(), req, strategyOverride, chunkChan)
		doneChan <- streamOutcome{res: res, err: err}
	}()

	var fullText strings.Builder
	inTokens, outTokens := 0, 0
	finish := "stop"
	sentRole := false

	for chunk := range chunkChan {
		if chunk.FinishReason != "" {
			finish = chunk.FinishReason
		}
		if chunk.InputTokens > 0 {
			inTokens = chunk.InputTokens
		}
		if chunk.OutputTokens > 0 {
			outTokens = chunk.OutputTokens
		}
		if chunk.Text == "" {
			continue
		}
		fullText.WriteString(chunk.Text)

		if legacySSE {
			safe := strings.ReplaceAll(chunk.Text, "\n", "\\n")
			fmt.Fprintf(w, "data: %s\n\n", safe)
			flusher.Flush()
			continue
		}

		if !sentRole {
			sentRole = true
			writeSSEJSON(w, flusher, openAIStreamChunk{
				ID: compID, Object: "chat.completion.chunk", Created: created, Model: req.Model,
				Choices: []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{Role: "assistant"}}},
			})
		}
		writeSSEJSON(w, flusher, openAIStreamChunk{
			ID: compID, Object: "chat.completion.chunk", Created: created, Model: req.Model,
			Choices: []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{Content: chunk.Text}}},
		})
	}

	outcome := <-doneChan
	durMs := float64(time.Since(start).Microseconds()) / 1000.0
	latencyMs := time.Since(start).Milliseconds()

	if outcome.err != nil {
		if h.Demo != nil {
			h.Demo.RecordChat(sid, demo.RequestEvent{
				Route:     "/v1/chat/completions",
				Method:    "POST",
				Cache:     cacheOutcome,
				Prompt:    req.LastUserPrompt(),
				LatencyMs: durMs,
				Status:    http.StatusBadGateway,
				Message:   outcome.err.Error(),
			})
		}
		if legacySSE {
			fmt.Fprintf(w, "data: [ERROR] %v\n\n", outcome.err)
		} else {
			writeSSEJSON(w, flusher, map[string]any{
				"error": map[string]any{"message": outcome.err.Error(), "type": "stream_error"},
			})
		}
		fmt.Fprintf(w, "data: [DONE]\n\n")
		flusher.Flush()
		return
	}

	text := fullText.String()
	if inTokens == 0 {
		inTokens = provider.EstimateTokens(req.LastUserPrompt())
	}
	if outTokens == 0 {
		outTokens = provider.EstimateTokens(text)
	}

	provName, modelName, failovers := "unknown", req.Model, 0
	if outcome.res != nil {
		provName = outcome.res.Provider
		modelName = outcome.res.Model
		failovers = outcome.res.FailoverCount
	}

	cost := 0.0
	if h.Pricing != nil {
		cost = h.Pricing.CalculateCost(provName, inTokens, outTokens)
	}
	metrics.TokensTotal.WithLabelValues(provName, "input").Add(float64(inTokens))
	metrics.TokensTotal.WithLabelValues(provName, "output").Add(float64(outTokens))
	if cost > 0 {
		metrics.CostUSDTotal.WithLabelValues(provName).Add(cost)
	}

	synthResp := &provider.Response{
		Text:          text,
		InputTokens:   inTokens,
		OutputTokens:  outTokens,
		Cost:          cost,
		Provider:      provName,
		Model:         modelName,
		FinishReason:  finish,
		FailoverCount: failovers,
	}
	h.storeCompletion(r, prepared, synthResp)
	promptSummary := req.LastUserPrompt()
	if h.Demo != nil {
		h.Demo.RecordChat(sid, demo.RequestEvent{
			Route:         "/v1/chat/completions",
			Method:        "POST",
			Provider:      provName,
			Model:         modelName,
			Cache:         cacheOutcome,
			Prompt:        promptSummary,
			LatencyMs:     durMs,
			CostUSD:       cost,
			FailoverCount: failovers,
			Status:        200,
		})
	}
	if h.Logger != nil {
		h.Logger.LogRequest(promptSummary, provName, inTokens, outTokens, cost, latencyMs)
	}
	if h.Tracer != nil {
		h.Tracer.TraceGeneration(promptSummary, text, provName, modelName, inTokens, outTokens, cost, latencyMs)
	}

	if !legacySSE {
		telemetry := omniRouteTelemetry{
			Provider:      provName,
			Model:         modelName,
			Cache:         cacheOutcome,
			CostUSD:       cost,
			FailoverCount: failovers,
			LatencyMs:     latencyMs,
		}
		writeSSEJSON(w, flusher, openAIStreamChunk{
			ID: compID, Object: "chat.completion.chunk", Created: created, Model: modelName,
			Choices:   []openAIStreamChoice{{Index: 0, Delta: openAIStreamDelta{}, FinishReason: &finish}},
			Usage:     &openAIUsage{PromptTokens: inTokens, CompletionTokens: outTokens, TotalTokens: inTokens + outTokens},
			OmniRoute: &telemetry,
		})
	}

	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

// The guest demo follows a refresh immediately with a paraphrase. Finish the
// bounded cache write before completing that refresh so the next lookup can see it.
func (h *ChatHandler) storeCompletion(r *http.Request, prepared cache.PreparedRequest, resp *provider.Response) {
	if h.Cache == nil {
		return
	}
	if h.Demo != nil && h.Demo.IsDemoSessionRequest(r) &&
		strings.EqualFold(strings.TrimSpace(r.Header.Get("X-OmniRoute-Cache")), "refresh") {
		h.Cache.StorePrepared(r.Context(), prepared, resp)
		return
	}
	go h.Cache.StorePrepared(context.Background(), prepared, resp)
}
