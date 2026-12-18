# Deploying OmniRoute

OmniRoute builds into a single static Go binary containing the OpenAI-compatible router, circuit breakers, token buckets, L1/L2 semantic vector cache, and the embedded Switchboard UI (`//go:embed`). It requires no external database by default.

---

## Option 1: Render Free Tier (Recommended Zero-Card Cloud Deploy)

A pre-configured [`render.yaml`](../render.yaml) (`plan: free`) is checked into the repo root:

1. **Blueprint deploy:** In the Render dashboard, select **New +** → **Blueprint**, connect your GitHub repo, and apply [`render.yaml`](../render.yaml).
2. **Or manual Docker Web Service:** **New +** → **Web Service** → choose **Docker** runtime, **Free** instance, **Health Check Path:** `/healthz`.
3. **Environment variables:**
   - `GATEWAY_PORT=8787` (OmniRoute also falls back to Render's injected `PORT`)
   - `UI_ENABLED=true`
   - Leave `GATEWAY_API_KEY` empty for an open click-and-play demo using keyless/free models, or set a strong secret (`openssl rand -hex 24`) to require Bearer auth.

Live endpoints once built:
- **Web UI:** `https://<your-service>.onrender.com/ui`
- **OpenAI Base URL:** `https://<your-service>.onrender.com/v1`

### Carry public counters across a redeploy

The hero reads lifetime requests, successful failovers and average cached latency from `/api/stats/public`. On Render, use the existing Upstash Redis instance through `UPSTASH_REDIS_REST_URL` and the read/write `UPSTASH_REDIS_REST_TOKEN` in the service environment. Every branch uses the same hash key, `omniroute:public_stats`. This works with the response cache configured as `memory`. Render Free services use temporary filesystems, so the local JSON fallback can disappear during a redeploy. [Render free service storage](https://render.com/docs/free#upgrading-to-a-paid-instance)

1. Before changing the deployed branch, confirm the running service has both Upstash settings and its hash contains the existing totals. Record the current public response from `/api/stats/public`. If the live service still uses a local stats file, save its raw snapshot before replacing the instance and import the four counters into the intended Redis hash once. The public endpoint reports an average and does not expose both raw latency fields needed to reconstruct it.
2. Keep the same Upstash database when deploying the new build. If switching to a separate service, configure the same settings on the destination before it takes over. Use a separate store for a test service if you want to exclude test requests from production totals.
3. The Render Blueprint sets `REQUIRE_EXISTING_PUBLIC_STATS=true`. An existing service then needs the two Upstash settings, a successful read and a positive saved request count before it starts. Check the Render service's Environment page before deploying. The Blueprint deliberately leaves secret values out of Git. For a brand-new site with no counters yet, set the guard to `false` while bootstrapping the store. [Render Blueprint secret settings](https://render.com/docs/blueprint-spec#sync-false)
4. After rollout, recheck the public stats endpoint. Requests served and failovers handled should be at least their saved predeploy totals. The new process periodically rereads the shared hash while the proof strip is in use, including after the old process's last flush. Average cached latency can change as new requests arrive. Keep the same store when rolling back to the previous build.

The read/write Upstash token must allow Redis `EVAL`. Each batch atomically updates the four existing counters and leaves a one-day retry marker. If the server applied a batch but its reply was lost, resending the same batch within that window leaves the totals intact. [Upstash Lua support](https://upstash.com/blog/lua-scripting-on-upstash-redis-atomic-operations-over-http)

---

## Option 2: Fly.io (`fly.toml`)

[`fly.toml`](../fly.toml) configures a `shared-cpu-1x` (`256mb`) microVM with `auto_stop_machines = "suspend"` for fast wake and automatic HTTPS:

```bash
fly auth login
fly launch --copy-config --no-deploy --ha=false

# Set GATEWAY_API_KEY if adding paid provider keys:
# fly secrets set GATEWAY_API_KEY="$(openssl rand -hex 24)"
# Optional free/cloud provider keys:
# fly secrets set GEMINI_API_KEY="..." GROQ_API_KEY="..." OPENROUTER_API_KEY="..."

fly deploy
```

Live endpoints:
- **Web UI:** `https://<your-app>.fly.dev/ui`
- **OpenAI Base URL:** `https://<your-app>.fly.dev/v1`

---

## Option 3: Instant Public Share From Local Machine

When running locally via `make run`, OmniRoute binds to `*:8787` so it works immediately on LAN phones (`http://<your-lan-ip>:8787/ui`) or can be tunneled with zero cloud setup:

```bash
cloudflared tunnel --url http://localhost:8787
# or with Tailscale:
tailscale funnel 8787
```

---

## Option 4: VPS + Docker Compose + Caddy Auto-HTTPS

Best for sustained always-on workloads:

```bash
# Single container (Gateway + UI + In-Memory Semantic Cache):
docker compose up -d --build

# Full stack (Gateway + Redis + Prometheus + Grafana):
CACHE_BACKEND=redis REDIS_ADDR=redis:6379 docker compose --profile full up -d --build
```

Front with Caddy (`/etc/caddy/Caddyfile`) so SSE streams flush immediately:

```caddyfile
llm.yourdomain.com {
    reverse_proxy 127.0.0.1:8787 {
        flush_interval -1
    }
}
```

---

## Production Checklist

| Setting | Open Demo Default | Production Recommendation |
|---|---|---|
| `GATEWAY_API_KEY` | Empty (open mode) | `openssl rand -hex 32` |
| `UI_ENABLED` | `true` | `true` for internal dashboards, `false` for headless API gateways |
| `CACHE_BACKEND` | `memory` | `memory` for 1 instance; `redis` (e.g. Upstash) for multi-replica clusters |
| `CACHE_EMBEDDING_PROVIDER` | `auto` (`local` or `openai`/`gemini`) | `openai` / `gemini` for neural embeddings, or `local` for `<0.3ms` offline hashing |
| `CORS_ALLOWED_ORIGINS` | `*` | Your frontend origin (`https://app.yourdomain.com`) |
| Reload YAML Configs | Restart | `kill -HUP <pid>` reloads `routing.yaml` and `pricing.yaml` with zero downtime |
