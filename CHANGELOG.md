# Changelog

All notable changes to OmniRoute are documented in this file.

## [1.0.0] - 2026-12-11

### Added
- **Two-Tier Semantic Cache (`gateway/cache/`)**:
  - **L1 Exact Cache:** Sub-millisecond SHA-256 lookup over partitioned `(tenant, model_scope, system_prompt_hash, canonical_messages)`.
  - **L2 Semantic Vector Cache:** Cosine similarity lookup over L2-normalized `float32` vectors with instant `chat.completion.chunk` SSE replay on streaming cache hits.
  - **Pluggable Embedders & Stores:** Built-in zero-key 384-dim `LocalSemanticEmbedder`, auto-upgrading `OpenAIEmbedder` and `GeminiEmbedder`, pure-Go `MemoryStore` (LRU + TTL), and zero-dependency RESP2 `RedisStore`.
- **OpenAI SDK Compatibility**:
  - `POST /v1/chat/completions` accepts standard OpenAI `messages[]` (including multimodal text arrays, system prompts, `temperature`, `max_tokens`, `stop`) alongside legacy `{"prompt": "..."}` payloads.
  - Added `GET /v1/models` (`auto`, `fastest`, `cheapest` + active providers), `POST /v1/embeddings`, `GET /readyz`, `GET /v1/status`, `GET|DELETE /v1/cache`, `DELETE /v1/cache`, and `POST /v1/admin/circuit`.
  - Emits `X-OmniRoute-*` headers (`Provider`, `Model`, `Cache`, `Cache-Similarity`, `Cost-USD`, `Cost-Saved-USD`, `Failover-Count`, `Latency-Ms`).
- **Embedded Switchboard Web UI (`gateway/ui/`)**:
  - Embedded via `//go:embed` at `/` and `/ui` with live circuit-breaker telemetry, one-click circuit trip/reset testing, semantic cache pipeline & cosine projection views, concurrent `/v1/compare` latency racing, pre-filled SDK snippets, Obsidian/Daylight theming, and responsive mobile layouts with LAN non-HTTPS clipboard support and `no-store` reload headers.
- **Keyless Demo & Cloud Free-Tier Config**:
  - Pre-wired keyless endpoint (`pollinations_live`) and benchmark twins in `gateway/config/providers.yaml`, plus automatic activation for Gemini, Groq, Cerebras, OpenRouter (`:free`), OpenAI, Claude, DeepSeek, and Ollama when configured.
- **Operational CLI & Deployment**:
  - Added `--doctor` config readiness check, `SIGHUP` hot-reload for routing & pricing YAML, PaaS `PORT` fallback, Docker Compose profiles (`observability`, `cache`, `full`), `render.yaml` (`plan: free`), `fly.toml`, `railway.json`, and `docs/DEPLOYMENT.md`.

### Fixed
- **Automatic In-Request Failover:** Router now loops across healthy candidates on retryable upstream failures (`429`, `402`, `5xx`, timeouts) before returning an error, including pre-first-chunk failover on SSE streams with channel ownership in `Router.ExecuteStream`.
- **Half-Open Probe Lockout:** Added read-only `CanAttempt()` before cost/rate filtering and `ReleaseProbe()` on skipped probes so `HALF_OPEN` slots cannot leak.
- **Claude & Gemini Streaming:** Added native SSE adapters for Anthropic Messages and Google Gemini (`:streamGenerateContent?alt=sse`) and moved Gemini auth to the `x-goog-api-key` header.
- **Token Buckets & Middleware:** Wired per-client (`X-RateLimit-*` + HTTP `429`) and per-provider token buckets, constant-time Bearer auth, pooled HTTP client timeouts, `.env` placeholder secret skipping, and `eval/evaluate_models.py` semantic recall evaluation.

## [0.1.0] - 2026-11-03

- Initial gateway release: YAML + `.env` loader, OpenAI/Claude/Gemini/DeepSeek adapters, sliding-window circuit breakers, token buckets, `/v1/compare` goroutine fan-out, Prometheus/Grafana metrics, and async Supabase + LangFuse logging.
