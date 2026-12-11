# OmniRoute — Spoken Script & Slide Talk Track

## 15-second version
> "OmniRoute is an OpenAI-compatible LLM gateway built in Go. Swap one base URL to get sub-millisecond local semantic caching, automatic failover when a provider errors out, and side-by-side provider comparison—verified in a live, session-isolated demo sandbox you can test right in the browser without keys."

---

## 60-second version
> "Every demo LLM dashboard looks alive until you actually inspect the numbers. My first build printed 42 milliseconds of latency on providers with zero calls, and global circuit buttons let one visitor break state for everyone else.
>
> I rebuilt OmniRoute around one truth rule: show a dash until real traffic hits the gateway. On open, any visitor can run the 30-second guided demo—finishing live in ~6.4 seconds—first a cold miss, then a semantic paraphrase cache hit scored locally by a 384-dimension embedder, then a session-isolated outage failover, and finally a parallel four-provider latency race.
>
> Under the hood, everything runs from one single Go binary with zero external dependencies needed to evaluate it: `X-OmniRoute-Session` isolates each visitor's sandbox, an IP bucket protects the free tier, and `go test -race` plus 16 Playwright captures verify every visual and API guarantee before release. Point any OpenAI client at one URL and test it live."

---

## Slide-by-slide talk track (1–2 lines per slide)

- **01 / Cover — Built to route past outages.**
  OmniRoute wraps multiple LLM providers behind one OpenAI-compatible endpoint, adding local semantic caching, failover, and live comparison in a single Go binary.

- **02 / Problem — Demo LLM dashboards lie to visitors.**
  Pre-populated fake latencies at zero calls and shared global circuit switches destroy visitor trust the second someone opens the console.

- **03 / Insight — No traffic. No numbers.**
  Every KPI stays an honest dash until real requests run through the session, with both Obsidian and Daylight themes driven cleanly from one CSS token set.

- **04 / Walkthrough — Four steps prove the whole loop.**
  Running end to end in ~6.4 seconds without an API key, a live walkthrough executes a miss, a cosine paraphrase hit, a failover reroute, and a four-provider speed race.

- **05 / Under the hood — Failover and cache in one Go binary.**
  Circuit state uses a 60-second sliding window, semantic cache matches by cosine angle in under 0.3 milliseconds locally, and both upgrade automatically when external keys exist.

- **06 / Trust — Every visitor gets an isolated sandbox.**
  `X-OmniRoute-Session` scopes simulated outages and cache state per browser, backed by per-IP rate limiting and race-tested concurrency checks.

- **07 / Ship quality — Change one line. Automated gates verify the rest.**
  Point an existing OpenAI SDK client at the gateway URL; live connection probes, `go test -race`, AA contrast checks, and 16 mobile/desktop captures gate every change.

- **08 / Close — Designed. Built. Verified. Shipped.**
  Built end to end by Nikhil Saxena—try the live sandbox at https://omniroute.cohire.works, inspect the Go source, or reach out via email or LinkedIn.

