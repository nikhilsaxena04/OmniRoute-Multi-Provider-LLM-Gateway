<div align="center">

# OmniRoute

**A single-binary LLM gateway in Go: OpenAI-compatible API, automatic failover, and a two-tier semantic cache.**

Point any OpenAI SDK at OmniRoute and it routes to any provider, reroutes around outages mid-request, and serves repeated or paraphrased prompts from cache at $0. It runs out of the box with no API keys.

![Go](https://img.shields.io/badge/Go_1.25+-00ADD8?style=flat-square&logo=go&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-2496ED?style=flat-square&logo=docker&logoColor=white)
![Prometheus](https://img.shields.io/badge/Prometheus-E6522C?style=flat-square&logo=prometheus&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-optional-DC382D?style=flat-square&logo=redis&logoColor=white)

[Quick Start](#quick-start) · [Live Demo](https://omniroute.cohire.works) · [SDK Usage](#drop-in-sdk-usage) · [Semantic Cache](#two-tier-semantic-cache) · [API](#api-reference) · [Deploy](docs/DEPLOYMENT.md) · [Case Study (PDF)](docs/omniroute-case-study.pdf)

</div>

<p align="center">
  <img src="docs/shots/hero-dark.png" alt="OmniRoute Hero — Built to route past outages" width="100%" />
</p>

| Playground &amp; Route Graph | Concurrent Compare | Semantic Cache (Cosine Angle) |
|---|---|---|
| <img src="docs/shots/playground-dark.png" alt="OmniRoute Playground" /> | <img src="docs/shots/compare-dark.png" alt="OmniRoute Compare" /> | <img src="docs/shots/cache-dark.png" alt="OmniRoute Semantic Cache" /> |

---

## Architecture & UI Case Study

Want the 60-second engineering walkthrough behind the routing, truth-first telemetry rules, 384-dim cosine cache visualization, and cookie-isolated demo sandbox?

> [**Open Case Study PDF in Browser**](https://omniroute.cohire.works/case-study.pdf) · [**Read / Download (`docs/omniroute-case-study.pdf`)**](docs/omniroute-case-study.pdf) · [**Try Live Demo**](https://omniroute.cohire.works)

<p align="center">
  <a href="docs/omniroute-case-study.pdf">
    <img src="docs/slides/og.png" alt="OmniRoute 8-Slide Design & Engineering Case Study — Click to open PDF" width="100%" />
  </a>
</p>

---

## Why This Exists

When you depend on one LLM vendor, their rate limits, regional outages, and token bill become your incidents. OmniRoute sits between your app and every provider:

- **OpenAI-compatible.** Change `base_url`, keep your SDK. Works with the OpenAI Python/Node SDKs, LangChain, Vercel AI SDK, Cursor, Cline, and Open WebUI. Translates natively to OpenAI, Anthropic, Gemini, OpenRouter, Groq, Cerebras, DeepSeek, and Ollama.
- **In-request failover.** Sliding-window circuit breakers catch `429`, `5xx`, and timeouts, then reroute to the next healthy provider before your caller sees an error. This includes SSE streams that fail before the first chunk.
- **Two-tier semantic cache.** L1 exact-match and L2 cosine-similarity lookups serve repeats in under 1 ms and paraphrases in about 1 to 3 ms, partitioned by tenant, model, and system prompt.
- **Zero-key demo.** Ships with keyless online providers, so `make run` gives you a working gateway and UI right away.
- **One small binary.** Circuit breakers, token buckets, the vector cache, a RESP2 Redis client, and the embedded web UI are all built in. No resilience or cache client dependencies.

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

**[Run the live demo](http://localhost:8787/#console)** — open the local gateway UI and click **Run demo** to watch 4 real requests run automatically:

1. **Upstream miss** — sends a question and records real latency and token cost.
2. **L2 semantic hit** — sends a paraphrase and intercepts via cosine similarity for \$0.
3. **Failover relay** — trips the primary provider inside your session and reroutes cleanly.
4. **Concurrent compare** — races all active providers via `/v1/compare` sorted fastest first.

### Add more providers (optional)

```bash
cp .env.example .env   # add whichever keys you have
make doctor            # shows active providers, routing, and cache status
```

Providers without a key are skipped at startup instead of crashing it.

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

Configured in [`cache.yaml`](gateway/config/cache.yaml).

| Tier | How it matches | Typical latency |
|---|---|---|
| **L1 exact** | SHA-256 of partition + canonical messages | < 1 ms |
| **L2 semantic** | Cosine similarity of L2-normalized embeddings ≥ threshold | ~1 to 3 ms (in memory) |

- **Embedders:** a built-in local 384-dim embedder (no cost, no key), or OpenAI, Gemini, or Ollama embeddings.
- **Storage:** in-memory by default, Redis for shared or persistent caching.
- **Isolation:** entries are partitioned by `sha256(tenant | model | system prompt)`, so tenants and prompts never leak into each other.
- **Fail-open:** cache lookups run under a short timeout and their own circuit breaker. If Redis or a remote embedder misbehaves, requests go straight to the LLM.
- **Streaming:** cached answers replay as standard `chat.completion.chunk` SSE events.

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
| `GET /case-study.pdf` | Inline architecture and UI case study PDF |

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
make deck     # regenerate 8-slide PDF deck into docs/omniroute-case-study.pdf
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

Built by [Nikhil Saxena](https://www.linkedin.com/in/nikhil-saxena-codes/) · [Live Demo](https://omniroute.cohire.works) · [Case Study (PDF)](docs/omniroute-case-study.pdf) · [Changelog](CHANGELOG.md) · [Deployment guide](docs/DEPLOYMENT.md)

</div>
