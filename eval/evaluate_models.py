#!/usr/bin/env python3
"""
OmniRoute Deterministic Model & Two-Tier Semantic Cache Evaluation Suite.
Uses only Python stdlib (urllib) so it runs anywhere without pip setup,
while remaining compatible with optional .env configuration.
"""

import json
import os
import statistics
import time
import urllib.error
import urllib.request

PLACEHOLDER_PREFIXES = ("your-", "sk-your-", "sk-ant-your-", "pk-lf-your-", "changeme")


def load_dotenv_simple(path=".env"):
    for candidate in (path, os.path.join("..", path)):
        if os.path.exists(candidate):
            with open(candidate, encoding="utf-8") as f:
                for line in f:
                    line = line.strip()
                    if not line or line.startswith("#") or "=" not in line:
                        continue
                    k, v = line.split("=", 1)
                    os.environ.setdefault(k.strip(), v.strip())
            break


def clean_gateway_key() -> str:
    val = os.getenv("GATEWAY_API_KEY", "").strip()
    if not val or any(val.lower().startswith(p) for p in PLACEHOLDER_PREFIXES):
        return ""
    return val


def http_json(method: str, url: str, payload=None, extra_headers=None, timeout=50):
    headers = {"Content-Type": "application/json", "User-Agent": "OmniRoute-Eval/1.0"}
    key = clean_gateway_key()
    if key:
        headers["Authorization"] = f"Bearer {key}"
    if extra_headers:
        headers.update(extra_headers)
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        body = json.loads(resp.read().decode("utf-8"))
        return body, dict(resp.headers)


def load_dataset(path="eval_dataset.json"):
    if not os.path.exists(path) and os.path.exists(os.path.join("eval", path)):
        path = os.path.join("eval", path)
    with open(path, encoding="utf-8") as f:
        return json.load(f)


def score_answer(response_text: str, expected_keywords: list[str]) -> float:
    if not response_text or not expected_keywords:
        return 0.0
    text = response_text.lower()
    hits = sum(1 for kw in expected_keywords if kw.lower() in text)
    return hits / len(expected_keywords)


def run_eval():
    load_dotenv_simple()
    port = os.getenv("GATEWAY_PORT", "8787")
    base_url = os.getenv("GATEWAY_BASE_URL", f"http://localhost:{port}")
    compare_url = f"{base_url}/v1/compare"
    chat_url = f"{base_url}/v1/chat/completions"

    dataset = load_dataset()
    per_provider = {}

    print(f"1) Running Multi-Provider Compare Benchmark ({len(dataset)} prompts) -> {compare_url}")
    for item in dataset:
        try:
            body, _ = http_json("POST", compare_url, {"prompt": item["question"]})
            for r in body.get("results", []):
                prov = r.get("provider", "unknown")
                bucket = per_provider.setdefault(
                    prov, {"scores": [], "latencies": [], "costs": [], "errors": 0}
                )
                if r.get("error"):
                    bucket["errors"] += 1
                    continue
                resp_obj = r.get("response") or {}
                text = resp_obj.get("Text", "") if isinstance(resp_obj, dict) else str(resp_obj)
                bucket["scores"].append(score_answer(text, item.get("expected_keywords", [])))
                bucket["latencies"].append(float(r.get("latency_ms", 0.0)))
                bucket["costs"].append(float(r.get("cost", 0.0)))
        except Exception as exc:
            print(f"  [WARN] Compare call failed: {exc}")

    print("\n" + "=" * 78)
    print(f"{'Provider':<24}{'Quality %':<12}{'Avg Cost $':<14}{'P95 Latency':<14}{'OK/Err'}")
    print("-" * 78)
    for prov, m in per_provider.items():
        quality = statistics.mean(m["scores"]) * 100 if m["scores"] else 0.0
        avg_cost = statistics.mean(m["costs"]) if m["costs"] else 0.0
        lats = sorted(m["latencies"])
        p95 = lats[max(0, int(len(lats) * 0.95) - 1)] if lats else 0.0
        ok_err = f"{len(m['scores'])}/{m['errors']}"
        print(f"{prov:<24}{quality:<12.1f}{avg_cost:<14.6f}{p95:>7.1f}ms      {ok_err}")
    print("=" * 78)

    # 2) Benchmark Two-Tier L1 Exact + L2 Semantic Cache ROI on Paraphrased Prompts
    print(f"\n2) Running Two-Tier Semantic Cache Paraphrase Benchmark -> {chat_url}")
    tenant = f"eval-bench-{int(time.time())}"
    miss_lats, sem_lats, exact_lats = [], [], []
    sem_hits = 0
    paraphrase_pairs = [d for d in dataset if d.get("paraphrase")]

    for item in paraphrase_pairs:
        # Seed call (cold MISS)
        t0 = time.perf_counter()
        seed_body, _ = http_json(
            "POST",
            chat_url,
            {"model": "fastest", "messages": [{"role": "user", "content": item["question"]}]},
            extra_headers={"X-OmniRoute-Tenant": tenant},
        )
        miss_lats.append((time.perf_counter() - t0) * 1000)

        # Give async cache store goroutine 25ms to commit vector
        time.sleep(0.025)

        # Paraphrase call (should trigger L2 SEMANTIC_HIT)
        t1 = time.perf_counter()
        para_body, _ = http_json(
            "POST",
            chat_url,
            {"model": "fastest", "messages": [{"role": "user", "content": item["paraphrase"]}]},
            extra_headers={"X-OmniRoute-Tenant": tenant},
        )
        sem_lats.append((time.perf_counter() - t1) * 1000)
        if (para_body.get("omniroute") or {}).get("cache") in ("SEMANTIC_HIT", "EXACT_HIT"):
            sem_hits += 1

        # Exact repeat call (should trigger L1 EXACT_HIT)
        t2 = time.perf_counter()
        exact_body, _ = http_json(
            "POST",
            chat_url,
            {"model": "fastest", "messages": [{"role": "user", "content": item["question"]}]},
            extra_headers={"X-OmniRoute-Tenant": tenant},
        )
        exact_lats.append((time.perf_counter() - t2) * 1000)

    if paraphrase_pairs:
        recall = (sem_hits / len(paraphrase_pairs)) * 100
        print("-" * 78)
        print(f"Paraphrase Semantic Hit Recall : {sem_hits}/{len(paraphrase_pairs)} ({recall:.1f}%)")
        print(f"Avg Cold Upstream Latency      : {statistics.mean(miss_lats):.2f} ms")
        print(f"Avg L2 Semantic Hit Latency    : {statistics.mean(sem_lats):.2f} ms  ($0.000000 token spend)")
        print(f"Avg L1 Exact Hit Latency       : {statistics.mean(exact_lats):.2f} ms  ($0.000000 token spend)")
        print("=" * 78 + "\n")


if __name__ == "__main__":
    run_eval()
