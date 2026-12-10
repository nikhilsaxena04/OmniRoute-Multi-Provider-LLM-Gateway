package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	RequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_requests_total",
			Help: "Total number of HTTP requests processed, partitioned by endpoint, provider and status.",
		},
		[]string{"endpoint", "provider", "status"},
	)

	LatencyHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_request_duration_seconds",
			Help:    "Histogram of request latencies.",
			Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20},
		},
		[]string{"endpoint", "provider"},
	)

	CircuitState = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "gateway_circuit_state",
			Help: "Current state of the circuit breaker (0=Closed, 1=Open, 2=HalfOpen).",
		},
		[]string{"provider"},
	)

	FailoversTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_failovers_total",
			Help: "Total number of automatic failovers from one provider to another.",
		},
		[]string{"from_provider", "reason"},
	)

	RateLimitRejectionsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_ratelimit_rejections_total",
			Help: "Total requests throttled by token bucket rate limiters.",
		},
		[]string{"scope"},
	)

	TokensTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_tokens_total",
			Help: "Total LLM tokens processed by provider and direction (input/output).",
		},
		[]string{"provider", "direction"},
	)

	CostUSDTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_cost_usd_total",
			Help: "Cumulative estimated LLM API spend in USD by provider.",
		},
		[]string{"provider"},
	)

	CacheRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_cache_requests_total",
			Help: "Total cache lookups partitioned by tier (exact|semantic) and result (hit|miss|bypass|error).",
		},
		[]string{"tier", "result"},
	)

	CacheSimilarityHistogram = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gateway_cache_similarity_score",
			Help:    "Distribution of top-1 semantic cache cosine similarity scores.",
			Buckets: []float64{0.5, 0.65, 0.75, 0.80, 0.85, 0.88, 0.90, 0.92, 0.95, 0.98, 1.0},
		},
	)

	CacheLookupDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gateway_cache_lookup_duration_seconds",
			Help:    "Latency of cache lookups by tier.",
			Buckets: []float64{0.0002, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25},
		},
		[]string{"tier"},
	)

	CostSavedUSDTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gateway_cost_saved_usd_total",
			Help: "Cumulative estimated USD saved via exact and semantic cache hits.",
		},
		[]string{"tier"},
	)

	CacheEntriesGauge = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "gateway_cache_entries",
			Help: "Current number of active entries in the response cache.",
		},
	)
)
