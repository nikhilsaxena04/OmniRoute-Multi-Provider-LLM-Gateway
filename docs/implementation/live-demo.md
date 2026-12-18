# Live demo on feat/cache-stream-hardening

## How the branch evolved

| Revision | What changed |
|---|---|
| `f828008` · main | The keyless routing order preferred Pollinations. A model alias HTTP 400 stopped the chat backend. The guided UI swallowed the SSE error, continued to Compare, and could show a fabricated cache hit and a trip against the placeholder provider `router`. |
| `b2dec1e` | Introduced the prepared cache identity, the Redis partition clear, and the guarded semantic policy. |
| `6876808` | Kept metadata with each stream attempt, preserved finish reasons, and made alias HTTP 400s retryable. Changed the Pollinations model alias and reduced the response header timeout from 15 to 6 seconds. |
| `39a18fa` | Removed the hidden system instruction from the playground, reported actual cache outcomes, and checked streamed errors before continuing the tour. |
| `b904519` | Added the implementation notes and offline cache walkthrough. The study guide and deck are local and ignored by Git. |
| `43e370d` | Render protects the existing totals at startup. Redis applies each batch once within the retry window. The proof strip periodically refreshes the shared totals during a rolling deploy. |
| Keyless Playground and guided tour | The first action asks a live model without credentials. The keyless pool starts with Kilo Gateway. The separate simulator walkthrough demonstrates cache and failover with labeled scripted answers. |

## Follow a request

1. **Refresh.** The **Simulated walkthrough** button opens the tour and posts one user message with `X-OmniRoute-Cache: refresh`. The chat handler resolves guest session and cache scope. The router preserves configured order within the simulator pool. The gateway streams the fresh answer and finishes the bounded cache write before sending the refresh request's final event. Other chat writes remain asynchronous. [UI](../../gateway/ui/app.js) · [Chat handler](../../gateway/handlers/chat.go) · [Router](../../gateway/router/router.go)
2. **Paraphrase.** The handler uses the same requested model, generation settings and guest scope. The cache checks the exact key, then tests the question against semantic guards and compares compatible vectors. At the local default of `0.78`, the HTTP example scores approximately `0.9083`. Move the slider to `0.98` and retry the paraphrase in a newly seeded session to see a miss. The UI sends the slider value as a request header. [Cache engine](../../gateway/cache/cache.go) · [Semantic policy](../../gateway/cache/semantic_policy.go)
3. **Circuit test.** The tour temporarily opens the simulator circuit for that session and sends a bypass request, so a cache hit cannot obscure the route. The router counts the skipped primary and selects a backup. The tour and the Simulate outage preset restore their temporary trips. The Providers tab can hold a manual trip until you restore it. [UI](../../gateway/ui/app.js) · [Circuit endpoint](../../gateway/handlers/models.go)
4. **Compare.** A guest comparison calls the enabled simulators concurrently and reports the fastest successful result. A provider tripped in that guest session is marked skipped. **Include live providers** sends an explicit provider list and preserves timeout or error rows alongside successful answers. In Playground, choose an individual provider with the model selector. An opted-in Pollinations stream has a three-second budget until its first text. A JSON completion from Pollinations has a three-second budget for the full response. Other OpenAI-compatible providers keep their configured behavior. [Compare handler](../../gateway/handlers/compare.go) · [Provider config](../../gateway/config/providers.yaml) · [OpenAI adapter](../../gateway/provider/openai.go)

**Try live models** opens Playground with `omniroute/keyless` selected. It sends fresh requests to anonymous live providers only, bypasses the cache, and caps output at 256 tokens. The default order is Kilo Gateway (`z-ai/glm-5.3:free`), AI Horde, then Pollinations Classic. Kilo uses low reasoning effort to leave room for answer text and a seven-second budget until first text. AI Horde gets twenty seconds for its volunteer queue. Pollinations gets three seconds. [Kilo anonymous access and rate limit](https://kilo.ai/docs/gateway/authentication) · [AI Horde anonymous API and models](https://oai.aihorde.net/docs)

The router retries upstream errors before the first text and reports the selected provider and failover count. If the stream already started, it surfaces the interruption so the user can retry. When each attempted provider fails before producing text, Playground includes those failures. Kilo's upstreams can apply their own shared quotas as well as Kilo's per-IP limit. Choosing a different anonymous service for fallback allows the request to succeed when one pool is full. Shorter budgets reduce wait time but cut off volunteer workers that would have answered. Live chat generates a model response and has no web search.

The demo has its own cache scope version so a simulator request cannot replay the previous guest routing policy's saved answer. Session isolation, matching rules and Redis clear behavior still use the prepared identity. API-key requests retain the normal provider policy.

Normal motion leaves each cache and failover result on screen before moving on. The active step reveals an underline, and summary cards enter in sequence. Reduced motion shortens the pauses and disables the animations.

The hero proof strip reads gateway request and failover counters and mean cached latency. It carries the existing counters across deploys when each build uses the same Upstash Redis hash. It starts with em dashes. GitHub stars refresh in the background, so the proof response is independent of that lookup. Costs shown in the UI are estimates based on reported token use and configured prices. See [carrying counters across a redeploy](../DEPLOYMENT.md#carry-public-counters-across-a-redeploy) before switching the live branch.

## Verification

- With a controlled Pollinations stall before the fix, the real handlers took 6.10 s for the seed, 6.11 s for the circuit step, and 6.01 s for Compare. The full tour took about 19 s in an emulated DOM.
- After the fix, the same fixture received zero calls during the default tour. The seed took about 94 ms, the circuit step took about 104 ms, default Compare took about 155 ms, and the tour took about 1.3 s with reduced motion. With normal motion and the added reading time, the same tour took about 4.9 s. The explicit live comparison hit its three-second limit and kept the simulator results. These are local fixture measurements.
- Ask replayed an exact answer, Paraphrase hit at `0.78` and missed at `0.98`, and the slider accepted `0.50`. Simulate outage reported one failover and restored the primary. An independent session stayed closed while the first session's circuit was tripped.
- Through OmniRoute, Kilo streamed the rainbow example with `BYPASS` and `[DONE]` in 1.93 s. Another request received a Kilo `429`, then streamed a fresh AI Horde answer in 12.01 s with `BYPASS` and `failover_count: 1`. Pollinations returned an alias error or stalled in other probes. These observations depend on the provider's availability at the time of the request.
- Full Go race tests, `go vet`, the cache walkthrough and browser verification passed. The Redis session and public counter writes were checked against a disposable Redis instance. Public counters also survived a local restart using the same JSON file. Production counter storage still needs to be confirmed before switching branches.

## Reproduce and roll back

From the repository root, start the gateway with `make demo`. Use a clean browser profile for an empty session. To start the public counters at zero, run with a fresh `STATS_FILE` and local stats storage. Open `http://localhost:8787/` and click **Try live models** to submit your own prompt, or **Simulated walkthrough** to follow the four steps above, then test Ask, Paraphrase, Simulate outage, manual trip and restore, and comparison with and without live providers.

```sh
curl -sS -c /tmp/omniroute-demo-a.cookies http://localhost:8787/api/stats
curl -sS -c /tmp/omniroute-demo-b.cookies http://localhost:8787/api/stats
curl -iN -b /tmp/omniroute-demo-a.cookies http://localhost:8787/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'X-OmniRoute-Cache: refresh' \
  -d '{"model":"auto","stream":true,"prompt":"What HTTP status code means Too Many Requests?"}'
curl -iN -b /tmp/omniroute-demo-a.cookies http://localhost:8787/v1/chat/completions \
  -H 'Content-Type: application/json' -H 'X-OmniRoute-Cache-Threshold: 0.98' \
  -d '{"model":"auto","stream":true,"prompt":"Which HTTP code is returned when rate limiting / too many requests?"}'
curl -iN -b /tmp/omniroute-demo-a.cookies http://localhost:8787/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"omniroute/keyless","stream":true,"prompt":"Why does bread rise?"}'
curl -sS http://localhost:8787/api/stats/public
(cd gateway && go test -race ./...)
(cd gateway && go run ../scripts/cache_walkthrough.go)
(cd gateway && go build -o omni-router .)
node scripts/shots/verify_ui.mjs
```

The Playwright script passed using a local HTTP 429 fixture for the live provider. It exercises the desktop flow at 1440×900 and checks mobile navigation and layout at 390×844 in Obsidian and Daylight. Test the actual upstream separately if you need to confirm a working live alias.

Use the previous feature build at `43e370d` with its matching provider configuration to roll back the demo changes. It retains R1, R2, C2 and C3 and preserves the new Upstash startup guard and write protocol. The versioned guest cache entries can expire by TTL.
