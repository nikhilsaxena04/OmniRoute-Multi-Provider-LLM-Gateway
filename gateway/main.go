package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/nikhilsaxena04/omni-router/cache"
	"github.com/nikhilsaxena04/omni-router/config"
	"github.com/nikhilsaxena04/omni-router/demo"
	"github.com/nikhilsaxena04/omni-router/handlers"
	"github.com/nikhilsaxena04/omni-router/middleware"
	"github.com/nikhilsaxena04/omni-router/provider"
	"github.com/nikhilsaxena04/omni-router/router"
	"github.com/nikhilsaxena04/omni-router/ui"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func buildProviders(cfg *config.Config) []provider.Provider {
	names := make([]string, 0, len(cfg.Providers))
	for name := range cfg.Providers {
		names = append(names, name)
	}
	sort.Strings(names)

	allProviders := make([]provider.Provider, 0, len(names))
	for _, name := range names {
		pcfg := cfg.Providers[name]
		switch pcfg.Type {
		case "openai":
			allProviders = append(allProviders, provider.NewOpenAIProvider(pcfg, name))
		case "claude", "anthropic":
			allProviders = append(allProviders, provider.NewClaudeProvider(pcfg, name))
		case "gemini":
			allProviders = append(allProviders, provider.NewGeminiProvider(pcfg, name))
		case "deepseek":
			allProviders = append(allProviders, provider.NewDeepSeekProvider(pcfg, name))
		case "demo", "sandbox":
			allProviders = append(allProviders, provider.NewDemoProvider(pcfg, name))
		default:
			allProviders = append(allProviders, provider.NewOpenAIProvider(pcfg, name))
		}
	}
	return allProviders
}

func runDoctor(cfgDir string) int {
	providersPath := filepath.Join(cfgDir, "providers.yaml")
	routingPath := filepath.Join(cfgDir, "routing.yaml")
	pricingPath := filepath.Join(cfgDir, "pricing.yaml")

	cfg, err := config.Load(providersPath, routingPath, pricingPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[FAIL] Configuration error: %v\n", err)
		return 1
	}

	fmt.Println("OMNIROUTE DOCTOR // CONFIGURATION & READINESS REPORT")
	fmt.Println("------------------------------------------------------------")
	fmt.Printf("Port              : %s\n", cfg.Port)
	fmt.Printf("Auth Enabled      : %v\n", cfg.GatewayAPIKey != "")
	fmt.Printf("Web UI Enabled    : %v\n", cfg.UIEnabled)
	fmt.Printf("Routing Strategy  : %s (cost_threshold=%.3f)\n", cfg.Routing.Strategy, cfg.Routing.CostThreshold)
	fmt.Printf("Semantic Cache    : enabled=%v backend=%s threshold=%.2f\n", cfg.Cache.Enabled, cfg.Cache.Backend, cfg.Cache.SimilarityThreshold)
	fmt.Printf("Active Providers  : %d\n", len(cfg.Providers))
	for _, p := range cfg.Routing.Priorities {
		pc := cfg.Providers[p]
		fmt.Printf("  [ACTIVE]  %-26s type=%-8s tier=%-10s model=%s\n", p, pc.Type, pc.Tier, pc.Model)
	}
	if len(cfg.SkippedProviders) > 0 {
		fmt.Printf("Inactive Slots    : %d (auto-activate by setting key in .env)\n", len(cfg.SkippedProviders))
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Println("[OK] Ready to serve traffic.")
	return 0
}

func main() {
	doctorFlag := flag.Bool("doctor", false, "Validate configuration and print active provider report")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfgDir := config.ResolveConfigDir()
	if *doctorFlag || (len(os.Args) > 1 && os.Args[1] == "doctor") {
		os.Exit(runDoctor(cfgDir))
	}

	providersPath := filepath.Join(cfgDir, "providers.yaml")
	routingPath := filepath.Join(cfgDir, "routing.yaml")
	pricingPath := filepath.Join(cfgDir, "pricing.yaml")

	cfg, err := config.Load(providersPath, routingPath, pricingPath)
	if err != nil {
		slog.Error("Failed to load configuration", "error", err)
		os.Exit(1)
	}

	if cfg.GatewayAPIKey == "" {
		slog.Warn("Running without GATEWAY_API_KEY (open local/demo mode). Set GATEWAY_API_KEY in production!")
	}

	allProviders := buildProviders(cfg)
	rtr := router.NewRouter(&cfg.Routing, &cfg.Pricing, allProviders)
	cacheEngine := cache.NewEngine(cfg.Cache)
	embedder := cache.SelectEmbedder(cfg.Cache.Embedding)
	demoMgr := demo.NewManager(cfg.DemoMode)
	requireStats := strings.EqualFold(strings.TrimSpace(os.Getenv("REQUIRE_EXISTING_PUBLIC_STATS")), "true")
	statsStore, err := demo.NewStatsStoreFromEnv(requireStats)
	if err != nil {
		slog.Error("Public stats storage configuration failed", "error", err)
		os.Exit(1)
	}
	if err := demoMgr.AttachStatsStore(statsStore); err != nil {
		if requireStats {
			slog.Error("Cannot load existing public stats", "error", err)
			os.Exit(1)
		}
		slog.Warn("Failed to load persisted public stats", "error", err)
	}
	if requireStats && demoMgr.PublicStats().RequestsServed == 0 {
		slog.Error("The public stats store has no saved requests. Check that it is the existing deployment's store.")
		os.Exit(1)
	}
	clientLimiter := middleware.NewClientRateLimiter(cfg.Routing.ClientRateLimitRPM, cfg.Routing.ClientBurst)

	supabaseLogger := middleware.NewSupabaseLogger(
		os.Getenv("SUPABASE_URL"),
		os.Getenv("SUPABASE_ANON_KEY"),
	)
	langfuseTracer := middleware.NewLangfuseTracer(
		os.Getenv("LANGFUSE_HOST"),
		os.Getenv("LANGFUSE_PUBLIC_KEY"),
		os.Getenv("LANGFUSE_SECRET_KEY"),
	)

	slog.Info("OmniRoute initialized",
		"active_providers", len(allProviders),
		"skipped_providers", len(cfg.SkippedProviders),
		"cache_enabled", cfg.Cache.Enabled,
		"cache_backend", cfg.Cache.Backend,
		"ui_enabled", cfg.UIEnabled,
		"demo_mode", cfg.DemoMode,
	)

	startedAt := time.Now()
	mux := http.NewServeMux()

	// Liveness & Readiness Probes
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		healthy := rtr.HealthyCount()
		w.Header().Set("Content-Type", "application/json")
		if healthy == 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": false, "healthy_providers": 0})
			return
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "healthy_providers": healthy})
	})

	// Protected API Handlers (Auth + Token-Bucket Client Rate Limiter)
	protect := func(h http.Handler) http.Handler {
		return middleware.Auth(cfg.GatewayAPIKey, demoMgr, clientLimiter.Wrap(h))
	}

	mux.Handle("/v1/chat/completions", protect(&handlers.ChatHandler{
		Router:  rtr,
		Cache:   cacheEngine,
		Pricing: &cfg.Pricing,
		Logger:  supabaseLogger,
		Tracer:  langfuseTracer,
		Demo:    demoMgr,
	}))
	mux.Handle("/v1/compare", protect(&handlers.CompareHandler{
		Providers: allProviders,
		Pricing:   &cfg.Pricing,
		Logger:    supabaseLogger,
		Tracer:    langfuseTracer,
		Demo:      demoMgr,
	}))
	mux.Handle("/v1/models", protect(&handlers.ModelsHandler{Router: rtr}))
	mux.Handle("/v1/embeddings", protect(&handlers.EmbeddingsHandler{Embedder: embedder}))
	mux.Handle("/v1/status", protect(&handlers.StatusHandler{
		Router:           rtr,
		Cache:            cacheEngine,
		Config:           cfg,
		StartedAt:        startedAt,
		SkippedProviders: cfg.SkippedProviders,
		Demo:             demoMgr,
	}))
	mux.Handle("/v1/cache", protect(&handlers.CacheAdminHandler{Cache: cacheEngine, Demo: demoMgr}))
	mux.Handle("/v1/cache/stats", protect(&handlers.CacheAdminHandler{Cache: cacheEngine, Demo: demoMgr}))
	mux.Handle("/v1/admin/circuit", protect(&handlers.CircuitAdminHandler{Router: rtr, Demo: demoMgr}))

	// Dashboard & Landing Stats Endpoints (session-aware)
	mux.Handle("/api/stats", &handlers.StatsHandler{
		Router:           rtr,
		Cache:            cacheEngine,
		Config:           cfg,
		Demo:             demoMgr,
		SkippedProviders: cfg.SkippedProviders,
	})
	mux.Handle("/api/stats/public", &handlers.PublicStatsHandler{Demo: demoMgr})
	mux.Handle("/api/events", &handlers.EventsHandler{Demo: demoMgr})

	// Prometheus Metrics
	mux.Handle("/metrics", promhttp.Handler())

	// Embedded Product Guide PDF (viewer page + raw inline PDF, with legacy /case-study redirects), favicons & OpenGraph image
	mux.Handle("/product-guide", ui.ProductGuidePageHandler())
	mux.Handle("/product-guide/", ui.ProductGuidePageHandler())
	mux.Handle("/product-guide.pdf", ui.ProductGuideHandler())
	mux.Handle("/case-study", ui.CaseStudyPageHandler())
	mux.Handle("/case-study/", ui.CaseStudyPageHandler())
	mux.Handle("/case-study.pdf", ui.CaseStudyHandler())
	mux.Handle("/omniroute-case-study.pdf", ui.CaseStudyHandler())
	mux.Handle("/favicon.ico", ui.FaviconHandler())
	mux.Handle("/favicon.svg", ui.FaviconSVGHandler())
	mux.Handle("/og.png", ui.OGImageHandler())
	mux.Handle("/omniroute-poster.webp", ui.PosterImageHandler())

	// Embedded Zero-Dependency Control-Plane Web UI (/ and /ui/*)
	if cfg.UIEnabled {
		uiBase := ui.Handler()
		uiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.DemoMode && (r.URL.Path == "/" || r.URL.Path == "/ui" || r.URL.Path == "/ui/" || r.URL.Path == "/index.html") {
				demoMgr.EnsureSession(w, r)
			}
			uiBase.ServeHTTP(w, r)
		})
		mux.Handle("/ui/", uiHandler)
		mux.Handle("/ui", uiHandler)
		mux.Handle("/", uiHandler)
	}

	rootHandler := middleware.RequestContext(os.Getenv("CORS_ALLOWED_ORIGINS"), mux)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           rootHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Support hot-reloading routing & pricing configs on SIGHUP without dropping connections
	sighup := make(chan os.Signal, 1)
	signal.Notify(sighup, syscall.SIGHUP)
	go func() {
		for range sighup {
			reloaded, err := config.Load(providersPath, routingPath, pricingPath)
			if err != nil {
				slog.Error("SIGHUP config reload failed (keeping previous config)", "error", err)
				continue
			}
			rtr.UpdateConfig(&reloaded.Routing, &reloaded.Pricing)
			slog.Info("Hot-reloaded routing and pricing config via SIGHUP")
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("Starting OmniRoute Gateway",
			"port", cfg.Port,
			"ui_url", fmt.Sprintf("http://localhost:%s/ui", cfg.Port),
			"openai_base_url", fmt.Sprintf("http://localhost:%s/v1", cfg.Port),
		)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("Shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Server forced to shutdown", "error", err)
	}
	if err := demoMgr.FlushStats(shutdownCtx); err != nil {
		slog.Warn("Failed to flush public stats on shutdown", "error", err)
	}
	slog.Info("Server exited properly")
}
