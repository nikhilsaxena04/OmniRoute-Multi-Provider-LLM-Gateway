# OmniRoute — Architecture & Build Notes

How OmniRoute evolved from its minimal v0.1 foundation into an OpenAI-compatible gateway with two-tier semantic caching and an embedded Switchboard UI.

---

## Core Design Principles

1. **Zero bloated infrastructure dependencies:** Hand-rolled sliding-window circuit breakers, token buckets, L2-normalized semantic vector index, and pure-Go RESP2 Redis client (`gateway/resilience/`, `gateway/cache/`).
2. **Fail-open resilience:** Neither telemetry (`Supabase`, `LangFuse`, `Prometheus`) nor the semantic cache (`300ms` lookup budget + internal circuit breaker) can block or crash live LLM traffic.
3. **One binary, zero setup friction:** Embedded Web UI (`//go:embed`), built-in keyless models + local 384-dim embedder, and graceful skipping of unconfigured API keys mean `make run` boots cleanly on day one.

---

## Architecture Overview

```
               OpenAI SDK / LangChain / Switchboard UI
                                 │
                                 ▼
              ┌─────────────────────────────────────┐
              │       OmniRoute Go Gateway          │
              │                                     │
              │  Auth & Client Token Bucket         │
              │       │                             │
              │       ▼                             │
              │  L1 SHA-256 + L2 Cosine Vector Cache│
              │       │ (miss)                      │
              │       ▼                             │
              │  Router (auto / fastest / cheapest) │
              │       │                             │
              │       ▼                             │
              │  Circuit Breakers + Failover Loop   │
              └──────────┬──────────────────────────┘
                         │
        ┌────────────────┼────────────────┬────────────────┐
        ▼                ▼                ▼                ▼
    OpenAI            Claude           Gemini          Keyless /
  (+ Groq/DeepSeek)                                    OpenRouter
```

---

## Package Layout

```
gateway/
├── main.go        # HTTP mux, /healthz, /readyz, SIGHUP hot-reload, graceful shutdown
├── config/        # YAML + .env loaders (providers, routing, pricing, cache)
├── provider/      # Unified Provider interface + native JSON/SSE adapters
├── resilience/    # Hand-rolled sliding-window CircuitBreaker & TokenBucket
├── cache/         # L1/L2 cache engine, local/cloud embedders, Memory & RESP2 Redis stores
├── router/        # Priority, EWMA latency (fastest), & cost (cheapest) failover router
├── handlers/      # OpenAI-compatible chat, embeddings, models, compare, and admin APIs
├── middleware/    # Constant-time Bearer auth, rate limiter, CORS, async logger & tracer
├── metrics/       # Prometheus counters, gauges, and latency histograms
└── ui/            # Embedded static Switchboard Web UI & GLSL hero canvas
```

---

## Evaluation Methodology (`eval/evaluate_models.py`)

The offline benchmark script evaluates three things against the live gateway:
1. **Provider quality/latency/cost:** Sends factual prompts through `/v1/compare` and scores keyword accuracy, average/p95 latency, and USD spend per provider.
2. **Live circuit failover:** Trips a primary circuit via `/v1/admin/circuit`, dispatches traffic, verifies automatic rerouting, and restores state.
3. **Semantic cache paraphrase recall:** Seeds base questions, replays paraphrased equivalents, and verifies L2 cache interception latency and `$0` upstream spend.
