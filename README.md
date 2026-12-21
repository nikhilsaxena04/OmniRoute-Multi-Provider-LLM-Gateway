<div align="center">

# OmniRoute

**Single-binary LLM gateway in Go, OpenAI-compatible API, automatic failover, and a two-tier semantic cache.**

Point any OpenAI SDK at OmniRoute to route across providers, fail over mid-request, and serve repeated or paraphrased prompts from cache at $0. Runs out of the box with no API keys.

![Go](https://img.shields.io/badge/Go_1.25+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-2496ED?style=flat-square&logo=docker&logoColor=white)
![Prometheus](https://img.shields.io/badge/Prometheus-E6522C?style=flat-square&logo=prometheus&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-optional-DC382D?style=flat-square&logo=redis&logoColor=white)

[**Live Demo**](https://omniroute.cohire.works) · [**Product Guide (PDF)**](https://omniroute.cohire.works/product-guide) · [Quick Start](#quick-start) · [SDK Usage](#drop-in-sdk-usage) · [Semantic Cache](#two-tier-semantic-cache) · [API](#api-reference) · [Deploy](docs/DEPLOYMENT.md)

</div>

<p align="center">
  <img src="docs/shots/hero-dark.png" alt="OmniRoute Hero — Built to route past outages" width="100%" />
</p>

| Playground &amp; Route Graph | Concurrent Compare | Semantic Cache (Cosine Angle) |
|---|---|---|
| <img src="docs/shots/playground-dark.png" alt="OmniRoute Playground" /> | <img src="docs/shots/compare-dark.png" alt="OmniRoute Compare" /> | <img src="docs/shots/cache-dark.png" alt="OmniRoute Semantic Cache" /> |

> **60-second walkthrough:** Read the [**Product Guide &amp; UI/UX Design Engineering Deck (PDF)**](https://omniroute.cohire.works/product-guide) ([repo copy](docs/omniroute-case-study.pdf)) covering the v1 redesign, the Obsidian and Daylight UI kit, and how routing and session isolation shape the interface.

---

## Why This Exists

When you depend on one LLM vendor, their rate limits, regional outages, and token bill become your incidents. OmniRoute sits between your app and every provider:

- **Drop-in OpenAI compatibility.** Change `base_url`, keep your SDK. Works with the OpenAI Python/Node SDKs, LangChain, Vercel AI SDK, Cursor, Cline, and Open WebUI; translates natively to OpenAI, Anthropic, Gemini, OpenRouter, Groq, Cerebras, DeepSeek, and Ollama.
- **In-request failover.** Sliding-window circuit breakers catch `429`, `5xx`, and timeouts, rerouting to the next healthy provider before your caller sees an error—including SSE streams that fail before the first chunk.
- **Two-tier semantic cache.** Combines exact-match and cosine-similarity lookups to intercept repeats and paraphrases locally before calling upstream (see [breakdown below](#two-tier-semantic-cache)).
- **Zero-key sandbox.** Ships with keyless online providers, so `make demo` gives you a working gateway and UI immediately.
- **Zero external runtime dependencies.** Circuit breakers, token buckets, the vector cache, a RESP2 Redis client, and the embedded web UI compile into one Go binary.

---

## Architecture

```mermaid
flowchart LR
    Client["OpenAI SDK / LangChain / Cursor / Web UI"] -->|HTTP / SSE| Auth

    subgraph GW["OmniRoute (:8787)"]
        Auth["Auth + rate limit"] --> Cache{"L1 exact / L2 semantic"}
        Cache -->|hit| Replay["JSON / SSE replay ($0)"]
        Cache -->|miss| Router["Router: auto / fastest / cheapest"]
        Router --> CB["Circuit breakers + failover loop"]
    end

    CB --> P1("Keyless online providers")
    CB --> P2("Free tiers: Gemini, Groq, Cerebras, OpenRouter")
    CB --> P3("OpenAI, Claude, DeepSeek, Ollama")
```

---

## Quick Start

```bash
git clone https://github.com/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway.git
cd OmniRoute-Multi-Provider-LLM-Gateway
make demo   # or `make run` for non-sandboxed local mode
```

Open `http://localhost:8787/` and choose **Try live models**. This sends a fresh prompt to anonymous live providers in order: Kilo Gateway, AI Horde, and Pollinations Classic. Queue time and availability vary. If all fail, Playground displays the upstream errors. **Simulated walkthrough** demonstrates the gateway with scripted answers. Costs are estimates. [Branch walkthrough](docs/implementation/live-demo.md)

1. **Refresh** skips the cache read and saves the simulated answer before the walkthrough moves to the paraphrase.
2. **Paraphrase** shows whether the new wording matched. With the local embedder the example scores 0.908, enough for a hit at 0.78 after the write finishes. Raise the slider to 0.98 to see a miss in a new session.
3. **Circuit test** trips the first provider for your demo session, bypasses the cache and reports whether failover occurred. The demo then resets the circuit.
4. **Compare** calls the selected providers concurrently and identifies the fastest successful response.

### Add providers (optional)

```bash
cp .env.example .env   # add whichever keys you have
make doctor            # validates active providers, routing, and cache status
```

Providers without a key are skipped at startup instead of failing the boot.

| Type | Environment variables |
|---|---|
| Free tiers (no card) | `GEMINI_API_KEY`, `GROQ_API_KEY`, `CEREBRAS_API_KEY`, `OPENROUTER_API_KEY` |
| Paid cloud | `OPENAI_API_KEY`, `CLAUDE_API_KEY`, `DEEPSEEK_API_KEY` |
| Local | Set `ollama_local.enabled: true` in [`providers.yaml`](gateway/config/providers.yaml) |

---

## Drop-In SDK Usage

Only `base_url` and `model` change:

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8787/v1",
    api_key="omniroute-local",  # or your GATEWAY_API_KEY
)

raw = client.chat.completions.with_raw_response.create(
    model="auto",  # "auto", "fastest", "cheapest", or a provider ID
    messages=[{"role": "user", "content": "What HTTP status code means Too Many Requests?"}],
    extra_headers={"X-OmniRoute-Tenant": "acme-prod"},
)

resp = raw.parse()
print(resp.choices[0].message.content)
print("Provider:", raw.headers.get("X-OmniRoute-Provider"))
print("Cache:", raw.headers.get("X-OmniRoute-Cache"))
```

Response headers (`X-OmniRoute-Provider`, `X-OmniRoute-Model`, `X-OmniRoute-Cache`, `X-OmniRoute-Latency-Ms`, `X-OmniRoute-Cost-USD`) and the JSON `omniroute` field expose routing and cache telemetry on every request.

| Model alias | Behavior |
|---|---|
| `auto` | Priority order from `routing.yaml`, with failover |
| `fastest` | Lowest live EWMA latency |
| `cheapest` | Lowest cost per token |

---

## Two-Tier Semantic Cache

Configured in [`cache.yaml`](gateway/config/cache.yaml). See the [cache walkthrough](scripts/cache_walkthrough.go) for a reproducible example.

| Tier | How it matches | Typical latency |
|---|---|---|
| **L1 exact** | SHA-256 of a versioned request scope and the ordered messages | < 1 ms |
| **L2 semantic** | Safety policy (question class, units/aspects, embedder) + cosine similarity ≥ threshold | ~1 to 3 ms (in memory) |

- **Embedders:** built-in local 384-dim embedder (no cost, no key), or OpenAI, Gemini, or Ollama embeddings.
- **Storage.** Memory is the default. Optional shared Redis requires Lua `EVAL` for writes and scoped clears. Use a standalone Redis instance with a dedicated key prefix. [Redis verification and limits](docs/implementation/runtime.md#r1).
- **Cache scope.** Entries are scoped by tenant, browser session when applicable, requested model alias, system/developer instructions, routing override and generation settings. Exact lookup preserves message case and whitespace. Tenant labels group cache entries and should be backed by authenticated identities when serving independent accounts.
- **Semantic reuse.** Single-turn informational user messages pass through [semantic policy checks](gateway/cache/semantic_policy.go) (question structure, units/aspects, and exclusions for negation, conversions, numbers, code, and contextual pronouns) before cosine ranking. System instructions, multi-turn history, and excluded prompts use L1 exact lookup only.
- **Lookup errors.** A cache read error sends the request upstream. The lookup has a time budget and a separate breaker for embedding failures.
- **Streaming.** Cached answers replay as `chat.completion.chunk` SSE events. Retryable failures can switch providers until the first text arrives. Interrupted or explicitly truncated answers are excluded from replay.

**Per-request headers**

| Header | Purpose |
|---|---|
| `X-OmniRoute-Tenant: <id>` | Cache partition and rate-limit key |
| `X-OmniRoute-Cache: bypass \| refresh` | Skip the cache, or force a fresh answer and overwrite it |
| `X-OmniRoute-Cache-Threshold: 0.90` | Override the similarity threshold |
| `X-OmniRoute-Strategy: fastest` | Override the routing strategy |

---

## API Reference

| Endpoint | Description |
|---|---|
| `POST /v1/chat/completions` | OpenAI-compatible chat, JSON or SSE streaming |
| `POST /v1/compare` | Run one prompt on all active providers concurrently (latency, tok/s, cost) |
| `GET /v1/models` | Model catalog: aliases plus active providers |
| `POST /v1/embeddings` | OpenAI-compatible embeddings from the active embedder |
| `GET /v1/status` | Circuit states, EWMA latency, pricing, cache stats |
| `GET /v1/cache/stats` | Hit ratio, entry count, USD saved |
| `DELETE /v1/cache` | Purge the cache (optionally `?partition=<id>`) |
| `POST /v1/admin/circuit` | Trip or reset a circuit: `{"provider": "...", "action": "trip" \| "reset"}` |
| `GET /healthz`, `GET /readyz` | Liveness, and readiness (at least one healthy circuit) |
| `GET /metrics` | Prometheus metrics |
| `GET /ui` | Embedded web UI |
| `GET /product-guide` | Branded viewer page with favicon embedding `/product-guide.pdf` (legacy `/case-study` redirects here) |
| `GET /product-guide.pdf` | Inline product guide PDF (legacy `/case-study.pdf` redirects here) |

---

## Deploy

```bash
make docker-up     # gateway + UI + in-memory cache
make docker-obs    # + Prometheus (:9090) and Grafana (:3000)
make docker-full   # + Redis (:6379)
make docker-down
```

Ready-made configs are included for [Fly.io](fly.toml), [Render](render.yaml), and [Railway](railway.json). See the [deployment guide](docs/DEPLOYMENT.md) for those and for a VPS with Caddy.

> [!IMPORTANT]
> Set `GATEWAY_API_KEY` before exposing OmniRoute publicly. Without it the gateway runs in open demo mode.

---

## Development

```bash
make doctor   # validate configs, keys, and the routing chain
make test     # go test -race ./...
make eval     # quality, cost, and p95 benchmark + semantic-cache recall test
make shots    # regenerate 2x framed screenshots into docs/shots/
make deck     # regenerate 9-slide product guide PDF into docs/omniroute-case-study.pdf
```

```
gateway/
├── main.go        # wiring, health probes, SIGHUP hot reload
├── config/        # providers.yaml, routing.yaml, pricing.yaml, cache.yaml
├── router/        # strategies, failover, EWMA latency
├── resilience/    # circuit breaker, token bucket
├── cache/         # L1/L2 engine, memory + Redis stores, embedders
├── provider/      # OpenAI, Claude, Gemini, DeepSeek, keyless adapters
├── handlers/      # HTTP endpoints
├── middleware/    # auth, rate limit, CORS, logging, tracing
├── metrics/       # Prometheus collectors
└── ui/            # embedded web UI
```

---

<div align="center">

Built by [Nikhil Saxena](https://www.linkedin.com/in/nikhil-saxena-codes/) · [Live Demo](https://omniroute.cohire.works) · [Product Guide (PDF)](https://omniroute.cohire.works/product-guide) · [Changelog](CHANGELOG.md) · [Deployment Guide](docs/DEPLOYMENT.md)

</div>
