# OmniRoute implementation plan

[Live demo implementation and verification](live-demo.md)

## Branch status

C1–C3, D1, R1 and R2 are on the feature branch. The guest experience offers keyless live inference and a separate simulator walkthrough. Production stats use a shared Redis hash across builds. R3–R4 and P1–P3 are future work. Use these checks before handing off a change.

| Area | Verified locally | Remaining check |
|---|---|---|
| Cache | Local 384-dimensional vectors at 0.78 gave 8/8 exact hits and 5/8 paraphrase hits under the guarded policy. Cosine alone had 6/8 but replayed both wrong answers in separate regressions. | Expand the unseen pairs. The six held-out cases produced five correct rejects and one missed paraphrase. No hit means precision is undefined. |
| Demo | Playwright passed at 1440×900 and 390×844 in both themes. The simulated walkthrough completed without contacting the live fixture. The HTTP paraphrase hit at 0.78 and missed at 0.98. | Check the deployed build with a fresh browser session. |
| Redis | The two-session test and public stats batch replay passed on disposable Redis. Command tests cover scoped and global clears, duplicate keys, oversized scan pages and partial errors. | Confirm that Render connects to the database holding the current public counters. |
| Streams | The full race suite passed. A direct keyless Kilo stream completed, and OmniRoute streamed from AI Horde after receiving a Kilo HTTP 429. Adapter fixtures check malformed events, finish reasons and unexpected EOF. | Availability and completion behavior can vary across free models. Recheck the live path before deployment. |

## What this branch delivers

| Area | What changed and how to review it |
|---|---|
| Cache correctness | One prepared identity drives lookup, storage and scoped purge. Candidate checks protect against known false semantic matches before cosine ranking. Run the offline walkthrough to see 8/8 exact replays and 5/8 paraphrase replays. |
| Provider reliability | Streaming holds each provider's usage until it starts sending text. An unsuccessful attempt cannot inflate the next provider's usage. Truncated or interrupted text stays out of the cache. |
| Public demo | **Try live models** makes a fresh keyless upstream call. The simulated walkthrough shows real gateway behavior with labeled scripted answers. Compare displays failures and skipped circuits explicitly. |
| Redis isolation | Clearing one session scans only its own partitions. Both transports share the prepared key, and the integration test verifies that another visitor's cache stays available. |
| Public counters | Requests served, cached response average, and failovers continue from the same Upstash database. The Render guard protects the startup read, and retry markers protect the totals if a write reply is lost. |

See the [live demo walkthrough](live-demo.md) for changes by commit and the [deploy checklist](../DEPLOYMENT.md#carry-public-counters-across-a-redeploy) before changing the production branch.

## Start here

**Next implementation task is R3.** Ranking can use new prices after reload while the handler calculates cost with old prices. The first test should pause a request during a reload and verify that one price table drives the entire request. Keep Go, the single binary, existing adapters, memory by default and optional Redis.

| ID | Deliverable | Depends on |
|---|---|---|
| [C1](cache.md#c1) | Offline examples that measure wrong answers as well as hits | None |
| [C2](cache.md#c2) | One cache policy and versioned request identity | C1 |
| [C3](cache.md#c3) | Reject unsafe semantic matches before replay | C2 |
| [D1](runtime.md#d1) | Demo shows actual cache and failover outcomes | None |
| [R1](runtime.md#r1) | Clear only the requested Redis partition | None |
| [R2](runtime.md#r2) | Protect streaming failover and cancellation | None |
| [R3](runtime.md#r3) | Use consistent routing and pricing after reload | None |
| [R4](runtime.md#r4) | Optional input + output cost strategy | R3, C2 |
| [P1](scale.md#p1) | Reuse embeddings and bound background writes | C3 |
| [P2](scale.md#p2) | Share identical concurrent JSON generations | P1, R3 |
| [P3](scale.md#p3) | Benchmark and narrow semantic scans | C3, R1 for Redis |

## Target request path

The routing snapshot (R3), bounded write queue (P1) and sharing of in-flight work (P2) are proposed. The current code starts a background goroutine for a cache write.

```text
App or UI → auth → client limit → parse → resolve tenant and demo scope
  → capture routing and pricing snapshot → derive cache keys and policy
  ├─ bypass / refresh → live path
  ├─ L1 exact hit → replay JSON or SSE
  └─ L1 miss → check L2 eligibility → embed → filter candidates → rank
               ├─ compatible match above or at threshold → replay
               └─ ineligible, rejected, missed or lookup failed → live path

Live path
  → optionally join identical in-flight JSON generation
  → rank providers → check rate and circuit → call adapter → retry if safe
  → reply with telemetry + enqueue eligible successful answer once

Compare → selected adapters concurrently, independent of chat cache and failover
```

**Ownership.** The handler owns HTTP, demo scope and response formatting. The cache engine owns eligibility, keys, verification and storage. The router owns ranking, retries and provider health. Adapters own vendor translation. The UI displays observed outcomes. Keep these boundaries inside the existing packages.

**Tradeoff.** More conservative reuse sends more traffic upstream. Track wrong reuses, valid matches missed, provider calls, p95 latency and estimated generation spend separately. Higher hit rate alone cannot establish improvement.

## Prompt to give another model

Use the repository root as the working directory. Share the current branch and any project diffs needed for the task.

> Implement only **R3** from `docs/implementation/README.md` and its linked section. Read the current code and confirm prerequisites first. Preserve other working-tree edits. Add a focused regression case before changing behavior. Keep the diff limited to the named responsibilities and necessary tests. Preserve existing HTTP, SSE and demo behavior except for explicitly specified changes. Avoid unrelated refactors, new services, paid calls and dependency upgrades. Run the relevant checks below. Report files changed, before/after evidence, test results, unverified cases, compatibility impact and rollback. Leave changes unstaged and uncommitted. Stop after this ID.

Replace R3 with the desired ID for later runs. Serialize changes to shared files, especially `cache.go`, `handlers/chat.go` and `router.go`. A card with unmet prerequisites should report what is missing.

## Verification for each handoff

From the repository root, use the relevant package tests first, then the full suite.

```sh
cd gateway
go test -race ./cache ./router ./resilience
go run ../scripts/cache_walkthrough.go
go test ./cache -run TestSemanticEvaluation -v
go vet ./...
go test -race ./...
```

Run the following integration checks from `gateway/` in a socket-enabled environment with Playwright and Chromium installed. Use a disposable standalone Redis instance at the specified address. The test uses a unique prefix and short TTL. Omit the Redis command for memory-only deployments.

```sh
OMNIROUTE_TEST_REDIS_ADDR=127.0.0.1:6379 go test -race -count=1 ./handlers -run '^TestDemoMode_RedisSessionIsolation$' -v
go build -o omni-router .
node ../scripts/shots/verify_ui.mjs
```

No live provider keys are needed for these tests.

**Release one change at a time.** Retain the previous binary and config. For changed cache formats, version the namespace and let old entries expire. On rollback, keep reuse disabled until old entries have expired or switch to an empty namespace. Never clear unrelated data to roll back a release.
