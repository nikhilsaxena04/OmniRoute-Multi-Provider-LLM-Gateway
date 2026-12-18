# Cache correctness

[Execution order and handoff prompt](README.md) · Paths below are relative to the repository root.

## C1

### Measure incorrect reuse before tuning similarity

**Scope** — [cache tests](../../gateway/cache/cache_test.go), new labeled fixtures under `gateway/cache/testdata/`, [existing pairs](../../eval/eval_dataset.json) and [offline walkthrough](../../scripts/cache_walkthrough.go). Tests and evaluation only.

**Before verification** — With the local 384-dimensional embedder, one isolated pair per partition and threshold 0.78, the walkthrough returned 8/8 exact hits and 6/8 paraphrase hits. These eight pairs overlap the hand-written concepts. They do not measure general accuracy.

| Saved → new question | Current score | Desired decision |
|---|---:|---|
| HTTP Too Many Requests → HTTP rate limiting code | 0.908295 | Reuse |
| Token bucket mechanism → burst and refill | 0.690457 | Valid paraphrase, currently missed |
| Convert USD to INR → convert INR to USD | 1.000000 | Reject |
| Capital of France → population of that capital | 0.953897 | Reject |

1. Label pairs by **whether the same answer is valid**. Include positives, unrelated questions, changed facts, negation, dates, quantities, units, reversed roles, case-sensitive code and changed instructions. Separate tuning and held-out examples by topic.
2. Store a distinct placeholder per seed synchronously. Check the returned answer identity as well as the outcome. Add a multi-entry case where two candidates compete. Compute cosine separately for misses because `Lookup` omits their score.
3. Report true hits, false hits, missed valid matches and correct rejections. Precision = true hits / all hits. Recall = true hits / all valid pairs. Print counts and mark empty denominators unavailable. Compare thresholds 0.70, 0.78, 0.84, 0.90 and 0.95 on the tuning split.

**Done when** a keyless run reproduces the baseline, exposes both false hits and prints a deterministic report. Keep known failures visible as findings. C3 turns unsafe matches into blocking assertions. Do not tune the embedder to this fixture.

## C2

### Give reads and writes the same rules

**Scope** — [cache.go](../../gateway/cache/cache.go) (`Prepare`, `LookupPrepared`, `StorePrepared`), [chat.go](../../gateway/handlers/chat.go) (`prepareDemoScope` and both response paths), related tests.

**Why** — The old key lowercased and collapsed message text, ignored output settings and joined fields with delimiters. Reads and writes could disagree about semantic eligibility. The v2 partition and exact key now share one prepared request.

1. Derive one immutable request description after demo scope resolution. Serialize a versioned typed structure with explicit field boundaries before hashing. Partition by effective tenant/session, requested model scope, ordered system/developer messages with roles, strategy override, temperature, top_p, max_tokens, stop and user scope. Preserve omitted versus explicit settings. Include ordered roles and original content bytes in the exact key. Exclude transport mode so JSON can replay as SSE.
2. Register the **same computed partition** with the demo manager. Remove independent key building in both handler branches. Keep existing engine callers working through thin wrappers if necessary. A scope label from a caller is not proof of account identity.
3. Share the following eligibility decision between lookup and storage. Use a fresh key version so pre-change Redis records cannot match. Preserve response fields and outcomes.

| Request | Read | Write |
|---|---|---|
| Disabled, bypass, empty or explicitly above temperature limit | No | No |
| Eligible refresh | No, return BYPASS | Replace on success |
| History, system or developer messages, or prompts excluded by the semantic guards | Exact only | Exact only |
| Supported single user question | Enabled tiers | Enabled tiers on complete success |

**Done when** changed case, indentation, settings, instructions, tenant or session cannot reuse a different exact response. Test exact behavior with L2 disabled first. Verify refresh respects disabled and high-temperature policies, long conversations store no vector and both transports share eligible answers. Re-run demo clear and count tests. Expect a cold cache after rollout.

## C3

### Verify a candidate before returning its answer

**Scope** — [semantic policy](../../gateway/cache/semantic_policy.go), [engine](../../gateway/cache/cache.go), [entry and store contract](../../gateway/cache/store.go), [embedder](../../gateway/cache/embedder.go), [memory](../../gateway/cache/memory_store.go), [Redis](../../gateway/cache/redis_store.go) and C1 fixtures.

**Why** — Sorting nearby word pairs discards direction. A threshold change cannot separate two prompts whose vectors coincide.

**Current implementation.** Single user messages pass structural safety guards (excluding negation, conversions, numbers, code and contextual pronouns) plus question-class, unit and aspect checks before cosine ranking. Recognized question forms retain a matching subject. Other eligible questions enter a general class, with aspect and unit qualifiers when recognized. Those cases can share a class across subjects, so the cosine cutoff and fixtures matter. Metrics distinguish ineligible requests from ordinary lookup misses. Finer per-candidate rejection counts remain optional follow-up work.

1. Start conservatively. Allow L2 only for one user turn. System and developer instructions can make a reply depend on the exact wording, so use exact caching for those requests. Keep exact reuse for longer chats. For code, conversions, calculations, negation or ambiguous numbers, prefer exact-only. For freshness-sensitive or personal answers, allow an explicit full bypass. Apply the same rules when saving.
2. Before stopword removal, derive a small comparison record with normalized subject and requested fact for supported question families. Require compatible facts and matching protected values. Treat unknown or ambiguous intent as a miss. For example, distinguish a capital’s name from its population. Keep the HTTP paraphrase positive. Never special-case whole test sentences.
3. Persist the record and a fingerprint of the actual embedder, model, dimension and feature version. Skip incompatible entries in both stores **before** selecting the best score, updating LRU or counting savings. A threshold override may change only the score cutoff. Keep one shared Go compatibility function.
4. Record bounded rejection reasons without prompt or tenant labels. Keep raw similarity visible in offline evaluation. Evaluate held-out pairs once after tuning and publish any lost recall.

**Done when** both measured false hits become misses even at low thresholds, safe HTTP paraphrases still hit, incompatible vector versions never match and an unsafe highest scorer cannot hide a lower safe candidate. Require zero false hits on the named regression cases. Report remaining errors separately. Roll back by setting `semantic_enabled: false` in cache YAML and restarting with L1 retained.
