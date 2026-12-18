# Performance and scaling

[Execution order and handoff prompt](README.md) · Keep each optimization measurable and independently reversible. Use local fakes, synthetic prompts and the same machine for before/after comparisons.

## P1

### Embed once and bound background work

**Scope** — [Engine.Lookup and Store](../../gateway/cache/cache.go), [both chat paths](../../gateway/handlers/chat.go), [startup and shutdown](../../gateway/main.go), [metrics](../../gateway/metrics/metrics.go).

**Why** — A normal semantic miss can embed once during lookup and again inside an independent storage goroutine. Slow embedding calls can accumulate work.

1. Return an internal, request-scoped write description with the prepared key, eligibility, vector and embedder version. Keep it out of the wire response. Reuse the same immutable vector on success. Refresh may embed once during write. If embedding failed, store exact-only when allowed.
2. Replace one goroutine per write with a bounded queue and fixed workers owned by the engine. Copy only required data. Bound job size and write time. On saturation, skip the write and increment a counter. Avoid blocking chat completion. Drain with a deadline at shutdown.
3. Use a counting embedder and blocking fake store to test both JSON and SSE. Replace fixed sleeps in touched tests with completion signals.

**Done when** normal eligible miss plus store makes one Embed call, exact hit makes zero, and queue saturation cannot block a reply. Test shutdown while jobs are pending and confirm failed or partial responses enqueue nothing. Report writes dropped, queue depth and embedding call count. A skipped write can cause a later miss.

## P2

### Share concurrent identical JSON generations

**Scope** — [handleComplete](../../gateway/handlers/chat.go), a small in-process coordinator and handler tests. Leave SSE and compare independent.

1. After a cache miss, let eligible overlapping calls with the same C2 exact identity join one in-flight generation. Include effective strategy and the routing snapshot version in the join key. Skip requests with simulated trips. Exclude refresh, bypass, disabled caching and creative requests. Never use cosine for joining.
2. Give the shared operation a bounded lifetime. A waiting caller can leave on cancellation. Cancel the provider when the last waiter leaves. Remove completed entries on success, error and cancellation. Bound active groups and fall back to ordinary routing at capacity.
3. Share an immutable provider result. Each caller gets a unique completion ID and request timing. Count upstream tokens, estimated spend and cache write once. Track joined callers separately from cache hits. Preserve per-client limits.

**Done when** 50 synchronized eligible callers reach one blocked fake provider exactly once and receive equivalent content. Different scopes and settings stay separate. Cancel the first caller while another waits, then test all callers canceling and a fresh retry after failure. State the limit clearly — sharing covers overlapping calls in one process. The short delay before asynchronous cache storage can still cause a later miss.

## P3

### Reduce scan cost in measured steps

**Scope** — [MemoryStore](../../gateway/cache/memory_store.go), [RedisStore](../../gateway/cache/redis_store.go) and cache benchmarks. Implement P3a first. Treat P3b and P3c as separate decisions.

**P3a · Baseline.** Add benchmarks in test files only. Measure exact and semantic reads at 100, 1,000 and 5,000 entries with 1 and 50 partitions. Include mixed reads and writes and a skewed hot partition. Record allocations, throughput and lock waiting. Use a latency harness for p50/p95/p99, since ordinary Go benchmark output gives averages. For Redis also record fetched bytes and commands per lookup.

```sh
cd gateway
go test ./cache -run '^$' -bench 'Benchmark(Memory|Redis)' -benchmem -count=5
```

These benchmark names are proposed. Require actual benchmark rows in the report.

**P3b · Memory, if scans dominate.** Require P3a results. The current global LRU is scanned under an exclusive lock. Maintain a partition-to-entry index alongside the exact map and LRU. Snapshot immutable candidate data under a short lock. Score outside it, poll context cancellation, then revalidate the winning entry’s identity, partition, version and expiry under lock before promotion. Keep indexes consistent on overwrite, expiry, eviction and clear. Define deterministic tie handling.

**P3c · Redis, if transfer dominates.** Require P3a results and R1. Today SMEMBERS plus MGET transfers full entries before Go scores them. Measure a bounded, partition-scoped scan with lightweight vector records and fetch only the winning answer. Keep TTL and clear behavior aligned with R1. Incomplete scans must fail open instead of replaying unverified partial results. Consider an approximate nearest-neighbor index only if measured latency still misses an explicit deployment target. Compare retrieval recall against exhaustive search and preserve C3 verification.

**Done when** identical fixtures produce the same eligible winner as the exhaustive reference, deadline tests return promptly and race tests pass. Publish before/after latency and memory at the same concurrency. Keep the simpler implementation if the measured gain does not justify the extra memory or complexity.
