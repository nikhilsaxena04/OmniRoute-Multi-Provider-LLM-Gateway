package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/middleware"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/router"
)

func TestDemoMode_TwoSessionsIsolatedAndProtected(t *testing.T) {
	testDemoSessions(t, config.DefaultCacheConfig())
}

func TestDemoMode_RedisSessionIsolation(t *testing.T) {
	addr := os.Getenv("OMNIROUTE_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set OMNIROUTE_TEST_REDIS_ADDR to a disposable Redis instance")
	}
	cfg := config.DefaultCacheConfig()
	cfg.Backend = "redis"
	cfg.DefaultTTL = "1m"
	cfg.Redis.Addr = addr
	cfg.Redis.Password = os.Getenv("OMNIROUTE_TEST_REDIS_PASSWORD")
	cfg.Redis.KeyPrefix = fmt.Sprintf("omniroute:test:%d:", time.Now().UnixNano())
	testDemoSessions(t, cfg)
}

func testDemoSessions(t *testing.T, cacheCfg config.CacheConfig) {
	t.Helper()
	p1 := provider.NewDemoProvider(&config.ProviderConfig{
		Model:              "omni-demo-fast",
		Type:               "demo",
		Tier:               "zero-login",
		SimulatedLatencyMs: 10,
	}, "velocity_wafer_8b")
	p2 := provider.NewDemoProvider(&config.ProviderConfig{
		Model:              "omni-demo-balanced",
		Type:               "demo",
		Tier:               "zero-login",
		SimulatedLatencyMs: 15,
	}, "flash_lite_v2")

	pricing := &config.PricingConfig{
		Pricing: map[string]config.ProviderPricing{
			"velocity_wafer_8b": {InputPer1M: 0.06, OutputPer1M: 0.08},
			"flash_lite_v2":     {InputPer1M: 0.075, OutputPer1M: 0.30},
		},
	}
	rtr := router.NewRouter(&config.RoutingConfig{
		Strategy:   "priority",
		Priorities: []string{"velocity_wafer_8b", "flash_lite_v2"},
	}, pricing, []provider.Provider{p1, p2})

	cacheCfg.Embedding.Provider = "local"
	cacheCfg.SimilarityThreshold = 0.78
	cacheEng := cache.NewEngine(cacheCfg)
	demoMgr := demo.NewManager(true)

	chatH := middleware.Auth("secret-api-key", demoMgr, &ChatHandler{
		Router:  rtr,
		Cache:   cacheEng,
		Pricing: pricing,
		Demo:    demoMgr,
	})
	circuitH := middleware.Auth("secret-api-key", demoMgr, &CircuitAdminHandler{Router: rtr, Demo: demoMgr})
	cacheH := middleware.Auth("secret-api-key", demoMgr, &CacheAdminHandler{Cache: cacheEng, Demo: demoMgr})
	statsH := &StatsHandler{
		Router:           rtr,
		Cache:            cacheEng,
		Config:           &config.Config{DemoMode: true},
		Demo:             demoMgr,
		SkippedProviders: map[string]string{"claude_3_5_haiku": "missing CLAUDE_API_KEY"},
	}

	// Raw unauthenticated API call without demo cookie must get 401 when GATEWAY_API_KEY is set
	unauthReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"auto","prompt":"hello"}`))
	unauthRec := httptest.NewRecorder()
	chatH.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key or cookie, got %d", unauthRec.Code)
	}

	// Issue two separate browser sessions via /api/stats
	sARec := httptest.NewRecorder()
	statsH.ServeHTTP(sARec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	cookieA := sARec.Result().Cookies()[0]

	sBRec := httptest.NewRecorder()
	statsH.ServeHTTP(sBRec, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	cookieB := sBRec.Result().Cookies()[0]

	// Verify initial stats have null averages/hit_rate and never leak env var names
	var initStats map[string]any
	_ = json.Unmarshal(sARec.Body.Bytes(), &initStats)
	if initStats["hit_rate"] != nil || initStats["avg_cached_ms"] != nil {
		t.Fatalf("expected nil hit_rate and avg_cached_ms initially, got %v", initStats)
	}
	if strings.Contains(sARec.Body.String(), "CLAUDE_API_KEY") {
		t.Fatalf("DEMO_MODE /api/stats must not expose raw env var names")
	}

	// Session A trips velocity_wafer_8b
	tripReq := httptest.NewRequest(http.MethodPost, "/v1/admin/circuit", bytes.NewBufferString(`{"provider":"velocity_wafer_8b","action":"trip"}`))
	tripReq.AddCookie(cookieA)
	tripReq.RemoteAddr = "10.0.0.1:1234"
	tripRec := httptest.NewRecorder()
	circuitH.ServeHTTP(tripRec, tripReq)
	if tripRec.Code != http.StatusOK {
		t.Fatalf("trip failed: %d %s", tripRec.Code, tripRec.Body.String())
	}

	// Session A chat fails over to flash_lite_v2
	chatAReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"auto","messages":[{"role":"user","content":"What HTTP status code means Too Many Requests?"}]}`))
	chatAReq.AddCookie(cookieA)
	chatAReq.RemoteAddr = "10.0.0.1:1234"
	chatARec := httptest.NewRecorder()
	chatH.ServeHTTP(chatARec, chatAReq)
	if chatARec.Code != http.StatusOK || chatARec.Header().Get("X-OmniRoute-Provider") != "flash_lite_v2" {
		t.Fatalf("expected session A failover to flash_lite_v2, got status=%d prov=%s", chatARec.Code, chatARec.Header().Get("X-OmniRoute-Provider"))
	}

	// Session B chat still hits velocity_wafer_8b AND misses cache (isolated from A)
	chatBReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"auto","messages":[{"role":"user","content":"What HTTP status code means Too Many Requests?"}]}`))
	chatBReq.AddCookie(cookieB)
	chatBReq.RemoteAddr = "10.0.0.2:1234"
	chatBRec := httptest.NewRecorder()
	chatH.ServeHTTP(chatBRec, chatBReq)
	if chatBRec.Code != http.StatusOK || chatBRec.Header().Get("X-OmniRoute-Provider") != "velocity_wafer_8b" {
		t.Fatalf("expected session B to hit velocity_wafer_8b unaffected, got status=%d prov=%s", chatBRec.Code, chatBRec.Header().Get("X-OmniRoute-Provider"))
	}
	if chatBRec.Header().Get("X-OmniRoute-Cache") != "MISS" {
		t.Fatalf("expected session B cache MISS isolated from A, got %s", chatBRec.Header().Get("X-OmniRoute-Cache"))
	}

	waitForCacheEntries(t, cacheEng, 2)
	// Inspect the cache directly so a miss cannot repopulate either session.
	checkReuse := func(cookie *http.Cookie, exact, semantic cache.LookupOutcome) {
		t.Helper()
		for prompt, want := range map[string]cache.LookupOutcome{
			"What HTTP status code means Too Many Requests?":                     exact,
			"Which HTTP code is returned for rate limiting / too many requests?": semantic,
		} {
			prepared := cacheEng.Prepare("", cookie.Value, demoCacheStrategyPrefix, provider.ChatRequest{Model: "auto", Prompt: prompt}, "")
			if got := cacheEng.LookupPrepared(t.Context(), prepared, 0).Outcome; got != want {
				t.Fatalf("lookup %q got %s, want %s", prompt, got, want)
			}
		}
	}
	checkReuse(cookieA, cache.OutcomeExactHit, cache.OutcomeSemanticHit)
	checkReuse(cookieB, cache.OutcomeExactHit, cache.OutcomeSemanticHit)

	// Session A purges its cache -> Session B still gets EXACT_HIT!
	delReq := httptest.NewRequest(http.MethodDelete, "/v1/cache", nil)
	delReq.AddCookie(cookieA)
	delRec := httptest.NewRecorder()
	cacheH.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("cache delete failed: %d", delRec.Code)
	}

	var purge struct {
		Entries int  `json:"entries_purged"`
		Scoped  bool `json:"session_scoped"`
	}
	if err := json.Unmarshal(delRec.Body.Bytes(), &purge); err != nil || !purge.Scoped || purge.Entries != 1 {
		t.Fatalf("unexpected purge receipt: %s", delRec.Body)
	}
	checkReuse(cookieA, cache.OutcomeMiss, cache.OutcomeMiss)
	checkReuse(cookieB, cache.OutcomeExactHit, cache.OutcomeSemanticHit)

	chatB2Req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"auto","messages":[{"role":"user","content":"What HTTP status code means Too Many Requests?"}]}`))
	chatB2Req.AddCookie(cookieB)
	chatB2Req.RemoteAddr = "10.0.0.2:1234"
	chatB2Rec := httptest.NewRecorder()
	chatH.ServeHTTP(chatB2Rec, chatB2Req)
	if chatB2Rec.Header().Get("X-OmniRoute-Cache") != "EXACT_HIT" {
		t.Fatalf("expected session B cache intact after session A purge, got %s", chatB2Rec.Header().Get("X-OmniRoute-Cache"))
	}

	// Prompt > 2,000 chars rejected with 400
	longPrompt := strings.Repeat("a", 2001)
	longReq := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewBufferString(`{"model":"auto","prompt":"`+longPrompt+`"}`))
	longReq.AddCookie(cookieA)
	longReq.RemoteAddr = "10.0.0.1:1234"
	longRec := httptest.NewRecorder()
	chatH.ServeHTTP(longRec, longReq)
	if longRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >2000 char prompt, got %d", longRec.Code)
	}
}
