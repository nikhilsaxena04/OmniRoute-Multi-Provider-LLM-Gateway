package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

type ProviderConfig struct {
	BaseURL                  string  `yaml:"base_url" json:"base_url"`
	Model                    string  `yaml:"model" json:"model"`
	APIKeyEnv                string  `yaml:"api_key_env" json:"api_key_env,omitempty"`
	AltAPIKeyEnv             string  `yaml:"alt_api_key_env" json:"alt_api_key_env,omitempty"`
	Type                     string  `yaml:"type" json:"type"` // "openai", "claude", "gemini", "deepseek", "demo"
	AuthRequired             *bool   `yaml:"auth_required" json:"auth_required,omitempty"`
	Enabled                  *bool   `yaml:"enabled" json:"enabled,omitempty"`
	Description              string  `yaml:"description" json:"description,omitempty"`
	Tier                     string  `yaml:"tier" json:"tier,omitempty"` // "zero-login", "free-tier", "cloud", "local", "benchmark"
	SimulatedLatencyMs       int     `yaml:"simulated_latency_ms" json:"simulated_latency_ms,omitempty"`
	RateLimitRPM             float64 `yaml:"rate_limit_rpm" json:"rate_limit_rpm,omitempty"`
	ReasoningEffort          string  `yaml:"reasoning_effort" json:"reasoning_effort,omitempty"`
	InitialResponseTimeoutMs int     `yaml:"initial_response_timeout_ms" json:"initial_response_timeout_ms,omitempty"`
	TimeoutSeconds           int     `yaml:"timeout_seconds" json:"timeout_seconds,omitempty"`
	APIKey                   string  `yaml:"-" json:"-"`
}

// IsSimulated reports whether the provider runs locally with built-in responses.
func (p *ProviderConfig) IsSimulated() bool {
	return p != nil && (p.Type == "demo" || p.Type == "sandbox")
}

func (p *ProviderConfig) IsEnabled() bool {
	return p.Enabled == nil || *p.Enabled
}

func (p *ProviderConfig) RequiresAuth() bool {
	if p.AuthRequired != nil {
		return *p.AuthRequired
	}
	return p.Type != "demo"
}

type RoutingConfig struct {
	Strategy             string            `yaml:"strategy" json:"strategy"`
	Priorities           []string          `yaml:"priorities" json:"priorities"`
	CostThreshold        float64           `yaml:"cost_threshold" json:"cost_threshold"`
	ClientRateLimitRPM   float64           `yaml:"client_rate_limit_rpm" json:"client_rate_limit_rpm"`
	ClientBurst          float64           `yaml:"client_burst" json:"client_burst"`
	ProviderRateLimitRPM float64           `yaml:"provider_rate_limit_rpm" json:"provider_rate_limit_rpm"`
	Aliases              map[string]string `yaml:"aliases" json:"aliases,omitempty"`
}

type ProviderPricing struct {
	InputPer1M  float64 `yaml:"input_per_1m" json:"input_per_1m"`
	OutputPer1M float64 `yaml:"output_per_1m" json:"output_per_1m"`
}

type PricingConfig struct {
	Pricing map[string]ProviderPricing `yaml:"pricing" json:"pricing"`
}

func (c *PricingConfig) CalculateCost(providerName string, inputTokens, outputTokens int) float64 {
	if c == nil {
		return 0
	}
	p, ok := c.Pricing[providerName]
	if !ok {
		return 0
	}
	return (float64(inputTokens)/1_000_000)*p.InputPer1M + (float64(outputTokens)/1_000_000)*p.OutputPer1M
}

type CacheEmbeddingConfig struct {
	Provider   string `yaml:"provider" json:"provider"` // "auto", "local", "openai", "gemini", "ollama"
	BaseURL    string `yaml:"base_url" json:"base_url,omitempty"`
	Model      string `yaml:"model" json:"model,omitempty"`
	APIKeyEnv  string `yaml:"api_key_env" json:"api_key_env,omitempty"`
	Dimensions int    `yaml:"dimensions" json:"dimensions"`
}

type CacheRedisConfig struct {
	Addr      string `yaml:"addr" json:"addr"`
	Password  string `yaml:"password" json:"-"`
	DB        int    `yaml:"db" json:"db"`
	KeyPrefix string `yaml:"key_prefix" json:"key_prefix"`
}

type CacheConfig struct {
	Enabled             bool                 `yaml:"enabled" json:"enabled"`
	Backend             string               `yaml:"backend" json:"backend"` // "memory" | "redis"
	DefaultTTL          string               `yaml:"default_ttl" json:"default_ttl"`
	MaxEntries          int                  `yaml:"max_entries" json:"max_entries"`
	MaxTemperature      float64              `yaml:"max_temperature" json:"max_temperature"`
	ExactEnabled        bool                 `yaml:"exact_enabled" json:"exact_enabled"`
	SemanticEnabled     bool                 `yaml:"semantic_enabled" json:"semantic_enabled"`
	SimilarityThreshold float64              `yaml:"similarity_threshold" json:"similarity_threshold"`
	LookupTimeoutMs     int                  `yaml:"lookup_timeout_ms" json:"lookup_timeout_ms"`
	Embedding           CacheEmbeddingConfig `yaml:"embedding" json:"embedding"`
	Redis               CacheRedisConfig     `yaml:"redis" json:"redis"`
}

func (c *CacheConfig) TTLDuration() time.Duration {
	if c.DefaultTTL == "" {
		return 24 * time.Hour
	}
	d, err := time.ParseDuration(c.DefaultTTL)
	if err != nil || d <= 0 {
		return 24 * time.Hour
	}
	return d
}

func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		Enabled:             true,
		Backend:             "memory",
		DefaultTTL:          "24h",
		MaxEntries:          5000,
		MaxTemperature:      0.4,
		ExactEnabled:        true,
		SemanticEnabled:     true,
		SimilarityThreshold: 0.84,
		LookupTimeoutMs:     300,
		Embedding: CacheEmbeddingConfig{
			Provider:   "auto",
			Model:      "text-embedding-3-small",
			Dimensions: 384,
		},
		Redis: CacheRedisConfig{
			Addr:      "localhost:6379",
			KeyPrefix: "omniroute:cache:",
		},
	}
}

type Config struct {
	Providers        map[string]*ProviderConfig `yaml:"providers"`
	SkippedProviders map[string]string          `yaml:"-"`
	Routing          RoutingConfig              `yaml:"-"`
	Pricing          PricingConfig              `yaml:"-"`
	Cache            CacheConfig                `yaml:"-"`
	Port             string                     `yaml:"-"`
	GatewayAPIKey    string                     `yaml:"-"`
	UIEnabled        bool                       `yaml:"-"`
	DemoMode         bool                       `yaml:"-"`
}

// IsPlaceholderSecret detects template values copied verbatim from .env.example.
func IsPlaceholderSecret(val string) bool {
	v := strings.TrimSpace(val)
	if v == "" {
		return true
	}
	lower := strings.ToLower(v)
	placeholders := []string{
		"your-",
		"sk-your-",
		"sk-ant-your-",
		"pk-lf-your-",
		"sk-lf-your-",
		"gsk-your-",
		"csk-your-",
		"https://your-project.supabase.co",
		"https://xyz.supabase.co",
		"changeme",
		"replace-me",
		"xxx",
	}
	for _, p := range placeholders {
		if lower == p || strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// CleanEnv returns the trimmed env var value, or "" if it is unset or a template placeholder.
func CleanEnv(key string) string {
	if key == "" {
		return ""
	}
	val := strings.TrimSpace(os.Getenv(key))
	if IsPlaceholderSecret(val) {
		return ""
	}
	return val
}

// ResolveConfigDir locates the directory containing providers.yaml regardless of working directory.
func ResolveConfigDir() string {
	if dir := os.Getenv("OMNIROUTE_CONFIG_DIR"); dir != "" {
		return dir
	}
	candidates := []string{
		"config",
		filepath.Join("gateway", "config"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(c, "providers.yaml")); err == nil {
			return c
		}
	}
	return "config"
}

// Load reads .env and parses providers, routing, pricing, and optional cache YAML files.
func Load(providersPath, routingPath, pricingPath string) (*Config, error) {
	_ = godotenv.Load(".env")
	_ = godotenv.Load(filepath.Join("..", ".env"))

	data, err := os.ReadFile(providersPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read providers config %s: %w", providersPath, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse providers yaml: %w", err)
	}
	cfg.SkippedProviders = make(map[string]string)

	routingData, err := os.ReadFile(routingPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read routing config %s: %w", routingPath, err)
	}
	if err := yaml.Unmarshal(routingData, &cfg.Routing); err != nil {
		return nil, fmt.Errorf("failed to parse routing yaml: %w", err)
	}
	if cfg.Routing.Strategy == "" {
		cfg.Routing.Strategy = "priority"
	}

	if pricingData, err := os.ReadFile(pricingPath); err == nil {
		if err := yaml.Unmarshal(pricingData, &cfg.Pricing); err != nil {
			return nil, fmt.Errorf("failed to parse pricing yaml: %w", err)
		}
	}

	// Load cache.yaml from sibling path if present
	cfg.Cache = DefaultCacheConfig()
	cachePath := filepath.Join(filepath.Dir(providersPath), "cache.yaml")
	if cacheData, err := os.ReadFile(cachePath); err == nil {
		var wrapper struct {
			Cache CacheConfig `yaml:"cache"`
		}
		wrapper.Cache = cfg.Cache
		if err := yaml.Unmarshal(cacheData, &wrapper); err != nil {
			return nil, fmt.Errorf("failed to parse cache yaml: %w", err)
		}
		cfg.Cache = wrapper.Cache
	}
	applyCacheEnvOverrides(&cfg.Cache)

	cfg.Port = strings.TrimSpace(os.Getenv("GATEWAY_PORT"))
	if cfg.Port == "" {
		cfg.Port = strings.TrimSpace(os.Getenv("PORT"))
	}
	if cfg.Port == "" {
		cfg.Port = "8787"
	}
	cfg.GatewayAPIKey = CleanEnv("GATEWAY_API_KEY")
	cfg.UIEnabled = strings.ToLower(strings.TrimSpace(os.Getenv("UI_ENABLED"))) != "false"
	demoRaw := strings.TrimSpace(os.Getenv("DEMO_MODE"))
	cfg.DemoMode = strings.EqualFold(demoRaw, "true") || demoRaw == "1"

	// Gracefully activate providers that either require no key or have a valid key configured.
	active := make(map[string]*ProviderConfig)
	for name, p := range cfg.Providers {
		if p == nil || !p.IsEnabled() {
			cfg.SkippedProviders[name] = "disabled in config"
			continue
		}
		if !p.RequiresAuth() {
			p.APIKey = CleanEnv(p.APIKeyEnv)
			active[name] = p
			continue
		}

		key := CleanEnv(p.APIKeyEnv)
		if key == "" && p.AltAPIKeyEnv != "" {
			key = CleanEnv(p.AltAPIKeyEnv)
		}
		if key == "" {
			reason := fmt.Sprintf("missing %s", p.APIKeyEnv)
			cfg.SkippedProviders[name] = reason
			slog.Info("Provider skipped (API key not configured)", "provider", name, "env", p.APIKeyEnv)
			continue
		}
		p.APIKey = key
		active[name] = p
	}

	if len(active) == 0 {
		return nil, fmt.Errorf("no active providers available: configure at least one API key in .env or enable a zero-login/demo provider in %s", providersPath)
	}
	cfg.Providers = active

	// Ensure all active providers are reachable in priorities even if omitted from routing.yaml
	seen := make(map[string]bool, len(cfg.Routing.Priorities))
	filteredPriorities := make([]string, 0, len(cfg.Providers))
	for _, name := range cfg.Routing.Priorities {
		if _, ok := cfg.Providers[name]; ok && !seen[name] {
			filteredPriorities = append(filteredPriorities, name)
			seen[name] = true
		}
	}
	for name := range cfg.Providers {
		if !seen[name] {
			filteredPriorities = append(filteredPriorities, name)
		}
	}
	cfg.Routing.Priorities = filteredPriorities

	return &cfg, nil
}

func applyCacheEnvOverrides(c *CacheConfig) {
	if v := strings.TrimSpace(os.Getenv("CACHE_ENABLED")); v != "" {
		c.Enabled = strings.ToLower(v) != "false" && v != "0"
	}
	if v := strings.TrimSpace(os.Getenv("CACHE_BACKEND")); v != "" {
		c.Backend = strings.ToLower(v)
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_ADDR")); v != "" {
		c.Redis.Addr = v
	}
	if v := strings.TrimSpace(os.Getenv("REDIS_PASSWORD")); v != "" {
		c.Redis.Password = v
	}
	if v := strings.TrimSpace(os.Getenv("CACHE_SIMILARITY_THRESHOLD")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 && f <= 1.0 {
			c.SimilarityThreshold = f
		}
	}
	if v := strings.TrimSpace(os.Getenv("CACHE_EMBEDDING_PROVIDER")); v != "" {
		c.Embedding.Provider = strings.ToLower(v)
	}
}
