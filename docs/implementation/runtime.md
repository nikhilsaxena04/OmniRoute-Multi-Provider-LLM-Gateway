# Demo, storage and routing

[Execution order and handoff prompt](README.md) · Each section is a separate change.

## D1

### Show what actually happened in the demo

**Scope** — [app.js](../../gateway/ui/app.js) (`dispatchChat`, `recordDispatchTelemetry`, guided demo), [UI checks](../../scripts/shots/verify_ui.mjs). The playground sends a single user message. Adding a hidden system instruction would make every guided request exact-only.

1. The guided seed sends `refresh`. Display “Fresh answer · refresh” for its BYPASS. Distinguish ordinary MISS, BYPASS, BYPASS_ERROR, EXACT_HIT and SEMANTIC_HIT in badges, graph and summary. Use “Unavailable” for missing telemetry.
2. Replace `r2.sim || 1` and hard-coded hit labels with actual outcome, score, cost and savings. Show cosine only for a measured semantic hit. The API sets 1 for L1 by convention. Display a failover only when telemetry confirms one. Keep simulator labels visible.
3. Exercise all outcomes with stubbed JSON and SSE, including a missing score and a paraphrase miss. Preserve the session trip reset on exit.

**Done when** a forced miss cannot render “L2 hit”, a fabricated 1.00 score or unearned savings. Compare displayed values with the final SSE telemetry. No backend changes.

The [live demo follow-up](live-demo.md) records the guest simulator pool, explicit live calls, and the end-to-end verification steps.

## R1

### Make Redis clear respect the partition

**Scope** — [RedisStore.Clear and Put](../../gateway/cache/redis_store.go), [CacheAdminHandler](../../gateway/handlers/models.go), [session isolation tests](../../gateway/handlers/demo_isolation_test.go).

**Why** — The handler passes each demo partition to Clear. Before R1, Redis discarded that argument and deleted all keys matching its prefix. The two-session handler test now runs on memory by default and optionally on Redis.

1. For a nonempty partition, operate only on that partition’s membership set and its entry keys. Iterate in bounded batches. Missing membership means zero removals. Never fall back to a prefix-wide delete. Count deleted entries separately from index keys.
2. Keep explicit global clear separate. Use cursor-based SCAN with the configured namespace and bounded deletes instead of KEYS. Check context and propagate errors. Surface index-write failures in Put. Document how concurrent writes during a clear are treated.
3. Test two partitions and an unrelated key against disposable Redis. Include expired members, repeat clear, an empty partition index, a failed batch and more members than one batch. Mirror the existing two-session test using Redis.

**Working tree.** A scoped clear scans its partition with SSCAN. Each Lua batch deletes up to 128 values and removes their index members together. A write adds membership, extends the index lifetime when necessary and publishes the expiring value in one Lua script. This requires `EVAL` and a standalone Redis deployment. These multi-key operations do not support arbitrary Redis Cluster hash slots.

Global clear uses SCAN and counts only deleted entries. A whole clear is best effort across batches. Concurrent writes may survive or be cleared, and a failure can leave partial progress. Retry after pausing writes if a complete purge is needed. Entry counts are local estimates. The Redis store has no per-session count implementation, so the dashboard shows an em dash for that value. The numeric API field still falls back to zero. The integration test checks actual replay and the deletion receipt.

**Done when** clearing A removes A’s exact and semantic entries, B can still replay its original answer, and the unrelated key always survives. Never reset the whole count on scoped clear. Treat exact shared entry counting as a separate concern. If verification fails, keep the deployment on memory.

## R2

### Keep an unsuccessful stream attempt out of the winning response

**Scope** — [ExecuteStream](../../gateway/router/router.go), [handleStream](../../gateway/handlers/chat.go), [router tests](../../gateway/router/router_test.go) and [handler tests](../../gateway/handlers/handlers_test.go). Check provider termination in [adapter tests](../../gateway/provider/completion_test.go).

1. Add a fake provider that emits usage metadata, then fails before text. Previously, chunks reached the handler before the router committed to a provider. Hold pre-text usage per attempt and discard it on retry. Forward the winner’s usage only.
2. Preserve the first nonempty text as the commitment point. Before it, retry eligible provider failures. After it, emit one stream error and terminate without storing partial text. Keep the router responsible for closing the shared output.
3. Cancel each attempt on exit. Check parent cancellation before trying another provider. Release any acquired half-open probe on an aborted attempt. Keep adapter sends context-aware.

**Working tree.** The first text commits a stream. Usage from rejected attempts is discarded. The handler forwards the reported finish reason and only caches completed answers. OpenAI-compatible and Gemini streams need a finish reason or `[DONE]`. Claude needs `message_stop`. Malformed events, explicit stream errors and unexpected EOF end the attempt with an error. An endpoint that previously relied on plain EOF will now need an explicit completion marker.

**Done when** A emitting usage then a 429 followed by successful B returns only B’s content and usage. A failing after text never calls B. Cancellation before and after the first chunk unblocks goroutines. Use test channels and deadlines, run the cases repeatedly under `-race`, and check exactly one normal end marker for connected clients.

## R3

### Use one routing and pricing snapshot per request

**Scope** — [SIGHUP wiring](../../gateway/main.go), [router](../../gateway/router/router.go), [chat](../../gateway/handlers/chat.go), [compare](../../gateway/handlers/compare.go), [status](../../gateway/handlers/models.go).

**Why** — Reload updates router pointers. The handlers still hold startup pricing and status configuration. One call can be ranked and charged against different tables.

1. Publish immutable routing and pricing together through one synchronized owner. Capture the snapshot once per request and pass it through selection and cost calculation, including final SSE usage and all compare workers.
2. Make status and provider prices read the same snapshot. Keep circuits, buckets and latency history intact. Limit hot reload to supported ranking and price fields. Reject invalid reloads and log restart-only provider, cache or limiter changes.
3. Use a barrier to pause request A after it captures version 1. Reload version 2, start B, then release A. Assert internally consistent estimates on both sides.

**Done when** JSON, SSE, compare and status agree on the applicable configuration, failed reloads preserve version 1 and concurrent reload tests pass under `-race`. Restore the previous configuration and reload to revert.

## R4

### Add an opt-in estimate of total generation cost

**Scope** — [routing config](../../gateway/config/routing.yaml), [router ranking](../../gateway/router/router.go), [pricing](../../gateway/config/config.go), [model catalog](../../gateway/handlers/models.go) and tests.

1. Preserve existing `cheapest` input-price behavior. Introduce a distinct `estimated_cost` alias and pass request information into ranking. Estimate input tokens across all messages. Estimate output with a documented configurable typical size capped by a positive max_tokens.
2. Use the same pricing snapshot as accounting. Rank by (input estimate × input rate + output estimate × output rate) / 1,000,000. Put missing prices last, preserve explicit free rates and use priority to break ties. Keep actual returned usage for final cost.
3. Try synthetic input/output rates of $1/$10 for A and $2/$2 for B per million tokens. With 1,000 input and 500 output tokens, A costs $0.006 and B costs $0.003. Input-only prefers A. Estimated total prefers B. Test unknown prices, ties, aliases, circuit skips and the cache partition for the new alias.

**Done when** old aliases retain their behavior and a reproducible example explains the new choice. This estimates generation cost only. No claim of guaranteed minimum spend. Remove the new alias to disable it.
