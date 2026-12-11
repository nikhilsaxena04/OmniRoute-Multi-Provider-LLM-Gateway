# OmniRoute UI/UX Revamp — Spec for the Agent

## Context
OmniRoute is my multi-provider LLM gateway written in Go. It exposes an OpenAI-compatible API
(/v1/chat/completions, /v1/compare, /v1/models, /healthz, /readyz, /metrics) with sliding-window
circuit-breaker failover, an L1 exact + L2 semantic cache, token-bucket rate limiting, and
multi-provider compare. It is deployed on Render (free tier). The frontend has a landing page plus a
live dashboard with pages: Switchboard, Compare, Semantic Cache, Circuits, SDK & CLI.

Audience: recruiters and engineers at AI startups who open the link for 30–90 seconds, mostly on a
laptop, sometimes on a phone. They must understand what it does and SEE it work within 10 seconds,
without reading docs.

Design bar: modern dev-tool startup quality (reference feel: Linear, Vercel, Resend; same-category
products: Portkey, Helicone, OpenRouter). Calm, precise, trustworthy. Not "hacker terminal cosplay".

## Hard Rules
1. Inspect the repo first. Keep the existing frontend stack and the Go backend. Do not rewrite the
   framework or change existing public API shapes. New endpoints only where this spec lists them.
2. TRUTH RULE: every number shown must come from the live backend OR carry a visible "Example" label.
   No data yet → show "—". Never hard-code values (no "<2 ms" with 0 vectors, no 42ms latency with
   0 calls, no chart before real samples exist).
3. Show the real upstream model id that actually answered. Never brand a free proxy as a premium model.
4. No new heavy dependencies without a one-line justification in the plan.
5. Light + dark themes from ONE token set. Respect prefers-color-scheme and prefers-reduced-motion.
6. WCAG AA contrast for all text. Status is never shown by color alone (icon + text).
7. One focused commit per phase, conventional commit messages.

## Workflow
- First, produce an Implementation Plan artifact: current UI file structure, changes per phase,
  backend changes, risks. Then STOP and wait for my approval.
- Do one phase at a time. After each phase: run locally, open every changed page in the browser at
  1440×900 and 390×844, take screenshots, fix anything broken, and report in a Walkthrough with
  the screenshots attached.

## Phase 1 — Truth & Demo State (backend + data)
- DEMO_MODE env flag.
- Per-visitor sandbox in demo mode: issue a session id (cookie). Scope cache entries, simulated
  circuit trips, "Clear my cache", "Reset circuits", and stats to that session, so one visitor can
  never break the demo for another. Real API clients keep normal behavior, scoped by
  X-OmniRoute-Tenant.
- Add GET /api/stats (session-aware) returning: requests, l1_hits, l2_hits, misses, hit_rate,
  avg_cached_ms, avg_upstream_ms, usd_saved, and per provider {calls, p50_ms, p95_ms, state,
  last_error, model_id}. All dashboard numbers read from this (poll every 2s or use SSE).
- Add GET /api/stats/public: all-time aggregates (requests served, avg cached latency, failovers
  handled) for the landing page. If it fails, hide that section; never show placeholder numbers.
- Hero graphic: drive it from a real recorded trace, or add a small "Example trace" label.
- Cold start: on landing load, ping /healthz in the background. If no reply within 1.5s, show a slim
  banner "Waking the demo server (free tier) — about 30s" with a progress indicator, and disable
  demo buttons until healthy.
- Public demo protection: per-IP token bucket (e.g. 20 req/min, 200/day), max prompt length 2,000
  chars, and a friendly 429 card in the UI.

## Phase 2 — Design System
- CSS variable tokens: bg, surface, surface-raised, border, text, text-muted, accent (keep the
  existing ember/orange), success, warning, danger. Light + dark values for each.
- Type: one sans (Inter or Geist) for UI; one mono (JetBrains Mono or Geist Mono) ONLY for numbers,
  code, ids, latencies. Scale: 12/13/14/16/20/28/48/64. Self-host or preload fonts.
- All labels in sentence case. Remove every ALL-CAPS letter-spaced mono label.
- 4px spacing grid. Radius 8 (controls) / 12 (cards). 1px borders. At most one subtle shadow level.
- Formatting helpers, used everywhere:
  formatMs → "1.4 ms" under 10ms, integers above ("412 ms")
  formatPct → one decimal ("62.5%")
  formatUSD → "$0.00" normally, "<$0.01" for tiny totals, "$0.00018 / req" for per-request
  formatCount → "1.2k"
  Empty/no data → "—"
- Components: Button (primary/secondary/ghost/danger), StatusBadge (icon + text), StatCard (label,
  value, empty state), Card, Tabs, CodeBlock (copy button with "Copied" feedback; never clips
  content, wraps or scrolls with an edge fade), Toast, Skeleton, Kbd, Stepper.
- Motion: 150–200ms ease-out, only on real state changes (circuit trips, cache hits, new results).
  No decorative looping animations.

## Phase 3 — Landing Page
In order, short and scannable:
1. Nav: logo, "Connect", GitHub (with star count), theme toggle, "Open live demo" button.
   FIX: the sticky nav currently overlaps the app frame below it (logo cut off, faded top bar).
2. Hero: keep headline "Built to route past outages." Subhead in plain words: "One
   OpenAI-compatible endpoint. Automatic failover, semantic caching and model comparison — change
   one line." CTAs: "Run live demo" (primary), "View on GitHub" (secondary). Below: the copyable
   base_url diff (old OpenAI URL struck through → OmniRoute URL).
3. Proof strip: 3 live numbers from /api/stats/public (hidden if unavailable).
4. How it works: 3 steps with a tiny diagram: Your app → OmniRoute → providers.
5. Feature blocks, each = one short sentence + one small real visual:
   - Failover: trace timeline (failed provider → instant relay → 200). Badge text: "Instant
     failover" (NOT "0ms relay").
   - Semantic cache: replace the circular "hit zone" with an ANGULAR WEDGE from the origin, because
     cosine similarity measures angle, not distance. Label the plot "2D projection (illustrative)".
     Show cos(u,v) and threshold τ.
   - Compare: providers racing side by side with latency and cost.
6. Code: tabs Python / TypeScript / cURL / Cursor. Every snippet copyable and actually tested.
7. Architecture + honest notes: small diagram. One plain sentence on what the local 384-dim
   embedder actually is, and when it upgrades to OpenAI/Gemini embeddings.
8. Footer: GitHub, author (Nikhil Saxena), LinkedIn, license.
Landing must look correct at 390px width.

## Phase 4 — Dashboard
Shell:
- Sidebar: Playground, Compare, Cache, Providers, Connect. Remove the 1–5 number badges (they look
  like unread counts); show shortcuts as Kbd on hover only. Keep the "4/4" health pill.
- Top bar: "Demo · your session" pill, live health, hit rate, saved (formatted per Phase 2, "—" when
  empty).
- Replace the always-visible static terminal with a collapsible "Logs" drawer (closed by default)
  that streams REAL request events: time, route, provider, cache result, latency, status.

First-run experience (MOST IMPORTANT):
- On first open, show a centered card: "See OmniRoute work in 30 seconds" with one "Run demo"
  button. It runs 4 real steps with a Stepper, highlighting the panel involved in each:
  1. Send a question → upstream miss. Show latency + cost.
  2. Send a paraphrase → L2 semantic hit. Show cosine score, latency, $ saved.
  3. Simulate an outage on the primary provider → same request fails over. Show the trace.
  4. Compare all active providers on one prompt.
  End with a summary card of the real numbers and a "Try your own prompt" button.
- "Skip" always visible. Remember completion in localStorage.

Pages:
- Playground (replaces Switchboard + "Prompt & Trace Studio"): left = route graph (friendly provider
  name, real model id in small mono, status badge, p50). Right = prompt box, routing mode
  (Auto / Fastest / Cheapest / specific provider), cache toggle, stream toggle, Send. Response panel:
  streamed text + one compact trace row (cache result · provider · latency · tokens · cost).
  Preset chips: "Ask", "Paraphrase", "Simulate outage".
- Compare: before the first run, an empty state with a "Run comparison" button and NO chart. After:
  a table sorted fastest first (provider, TTFT, total time, tokens, cost) + outputs in collapsible
  side-by-side cards. Charts only from real samples.
- Cache: StatCards ("—" when empty), stacked bar L1 / L2 / miss, threshold slider with one line of
  explanation ("Lower τ → more hits, higher risk of a wrong cached answer"), session-scoped
  "Clear my cache", and a hit log table (prompt, matched prompt, similarity, latency). The empty-state
  hint becomes a button that runs the paraphrase demo.
- Providers (replaces Circuits): rows with friendly name, model id, StatusBadge
  (Closed / Open / Half-open), calls, p50/p95, $/1M tokens, and a session-scoped
  "Simulate outage" button. Collapse inactive providers into "Bring your own key · 9 more
  providers"; the expanded view lists provider names only — never raw env var names in DEMO_MODE.
- Connect (replaces SDK & CLI): base URL with copy, a "Test connection" button that calls /healthz
  and /v1/models and shows the result inline, code tabs with no clipped lines, endpoint links.
  Verify the Python snippet runs against the current official openai SDK; if `resp.omniroute` is
  not accessible as an attribute, use the correct access pattern or read telemetry from response
  headers.
- States everywhere: loading = skeletons; errors = inline message + Retry; rate-limited = friendly
  429 card.

## Phase 5 — Polish & Quality
- Keyboard: Ctrl/Cmd+K palette (keep), Enter sends, Esc closes drawers, visible focus rings.
- Mobile (<768px): dashboard becomes one column with a bottom tab bar; the demo flow still works.
- Lighthouse on landing: Performance ≥ 90, Accessibility ≥ 95, no layout shift.
- Remove dead code, unused styles, console errors and warnings.

## Phase 6 — Screenshot & Video Pipeline
- Add a Playwright script under scripts/shots: fresh session → run the demo flow → capture at
  deviceScaleFactor 2: hero, failover feature, cache feature, playground after demo, compare
  results, providers, connect. Viewport 1440×900, plus 390×844 for the hero. Both themes.
- Frame each image: 64px padding, soft gradient background matching the accent, 12px radius, one
  soft shadow. Output to docs/shots/ with fixed file names.
- Add `make shots`. Update the README: hero shot at top, then a 3-shot grid, then a
  "Run the live demo" link.

## Acceptance Checklist (prove each one in the Walkthrough)
- [ ] A fresh visitor sees the product work within 10s via "Run demo", with only real numbers.
- [ ] No number appears without backend data or an "Example" label.
- [ ] Two separate browser sessions: simulating an outage in one does not affect the other.
- [ ] No horizontal page scroll at 390px (only inside code blocks).
- [ ] The nav no longer overlaps the app frame.
- [ ] Every code snippet copied from the page runs successfully.
- [ ] Light and dark themes both pass AA contrast.
- [ ] `make shots` produces every image with zero manual steps.

## Do NOT
- Invent metrics, testimonials, customer logos, or "used by" sections.
- Add pricing, sign-up, auth, or newsletter forms.
- Use stock illustrations, emojis in the UI, or gradient text everywhere.
- Change the Go routing/caching logic beyond what Phase 1 asks for.

