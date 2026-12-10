# Changelog

All notable changes to OmniRoute are documented in this file.

## [1.0.0] - 2026-12-10
### Added
- **Two-Tier Semantic Caching Engine (`gateway/cache/`)**:
  - **L1 Exact Cache**: Sub-millisecond SHA-256 lookup over canonicalized messages and partition metadata at $0 embedding cost.
  - **L2 Semantic Vector Cache**: Partition-isolated (`tenant_id` + `model_scope` + `system_prompt_hash`) cosine similarity search over L2-normalized `[]float32` vectors, with instant SSE chunk replay on streaming cache hits.
  - **Zero-Key + Cloud Embedders**: Built-in pure-Go `LocalSemanticEmbedder` (384-dim stemmed/concept/co-occurrence/n-gram feature hashing, `<0.3ms`, $0) plus auto-upgrading `OpenAIEmbedder` (OpenAI / Ollama `/v1/embeddings`) and `GeminiEmbedder` (`text-embedding-004`).
  - **Pluggable Cache Stores**: Default zero-container Go LRU+TTL `MemoryStore` and zero-dependency RESP2 `RedisStore` for multi-replica clusters.
- **100% OpenAI SDK Drop-In Protocol**:
  - Upgraded `POST /v1/chat/completions` to accept standard OpenAI `messages[]` (including multimodal text content arrays, system prompts, temperature, max_tokens, stop) alongside legacy `{"prompt": "..."}` payloads.
  - Emits standard OpenAI `chat.completion` JSON and `chat.completion.chunk` SSE frames, plus `X-OmniRoute-*` telemetry headers (`Provider`, `Model`, `Cache`, `Cache-Similarity`, `Cost-USD`, `Cost-Saved-USD`, `Failover-Count`, `Latency-Ms`).
  - Added `GET /v1/models` (including virtual aliases `auto`, `fastest`, `cheapest`), `POST /v1/embeddings`, `GET /readyz`, `GET /v1/status`, `GET|DELETE /v1/cache`, and `POST /v1/admin/circuit`.
- **Embedded Switchboard Web UI (`gateway/ui/`)**:
  - Zero-container, zero-Node static control plane embedded via `//go:embed` at `/` and `/ui` featuring live circuit-breaker telemetry, one-click chaos circuit tripping, semantic cache paraphrase experiments, concurrent `/v1/compare` latency race visualization, and pre-filled SDK snippets.
- **Zero-Login Online & Free-Tier Model Catalog**:
  - Out-of-the-box zero-key startup via live `pollinations_live` OpenAI-compatible inference + three distinct benchmark twin engines (`velocity_wafer_8b`, `flash_lite_v2`, `frontier_reasoner`), with automatic activation of Gemini, Groq, Cerebras, OpenRouter `:free`, Claude, OpenAI, DeepSeek, and Ollama as soon as keys are set.
- **CLI Doctor & Turnkey Cloud Deployments**:
  - Added `./omni-router --doctor` readiness verifier, `SIGHUP` zero-downtime routing/pricing reload, modular Docker Compose profiles (`observability`, `cache`, `full`), and turnkey `fly.toml`, `render.yaml`, `railway.json`, and `docs/DEPLOYMENT.md`.

### Fixed
- **Real In-Request Automatic Failover**: Router now loops across healthy candidate providers on retryable upstream failures (`429`, `402`, `5xx`, timeouts) instead of returning HTTP 500 on the first provider error, including pre-first-chunk failover for SSE streams.
- **Half-Open Circuit Breaker Leak**: Added read-only `CanAttempt()` check before cost/rate filtering and `ReleaseProbe()` on aborted requests so skipped providers never deadlock in `HALF_OPEN`.
- **Claude & Gemini Native SSE Streaming**: Implemented native streaming for Anthropic Messages SSE and Gemini `:streamGenerateContent?alt=sse`, moved channel close ownership to `Router.ExecuteStream`, and switched Gemini auth from URL query `?key=` to `x-goog-api-key` header.
- **Wired Token Bucket Rate Limiters**: Connected per-client (`X-RateLimit-*` + `429`) and per-provider (automatic failover on bucket exhaustion) token buckets.
- **Docker, CI & Config Hardening**: Added `ca-certificates` and non-root user to `Dockerfile`, synced GitHub Actions Go version with `go.mod` + `-race` tests, added `.env` placeholder secret detection, constant-time Bearer auth, pooled HTTP timeouts, and upgraded `eval/evaluate_models.py` with semantic cache recall benchmarking.

## [0.1.0] - 2026-11-03
- Initial Phase 0–10 gateway foundation: YAML + `.env` config loader, OpenAI/Claude/Gemini/DeepSeek adapters, hand-rolled sliding-window circuit breaker and token bucket primitives, `/v1/compare` goroutine fan-out, Prometheus/Grafana metrics, and async Supabase + LangFuse observability.
