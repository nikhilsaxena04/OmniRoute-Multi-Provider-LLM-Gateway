# Deploying OmniRoute

OmniRoute compiles into **one static ~15 MB Go binary** containing the OpenAI-compatible router, circuit breakers, token buckets, L1+L2 semantic vector cache, and the embedded Switchboard Web UI. It requires **~25 MB of RAM** at idle and zero mandatory external databases.

---

## Option 1: Fly.io (Fastest Public HTTPS URL — Recommended for Demos & Indie SaaS)

This repository includes a pre-tuned [`fly.toml`](../fly.toml) configured for a `256mb` VM with automatic TLS and `/healthz` checks.

```bash
# 1. Install Fly CLI & sign in
fly auth login

# 2. Create the app from the included fly.toml
fly launch --copy-config --no-deploy

# 3. Set a strong Gateway API Key + any optional provider keys
#    (Even with 0 provider keys, OmniRoute boots live with zero-login models!)
fly secrets set GATEWAY_API_KEY="$(openssl rand -hex 24)"
# Optional free/paid provider keys:
# fly secrets set GEMINI_API_KEY="..." GROQ_API_KEY="..." OPENROUTER_API_KEY="..."

# 4. Deploy!
fly deploy
```

Once deployed:
- **Live Switchboard UI:** `https://<your-app>.fly.dev/ui`
- **Drop-In OpenAI Base URL:** `https://<your-app>.fly.dev/v1`

---

## Option 2: Render or Railway (1-Click GitHub Connect)

Both [`render.yaml`](../render.yaml) and [`railway.json`](../railway.json) are checked into the root of the repository:

1. **Render:** Dashboard → **New +** → **Blueprint** → select your GitHub repo. Render automatically builds [`Dockerfile`](../Dockerfile), generates a secure `GATEWAY_API_KEY`, monitors `/healthz`, and exposes HTTPS.
2. **Railway:** Dashboard → **New Project** → **Deploy from GitHub repo**. Railway detects `railway.json` + `Dockerfile`. Add `PORT=8787` / `GATEWAY_PORT=8787` and `GATEWAY_API_KEY` in the Variables tab.

---

## Option 3: Cheap VPS ($4/mo Hetzner / DigitalOcean / EC2) + Caddy Auto-HTTPS

Best for sustained production throughput with zero serverless cold starts.

```bash
# 1. Build static Linux binary locally or on the server
cd gateway && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o omni-router main.go

# 2. Or run via Docker Compose profiles:
# Minimal single container (~25 MB RAM):
docker compose up -d --build

# Full stack (Gateway + Redis shared semantic cache + Prometheus + Grafana):
CACHE_BACKEND=redis REDIS_ADDR=redis:6379 docker compose --profile full up -d --build
```

Front with **Caddy** (`/etc/caddy/Caddyfile`) for automatic Let's Encrypt TLS + SSE streaming flush:

```caddyfile
llm.yourdomain.com {
    reverse_proxy 127.0.0.1:8787 {
        flush_interval -1
    }
}
```

---

## Production Hardening Checklist

| Setting | Local / Demo Default | Production Recommendation |
|---|---|---|
| `GATEWAY_API_KEY` | Empty (open local mode) | Strong 32-byte secret (`openssl rand -hex 32`) |
| `UI_ENABLED` | `true` (Switchboard at `/ui`) | `true` for internal teams/demos, or `false` for headless API-only edge |
| `CACHE_BACKEND` | `memory` (single binary) | `memory` for 1 instance; `redis` when scaling >1 replica horizontally |
| `CACHE_EMBEDDING_PROVIDER` | `auto` (upgrades to OpenAI/Gemini or zero-key `local`) | `openai` / `gemini` / `ollama` for neural embeddings, or `local` for <0.3ms zero-egress |
| `CORS_ALLOWED_ORIGINS` | `*` | Your frontend origin (e.g. `https://app.yourdomain.com`) |
| Hot Reload Pricing/Routing | Restart or `kill -HUP <pid>` | Send `SIGHUP` after updating `routing.yaml` / `pricing.yaml` for zero-downtime reload |

