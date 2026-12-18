package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/router"
)

func TestPublicDemoUsesSimulatorsAndHonorsExplicitProviders(t *testing.T) {
	manager := demo.NewManager(true)
	makeProvider := func(name, kind string) provider.Provider {
		return provider.NewDemoProvider(&config.ProviderConfig{
			Type: kind, Model: name, SimulatedLatencyMs: 5,
		}, name)
	}
	providers := []provider.Provider{makeProvider("live", "openai"), makeProvider("demo-a", "demo"), makeProvider("demo-b", "demo")}
	rtr := router.NewRouter(&config.RoutingConfig{Priorities: []string{"live", "demo-a", "demo-b"}}, nil, providers)
	chat := &ChatHandler{Router: rtr, Demo: manager}
	compare := &CompareHandler{Providers: providers, Demo: manager}
	admin := &CircuitAdminHandler{Router: rtr, Demo: manager}

	request := func(handler http.Handler, body string, cookie *http.Cookie, apiKey bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("X-OmniRoute-Cache", "bypass")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if apiKey {
			req.Header.Set("Authorization", "Bearer test")
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("status %d: %s", res.Code, res.Body)
		}
		return res
	}
	initial := request(chat, `{"model":"auto","prompt":"hello"}`, nil, false)
	if got := initial.Header().Get("X-OmniRoute-Provider"); got != "demo-a" {
		t.Fatalf("guest auto provider = %q", got)
	}
	cookie := initial.Result().Cookies()[0]
	request(admin, `{"provider":"demo-a","action":"trip"}`, cookie, false)
	relay := request(chat, `{"model":"auto","prompt":"hello"}`, cookie, false)
	if relay.Header().Get("X-OmniRoute-Provider") != "demo-b" || relay.Header().Get("X-OmniRoute-Failover-Count") != "1" {
		t.Fatalf("wrong guest failover: %v", relay.Header())
	}
	other := request(chat, `{"model":"auto","prompt":"hello"}`, nil, false)
	if other.Header().Get("X-OmniRoute-Provider") != "demo-a" {
		t.Fatal("session trip affected a second session")
	}

	compared := request(compare, `{"prompt":"hello"}`, cookie, false)
	var comparison CompareResponse
	if err := json.Unmarshal(compared.Body.Bytes(), &comparison); err != nil {
		t.Fatal(err)
	}
	if len(comparison.Results) != 2 || comparison.Results[0].Provider != "demo-a" ||
		comparison.Results[0].Skipped == "" || comparison.Results[0].Response != nil ||
		comparison.Results[1].Provider != "demo-b" || comparison.Results[1].Response == nil {
		t.Fatalf("wrong default comparison: %+v", comparison.Results)
	}

	explicit := request(compare, `{"prompt":"hello","providers":["live"]}`, cookie, false)
	if err := json.Unmarshal(explicit.Body.Bytes(), &comparison); err != nil {
		t.Fatal(err)
	}
	if len(comparison.Results) != 1 || comparison.Results[0].Provider != "live" || comparison.Results[0].Response == nil {
		t.Fatalf("wrong explicit comparison: %+v", comparison.Results)
	}
	if selected := request(chat, `{"model":"live","prompt":"hello"}`, cookie, false); selected.Header().Get("X-OmniRoute-Provider") != "live" {
		t.Fatal("explicit live selection did not call live")
	}
	if authenticated := request(chat, `{"model":"auto","prompt":"hello"}`, cookie, true); authenticated.Header().Get("X-OmniRoute-Provider") != "live" {
		t.Fatal("API-key traffic used the public demo selection")
	}
}

func TestKeylessChatUsesOnlyAnonymousUpstreams(t *testing.T) {
	limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			ReasoningEffort string `json:"reasoning_effort"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.ReasoningEffort != "low" {
			t.Errorf("primary reasoning effort=%q, decode error=%v", payload.ReasoningEffort, err)
		}
		http.Error(w, "primary fixture quota exhausted", http.StatusTooManyRequests)
	}))
	defer limited.Close()

	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("anonymous upstream received credentials")
		}
		var payload struct {
			Stream bool `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch call {
		case 1:
			_, _ = w.Write([]byte(`{"model":"fixture","choices":[{"message":{"content":"upstream fixture answer"},"finish_reason":"stop"}]}`))
		case 2:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"upstream fixture answer\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
		default:
			http.Error(w, "fixture temporarily offline", http.StatusServiceUnavailable)
		}
	}))
	defer upstream.Close()
	noAuth := false
	primary := provider.NewOpenAIProvider(&config.ProviderConfig{
		Type: "openai", AuthRequired: &noAuth, BaseURL: limited.URL, Model: "primary", ReasoningEffort: "low",
	}, "primary")
	keyless := provider.NewOpenAIProvider(&config.ProviderConfig{Type: "openai", AuthRequired: &noAuth, BaseURL: upstream.URL, Model: "fixture"}, "anonymous")
	// Both providers would return a successful script if they were incorrectly selected.
	credentialed := provider.NewDemoProvider(&config.ProviderConfig{Type: "openai", Model: "fixture"}, "credentialed")
	simulated := provider.NewDemoProvider(&config.ProviderConfig{Type: "demo", Model: "fixture"}, "simulated")
	priorities := []string{"credentialed", "simulated", "primary", "anonymous"}
	rtr := router.NewRouter(&config.RoutingConfig{Priorities: priorities}, nil, []provider.Provider{credentialed, simulated, primary, keyless})
	cfg := config.DefaultCacheConfig()
	cfg.Embedding.Provider = "local"
	engine := cache.NewEngine(cfg)
	handler := &ChatHandler{Router: rtr, Cache: engine, Demo: demo.NewManager(true)}
	for idx, want := range []string{"upstream fixture answer", "upstream fixture answer", "fixture temporarily offline"} {
		body, err := json.Marshal(provider.ChatRequest{Model: router.KeylessModel, Prompt: "What is a comet?", Stream: idx != 0})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(string(body)))
		req.Header.Set("X-OmniRoute-Cache", "refresh")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if !strings.Contains(res.Body.String(), want) {
			t.Fatalf("request %d did not report the real upstream result: %s", idx+1, res.Body)
		}
		if res.Header().Get("X-OmniRoute-Cache") != "BYPASS" {
			t.Fatalf("request %d used the cache", idx+1)
		}
		if idx == 2 && !strings.Contains(res.Body.String(), "primary fixture quota exhausted") {
			t.Fatalf("failed stream should also report the primary failure: %s", res.Body)
		}
	}
	if calls.Load() != 3 || engine.Stats().Entries != 0 {
		t.Fatalf("upstream calls=%d, cache entries=%d", calls.Load(), engine.Stats().Entries)
	}
}
