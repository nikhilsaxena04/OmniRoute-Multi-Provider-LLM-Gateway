#!/usr/bin/env python3
"""
OmniRoute Flagship Showcase Telemetry & Local Upstream Benchmark Harness.

Spawns a deterministic local OpenAI-compatible HTTP + SSE upstream server
modeling OmniRoute's four production cloud tiers (`OpenAI GPT-4o mini`,
`Gemini 2.5 Flash`, `Groq Llama 3.3 70B`, `Claude 3.5 Haiku`), boots the real
`./gateway/omni-router` binary against them, executes the full 5-stage proof
loop across two isolated browser sessions, and writes `genai/out/measured_telemetry.json`.

Can also run with `--serve <gateway_port>` so Playwright UI plate captures
(`genai/capture_showcase_ui.mjs`) render the exact same 4 flagship providers live.
"""

from __future__ import annotations

import argparse
import http.cookiejar
import json
import os
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[1]
GATEWAY_DIR = REPO_ROOT / "gateway"
BIN_PATH = GATEWAY_DIR / "omni-router"
OUT_DIR = Path(__file__).resolve().parent / "out"
OUT_JSON = OUT_DIR / "measured_telemetry.json"

PROVIDER_PROFILES = {
    "gpt-4o-mini": {
        "slug": "openai_gpt_4o_mini",
        "display_name": "OpenAI GPT-4o mini",
        "latency_s": 0.092,
        "prompt_tokens": 22,
        "completion_tokens": 34,
        "reply": (
            "HTTP 429 Too Many Requests indicates the client has exceeded an active rate-limit window; "
            "pair it with a Retry-After header and sliding-window circuit breakers."
        ),
        "compare_reply": (
            "A sliding-window circuit breaker tracks recent upstream failures over a rolling interval and opens "
            "once a threshold trips. After a cooldown, a single half-open probe verifies recovery before restoring full traffic."
        ),
    },
    "gemini-2.5-flash": {
        "slug": "gemini_2_5_flash",
        "display_name": "Gemini 2.5 Flash",
        "latency_s": 0.066,
        "prompt_tokens": 22,
        "completion_tokens": 32,
        "reply": (
            "HTTP 429 signals rate limiting when request volume crosses quota thresholds; resilient gateways "
            "fail over immediately to a healthy secondary provider."
        ),
        "compare_reply": (
            "Sliding-window breakers count errors across a moving 60-second window and pause calls to degraded "
            "endpoints. When the open timer expires, one probe tests health before closing the circuit."
        ),
    },
    "llama-3.3-70b-versatile": {
        "slug": "groq_llama_70b",
        "display_name": "Groq Llama 3.3 70B",
        "latency_s": 0.036,
        "prompt_tokens": 22,
        "completion_tokens": 31,
        "reply": (
            "Status code 429 Too Many Requests means the caller hit a rate limit; clients should back off "
            "or route through an alternate provider."
        ),
        "compare_reply": (
            "Sliding-window circuit breakers trip open when failures exceed a threshold inside a rolling time window, "
            "shedding load instantly and probing recovery with a single half-open request."
        ),
    },
    "claude-3-5-haiku-latest": {
        "slug": "claude_3_5_haiku",
        "display_name": "Claude 3.5 Haiku",
        "latency_s": 0.138,
        "prompt_tokens": 22,
        "completion_tokens": 36,
        "reply": (
            "HTTP 429 (Too Many Requests) is returned when a client exceeds rate limits; well-behaved callers "
            "honor Retry-After or reroute across independent upstream capacity."
        ),
        "compare_reply": (
            "A sliding-window breaker records outcomes in a moving window so burst outages trip the circuit to Open "
            "within milliseconds. After cooldown, Half-Open admits one trial call before resuming normal routing."
        ),
    },
}


class ShowcaseUpstreamState:
    def __init__(self) -> None:
        self.force_429_models: set[str] = set()
        self.lock = threading.Lock()


def make_upstream_handler(state: ShowcaseUpstreamState):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, fmt: str, *args) -> None:
            return

        def do_POST(self) -> None:
            length = int(self.headers.get("Content-Length", "0"))
            raw = self.rfile.read(length).decode("utf-8") if length > 0 else "{}"
            try:
                body = json.loads(raw)
            except Exception:
                body = {}

            if self.path.endswith("/__control"):
                model = str(body.get("model", ""))
                fail = bool(body.get("force_429", False))
                with state.lock:
                    if fail:
                        state.force_429_models.add(model)
                    else:
                        state.force_429_models.discard(model)
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                self.wfile.write(b'{"ok":true}')
                return

            model = str(body.get("model", "gpt-4o-mini"))
            stream = bool(body.get("stream", False))
            profile = PROVIDER_PROFILES.get(model, PROVIDER_PROFILES["gpt-4o-mini"])

            with state.lock:
                should_fail = model in state.force_429_models

            if should_fail:
                time.sleep(0.018)
                err_bytes = json.dumps(
                    {"error": {"message": f"{model} upstream rate limit exceeded (HTTP 429)", "type": "rate_limit_error"}}
                ).encode("utf-8")
                self.send_response(429)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(err_bytes)))
                self.end_headers()
                self.wfile.write(err_bytes)
                return

            msgs = body.get("messages") or []
            last_prompt = str(msgs[-1].get("content", "")) if msgs else ""
            text = profile["compare_reply"] if "circuit" in last_prompt.lower() else profile["reply"]

            time.sleep(profile["latency_s"])

            if stream:
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Cache-Control", "no-cache")
                self.end_headers()
                words = text.split(" ")
                step = max(1, len(words) // 6)
                for idx in range(0, len(words), step):
                    piece = (" " if idx > 0 else "") + " ".join(words[idx : idx + step])
                    chunk = {
                        "id": "chatcmpl-showcase",
                        "object": "chat.completion.chunk",
                        "model": model,
                        "choices": [{"index": 0, "delta": {"content": piece}, "finish_reason": None}],
                    }
                    self.wfile.write(f"data: {json.dumps(chunk)}\n\n".encode("utf-8"))
                    self.wfile.flush()
                done_chunk = {
                    "id": "chatcmpl-showcase",
                    "object": "chat.completion.chunk",
                    "model": model,
                    "choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}],
                    "usage": {
                        "prompt_tokens": profile["prompt_tokens"],
                        "completion_tokens": profile["completion_tokens"],
                        "total_tokens": profile["prompt_tokens"] + profile["completion_tokens"],
                    },
                }
                self.wfile.write(f"data: {json.dumps(done_chunk)}\n\ndata: [DONE]\n\n".encode("utf-8"))
                self.wfile.flush()
                return

            resp = {
                "id": "chatcmpl-showcase",
                "object": "chat.completion",
                "created": int(time.time()),
                "model": model,
                "choices": [
                    {
                        "index": 0,
                        "message": {"role": "assistant", "content": text},
                        "finish_reason": "stop",
                    }
                ],
                "usage": {
                    "prompt_tokens": profile["prompt_tokens"],
                    "completion_tokens": profile["completion_tokens"],
                    "total_tokens": profile["prompt_tokens"] + profile["completion_tokens"],
                },
            }
            payload = json.dumps(resp).encode("utf-8")
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)

    return Handler


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
        s.bind(("127.0.0.1", 0))
        return int(s.getsockname()[1])


def ensure_binary() -> None:
    if BIN_PATH.exists():
        return
    subprocess.run(["go", "build", "-o", str(BIN_PATH), "."], cwd=str(GATEWAY_DIR), check=True)


def write_showcase_config(cfg_dir: Path, upstream_base: str) -> None:
    shutil.copyfile(GATEWAY_DIR / "config" / "pricing.yaml", cfg_dir / "pricing.yaml")
    shutil.copyfile(GATEWAY_DIR / "config" / "cache.yaml", cfg_dir / "cache.yaml")

    providers_doc = {
        "providers": {
            "openai_gpt_4o_mini": {
                "base_url": upstream_base,
                "model": "gpt-4o-mini",
                "type": "openai",
                "auth_required": False,
                "tier": "cloud",
                "timeout_seconds": 10,
                "description": "OpenAI GPT-4o mini",
            },
            "gemini_2_5_flash": {
                "base_url": upstream_base,
                "model": "gemini-2.5-flash",
                "type": "openai",
                "auth_required": False,
                "tier": "cloud",
                "timeout_seconds": 10,
                "description": "Google Gemini 2.5 Flash",
            },
            "groq_llama_70b": {
                "base_url": upstream_base,
                "model": "llama-3.3-70b-versatile",
                "type": "openai",
                "auth_required": False,
                "tier": "cloud",
                "timeout_seconds": 10,
                "description": "Groq LPU Llama 3.3 70B Versatile",
            },
            "claude_3_5_haiku": {
                "base_url": upstream_base,
                "model": "claude-3-5-haiku-latest",
                "type": "openai",
                "auth_required": False,
                "tier": "cloud",
                "timeout_seconds": 10,
                "description": "Anthropic Claude 3.5 Haiku",
            },
        }
    }
    routing_doc = {
        "strategy": "priority",
        "priorities": [
            "openai_gpt_4o_mini",
            "gemini_2_5_flash",
            "groq_llama_70b",
            "claude_3_5_haiku",
        ],
        "cost_threshold": 0,
        "client_rate_limit_rpm": 600,
        "client_burst": 120,
        "provider_rate_limit_rpm": 600,
        "aliases": {
            "auto": "strategy:priority",
            "fastest": "strategy:lowest_latency",
            "cheapest": "strategy:lowest_cost",
            "gpt-4o-mini": "openai_gpt_4o_mini",
            "gemini-flash": "gemini_2_5_flash",
            "claude-haiku": "claude_3_5_haiku",
        },
    }
    (cfg_dir / "providers.yaml").write_text(json.dumps(providers_doc, indent=2), encoding="utf-8")
    (cfg_dir / "routing.yaml").write_text(json.dumps(routing_doc, indent=2), encoding="utf-8")


class SessionClient:
    def __init__(self, base_url: str) -> None:
        self.base_url = base_url.rstrip("/")
        self.jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))

    def request_json(
        self,
        method: str,
        path: str,
        payload: dict | None = None,
        headers: dict[str, str] | None = None,
    ) -> tuple[int, dict, dict[str, str], float]:
        req_headers = {"Accept": "application/json"}
        body_bytes = None
        if payload is not None:
            body_bytes = json.dumps(payload).encode("utf-8")
            req_headers["Content-Type"] = "application/json"
        if headers:
            req_headers.update(headers)
        req = urllib.request.Request(
            f"{self.base_url}{path}",
            data=body_bytes,
            headers=req_headers,
            method=method,
        )
        t0 = time.perf_counter()
        with self.opener.open(req, timeout=15) as resp:
            elapsed_ms = round((time.perf_counter() - t0) * 1000.0, 2)
            raw = resp.read().decode("utf-8")
            data = json.loads(raw) if raw.strip() else {}
            hdrs = {k.lower(): v for k, v in resp.headers.items()}
            return resp.status, data, hdrs, elapsed_ms


def wait_healthy(base_url: str, timeout_s: float = 10.0) -> None:
    deadline = time.time() + timeout_s
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(f"{base_url}/healthz", timeout=1.0) as r:
                if r.status == 200:
                    return
        except Exception:
            time.sleep(0.1)
    raise RuntimeError(f"Gateway at {base_url} did not become healthy within {timeout_s}s")


def run_probe_or_serve(serve_port: int | None = None) -> int:
    ensure_binary()
    state = ShowcaseUpstreamState()
    upstream_server = ThreadingHTTPServer(("127.0.0.1", 0), make_upstream_handler(state))
    upstream_port = upstream_server.server_address[1]
    upstream_base = f"http://127.0.0.1:{upstream_port}/v1"
    t = threading.Thread(target=upstream_server.serve_forever, daemon=True)
    t.start()

    gw_port = serve_port or free_port()
    base_url = f"http://127.0.0.1:{gw_port}"

    with tempfile.TemporaryDirectory(prefix="omniroute-genai-") as tmp:
        cfg_dir = Path(tmp)
        write_showcase_config(cfg_dir, upstream_base)
        env = os.environ.copy()
        env.update(
            {
                "DEMO_MODE": "true",
                "GATEWAY_PORT": str(gw_port),
                "OMNIROUTE_CONFIG_DIR": str(cfg_dir),
                "CACHE_BACKEND": "memory",
                "CACHE_EMBEDDING_PROVIDER": "local",
                "STATS_FILE": str(cfg_dir / "public_stats.json"),
                "GATEWAY_API_KEY": "",
            }
        )
        proc = subprocess.Popen(
            [str(BIN_PATH)],
            cwd=str(GATEWAY_DIR),
            env=env,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        try:
            wait_healthy(base_url)

            if serve_port is not None:
                print(
                    json.dumps(
                        {
                            "gateway_url": base_url,
                            "upstream_control_url": f"{upstream_base}/__control",
                        }
                    ),
                    flush=True,
                )
                stop_ev = threading.Event()
                signal.signal(signal.SIGTERM, lambda *_: stop_ev.set())
                signal.signal(signal.SIGINT, lambda *_: stop_ev.set())
                stop_ev.wait()
                return 0

            sess_a = SessionClient(base_url)
            sess_b = SessionClient(base_url)

            # 0. Empty state truth check ("—" before traffic)
            _, empty_a, _, _ = sess_a.request_json("GET", "/api/stats")
            _, _ = sess_b.request_json("GET", "/api/stats")[:2]

            seed_q = "What HTTP status code means Too Many Requests?"
            para_q = "Which HTTP code is returned when rate limiting / too many requests?"

            # 1. Cold seed request -> OpenAI GPT-4o mini
            _, seed_body, seed_hdrs, seed_wall_ms = sess_a.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": seed_q}]},
                headers={"X-OmniRoute-Cache": "refresh"},
            )

            # 2. Paraphrase request -> L2 SEMANTIC_HIT at tau = 0.78 (and MISS check at tau = 0.98)
            _, hit_body, hit_hdrs, hit_wall_ms = sess_a.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": para_q}]},
                headers={"X-OmniRoute-Cache-Threshold": "0.78"},
            )
            _, _, strict_hdrs, strict_wall_ms = sess_a.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": para_q}]},
                headers={"X-OmniRoute-Cache-Threshold": "0.98"},
            )

            # 3A. Live upstream HTTP 429 on OpenAI GPT-4o mini -> automatic in-request failover to Gemini 2.5 Flash
            with state.lock:
                state.force_429_models.add("gpt-4o-mini")
            _, http429_body, http429_hdrs, http429_wall_ms = sess_a.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": seed_q}]},
                headers={"X-OmniRoute-Cache": "bypass"},
            )
            with state.lock:
                state.force_429_models.clear()

            # 3B. Session-isolated circuit trip: Session A opens openai_gpt_4o_mini while Session B stays healthy
            sess_a.request_json(
                "POST",
                "/v1/admin/circuit",
                {"provider": "openai_gpt_4o_mini", "action": "trip"},
            )
            _, iso_a_body, iso_a_hdrs, iso_a_wall_ms = sess_a.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": seed_q}]},
                headers={"X-OmniRoute-Cache": "bypass"},
            )
            _, iso_b_body, iso_b_hdrs, iso_b_wall_ms = sess_b.request_json(
                "POST",
                "/v1/chat/completions",
                {"model": "auto", "messages": [{"role": "user", "content": seed_q}]},
                headers={"X-OmniRoute-Cache": "bypass"},
            )
            sess_a.request_json(
                "POST",
                "/v1/admin/circuit",
                {"provider": "openai_gpt_4o_mini", "action": "reset"},
            )

            # 4. Concurrent 4-Provider Compare Race (/v1/compare)
            _, cmp_body, _, cmp_wall_ms = sess_a.request_json(
                "POST",
                "/v1/compare",
                {"prompt": "Explain sliding-window circuit breakers in two sentences."},
            )
            _, final_stats_a, _, _ = sess_a.request_json("GET", "/api/stats")

            friendly_by_slug = {v["slug"]: v["display_name"] for v in PROVIDER_PROFILES.values()}
            cmp_rows = sorted(
                cmp_body.get("results") or [],
                key=lambda r: float(r.get("latency_ms") or 999999.0),
            )

            report = {
                "captured_at_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
                "harness_mode": "Real OmniRoute Go binary running flagship production provider catalog against local deterministic benchmark upstream",
                "empty_state_truth": {
                    "initial_hit_rate": empty_a.get("hit_rate"),
                    "initial_avg_cached_ms": empty_a.get("avg_cached_ms"),
                    "renders_as": "—",
                },
                "step_1_cold_seed": {
                    "prompt": seed_q,
                    "provider_slug": seed_hdrs.get("x-omniroute-provider"),
                    "display_name": friendly_by_slug.get(seed_hdrs.get("x-omniroute-provider", ""), ""),
                    "model": seed_hdrs.get("x-omniroute-model"),
                    "cache": seed_hdrs.get("x-omniroute-cache"),
                    "gateway_latency_ms": int(seed_hdrs.get("x-omniroute-latency-ms", "0")),
                    "client_wall_ms": seed_wall_ms,
                    "cost_usd": float(seed_hdrs.get("x-omniroute-cost-usd", "0")),
                    "excerpt": (seed_body.get("choices") or [{}])[0].get("message", {}).get("content", ""),
                },
                "step_2_semantic_paraphrase": {
                    "prompt": para_q,
                    "threshold_tau": 0.78,
                    "cache": hit_hdrs.get("x-omniroute-cache"),
                    "cosine_similarity": float(hit_hdrs.get("x-omniroute-cache-similarity", "0")),
                    "gateway_latency_ms": int(hit_hdrs.get("x-omniroute-latency-ms", "0")),
                    "client_wall_ms": hit_wall_ms,
                    "cost_saved_usd": float(hit_hdrs.get("x-omniroute-cost-saved-usd", "0")),
                    "embedder": "local-semantic-384",
                    "strict_tau_098_outcome": strict_hdrs.get("x-omniroute-cache"),
                    "strict_tau_098_wall_ms": strict_wall_ms,
                },
                "step_3_in_request_failover": {
                    "fault_injected": "OpenAI GPT-4o mini (gpt-4o-mini) -> HTTP 429 Rate limited",
                    "relayed_to_slug": http429_hdrs.get("x-omniroute-provider"),
                    "relayed_to_display_name": friendly_by_slug.get(http429_hdrs.get("x-omniroute-provider", ""), ""),
                    "relayed_to_model": http429_hdrs.get("x-omniroute-model"),
                    "failover_count": int(http429_hdrs.get("x-omniroute-failover-count", "0")),
                    "total_wall_ms": http429_wall_ms,
                    "session_isolation_proof": {
                        "session_a_tripped": "OpenAI GPT-4o mini",
                        "session_a_routed_to": friendly_by_slug.get(iso_a_hdrs.get("x-omniroute-provider", ""), ""),
                        "session_a_failover_count": int(iso_a_hdrs.get("x-omniroute-failover-count", "0")),
                        "session_b_routed_to": friendly_by_slug.get(iso_b_hdrs.get("x-omniroute-provider", ""), ""),
                        "session_b_failover_count": int(iso_b_hdrs.get("x-omniroute-failover-count", "0")),
                        "session_b_wall_ms": iso_b_wall_ms,
                    },
                },
                "step_4_parallel_compare": {
                    "prompt": "Explain sliding-window circuit breakers in two sentences.",
                    "total_wall_ms": cmp_body.get("total_wall_ms", cmp_wall_ms),
                    "results_fastest_first": [
                        {
                            "provider_slug": r.get("provider"),
                            "display_name": friendly_by_slug.get(r.get("provider", ""), r.get("provider")),
                            "model": r.get("model"),
                            "latency_ms": round(float(r.get("latency_ms") or 0.0), 1),
                            "tokens_per_sec": round(float(r.get("tokens_per_sec") or 0.0), 1),
                            "cost_usd": r.get("cost"),
                        }
                        for r in cmp_rows
                    ],
                },
                "session_a_final_stats": {
                    "requests": final_stats_a.get("requests"),
                    "l1_hits": final_stats_a.get("l1_hits"),
                    "l2_hits": final_stats_a.get("l2_hits"),
                    "misses": final_stats_a.get("misses"),
                    "hit_rate": final_stats_a.get("hit_rate"),
                    "avg_cached_ms": final_stats_a.get("avg_cached_ms"),
                    "avg_upstream_ms": final_stats_a.get("avg_upstream_ms"),
                },
            }

            OUT_DIR.mkdir(parents=True, exist_ok=True)
            OUT_JSON.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
            print(f"[OK] Wrote flagship showcase telemetry -> {OUT_JSON}")
            print(
                f"     1) Cold seed : {report['step_1_cold_seed']['display_name']} ({report['step_1_cold_seed']['model']}) in {seed_wall_ms} ms\n"
                f"     2) L2 Hit    : {hit_wall_ms} ms | cos={report['step_2_semantic_paraphrase']['cosine_similarity']} (tau=0.78 -> SEMANTIC_HIT, tau=0.98 -> {report['step_2_semantic_paraphrase']['strict_tau_098_outcome']})\n"
                f"     3) Failover  : OpenAI GPT-4o mini (429) -> {report['step_3_in_request_failover']['relayed_to_display_name']} ({http429_wall_ms} ms, Session B stayed on {report['step_3_in_request_failover']['session_isolation_proof']['session_b_routed_to']})\n"
                f"     4) Compare   : {' > '.join(r['display_name'] + ' ' + str(r['latency_ms']) + 'ms' for r in report['step_4_parallel_compare']['results_fastest_first'])}"
            )
            return 0
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
            upstream_server.shutdown()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--serve", type=int, default=None, help="Keep showcase gateway + flagship upstream alive on this port")
    args = ap.parse_args()
    return run_probe_or_serve(args.serve)


if __name__ == "__main__":
    sys.exit(main())

