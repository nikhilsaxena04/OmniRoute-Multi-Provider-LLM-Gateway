#!/usr/bin/env python3
"""
Tactile Studio Foley & Minimalist Precision Audio Synthesizer (48 kHz Stereo WAV).
Zero external dependencies. Generates frame-accurate hardware foley cues
(terminal key ticks, base_url lock tone, optical fiber sweep, crystal cosine cache
harmonic ping, mechanical copper solenoid breaker trip, 4-lane staggered race ticks,
and a subtle -28 dBFS room bed) for 30fps Astra product & Blender hardware films.
"""

from __future__ import annotations

import argparse
import json
import math
import random
import struct
import wave
from pathlib import Path

SAMPLE_RATE = 48000

DEFAULT_CUES = [
    {"time": 0.40, "type": "boot_hum", "gain": 0.55},
    {"time": 3.10, "type": "key_tick", "gain": 0.65},
    {"time": 3.24, "type": "key_tick", "gain": 0.55},
    {"time": 3.42, "type": "url_lock", "gain": 0.80},
    {"time": 7.40, "type": "optical_dispatch", "gain": 0.75},
    {"time": 12.60, "type": "optical_dispatch", "gain": 0.65},
    {"time": 12.74, "type": "cosine_ping", "gain": 0.90},
    {"time": 18.40, "type": "breaker_trip", "gain": 0.95},
    {"time": 18.58, "type": "relay_reroute", "gain": 0.85},
    {"time": 24.10, "type": "race_fanout", "gain": 0.75},
    {"time": 24.48, "type": "race_tick", "gain": 0.88, "pitch": 987.77},
    {"time": 24.68, "type": "race_tick", "gain": 0.78, "pitch": 880.00},
    {"time": 24.88, "type": "race_tick", "gain": 0.70, "pitch": 740.00},
    {"time": 25.14, "type": "race_tick", "gain": 0.64, "pitch": 659.25},
    {"time": 29.20, "type": "resolve_chord", "gain": 0.70},
]


def add_stereo(buf_l: list[float], buf_r: list[float], idx: int, val_l: float, val_r: float) -> None:
    if 0 <= idx < len(buf_l):
        buf_l[idx] += val_l
        buf_r[idx] += val_r


def render_cue(buf_l: list[float], buf_r: list[float], cue: dict, rng: random.Random) -> None:
    t0 = float(cue["time"])
    gain = float(cue.get("gain", 0.8))
    kind = cue["type"]
    start = int(t0 * SAMPLE_RATE)

    if kind == "key_tick":
        dur = int(0.028 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            env = math.exp(-t * 170.0)
            sig = (math.sin(2 * math.pi * 1650.0 * t) * 0.55 + rng.uniform(-1, 1) * 0.45) * env * 0.22 * gain
            add_stereo(buf_l, buf_r, start + i, sig * 0.95, sig * 1.05)

    elif kind == "url_lock":
        dur = int(0.24 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            env = math.exp(-t * 16.0)
            sig = (
                math.sin(2 * math.pi * 293.66 * t) * 0.5
                + math.sin(2 * math.pi * 587.33 * t) * 0.35
                + math.sin(2 * math.pi * 1174.66 * t) * math.exp(-t * 42.0) * 0.2
            ) * env * 0.20 * gain
            add_stereo(buf_l, buf_r, start + i, sig, sig)

    elif kind == "optical_dispatch":
        dur = int(0.22 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            freq = 240.0 + 920.0 * (1.0 - math.exp(-t * 18.0))
            env = math.sin(min(1.0, t / 0.015) * math.pi * 0.5) * math.exp(-t * 15.0)
            sig = math.sin(2 * math.pi * freq * t) * env * 0.16 * gain
            pan = min(1.0, t / 0.22)
            add_stereo(buf_l, buf_r, start + i, sig * (1.0 - 0.35 * pan), sig * (0.65 + 0.35 * pan))

    elif kind == "cosine_ping":
        dur = int(0.85 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            attack = min(1.0, t / 0.004)
            sig = (
                math.sin(2 * math.pi * 587.33 * t) * math.exp(-t * 5.2) * 0.52
                + math.sin(2 * math.pi * 880.00 * t) * math.exp(-t * 6.8) * 0.34
                + math.sin(2 * math.pi * 1479.98 * t) * math.exp(-t * 11.5) * 0.20
            ) * attack * 0.24 * gain
            add_stereo(buf_l, buf_r, start + i, sig * 0.96, sig * 1.04)

    elif kind == "breaker_trip":
        dur = int(0.36 * SAMPLE_RATE)
        lp = 0.0
        for i in range(dur):
            t = i / SAMPLE_RATE
            noise = rng.uniform(-1.0, 1.0)
            lp = lp * 0.72 + noise * 0.28
            clack = lp * math.exp(-t * 95.0) * 0.55
            thump_freq = 118.0 * math.exp(-t * 11.0) + 42.0
            thump = math.sin(2 * math.pi * thump_freq * t) * math.exp(-t * 14.0) * 0.60
            warn = math.sin(2 * math.pi * 196.0 * t) * math.exp(-t * 9.0) * 0.22
            sig = (clack + thump + warn) * 0.30 * gain
            add_stereo(buf_l, buf_r, start + i, sig * 1.06, sig * 0.92)

    elif kind == "relay_reroute":
        dur = int(0.32 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            click = rng.uniform(-1, 1) * math.exp(-t * 180.0) * 0.35
            lock = (
                math.sin(2 * math.pi * 440.0 * t) * 0.55
                + math.sin(2 * math.pi * 659.25 * t) * 0.45
            ) * math.exp(-t * 10.5)
            sig = (click + lock) * 0.22 * gain
            add_stereo(buf_l, buf_r, start + i, sig * 0.90, sig * 1.08)

    elif kind in ("race_fanout", "boot_hum"):
        dur = int(0.55 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            env = math.sin(math.pi * min(1.0, t / 0.55))
            sig = (
                math.sin(2 * math.pi * 146.83 * t) * 0.55
                + math.sin(2 * math.pi * 220.00 * t) * 0.35
            ) * env * 0.13 * gain
            add_stereo(buf_l, buf_r, start + i, sig, sig)

    elif kind == "race_tick":
        pitch = float(cue.get("pitch", 880.0))
        dur = int(0.18 * SAMPLE_RATE)
        for i in range(dur):
            t = i / SAMPLE_RATE
            sig = math.sin(2 * math.pi * pitch * t) * math.exp(-t * 26.0) * 0.20 * gain
            add_stereo(buf_l, buf_r, start + i, sig, sig)

    elif kind == "resolve_chord":
        dur = int(2.6 * SAMPLE_RATE)
        freqs = (146.83, 220.0, 293.66, 440.0)
        for i in range(dur):
            t = i / SAMPLE_RATE
            attack = min(1.0, t / 0.18)
            decay = math.exp(-t * 1.35)
            s_l = sum(math.sin(2 * math.pi * (f * 0.999) * t) for f in freqs) * 0.25
            s_r = sum(math.sin(2 * math.pi * (f * 1.001) * t) for f in freqs) * 0.25
            amp = attack * decay * 0.16 * gain
            add_stereo(buf_l, buf_r, start + i, s_l * amp, s_r * amp)


def synthesize(duration_s: float, cues: list[dict], out_wav: Path) -> None:
    n = int(duration_s * SAMPLE_RATE)
    buf_l = [0.0] * n
    buf_r = [0.0] * n
    rng = random.Random(429078)

    for i in range(n):
        t = i / SAMPLE_RATE
        fade_in = min(1.0, t / 1.2)
        fade_out = min(1.0, max(0.0, (duration_s - t) / 1.6))
        breath = 0.82 + 0.18 * math.sin(2 * math.pi * 0.14 * t)
        bed = (
            math.sin(2 * math.pi * 73.42 * t) * 0.55
            + math.sin(2 * math.pi * 110.00 * t) * 0.30
            + math.sin(2 * math.pi * 146.83 * t + 0.4) * 0.15
        ) * 0.032 * breath * fade_in * fade_out
        buf_l[i] = bed
        buf_r[i] = bed * 0.98

    for cue in cues:
        render_cue(buf_l, buf_r, cue, rng)

    out_wav.parent.mkdir(parents=True, exist_ok=True)
    frames = bytearray(n * 4)
    for i in range(n):
        l_val = math.tanh(buf_l[i] * 1.15) * 0.88
        r_val = math.tanh(buf_r[i] * 1.15) * 0.88
        struct.pack_into(
            "<hh",
            frames,
            i * 4,
            int(max(-32767, min(32767, l_val * 32767))),
            int(max(-32767, min(32767, r_val * 32767))),
        )

    with wave.open(str(out_wav), "wb") as wf:
        wf.setnchannels(2)
        wf.setsampwidth(2)
        wf.setframerate(SAMPLE_RATE)
        wf.writeframes(frames)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--duration", type=float, default=34.0)
    ap.add_argument("--cues", type=str, default="")
    ap.add_argument(
        "--out",
        type=str,
        default=str(Path(__file__).resolve().parent / "out" / "soundtrack.wav"),
    )
    args = ap.parse_args()
    cues = json.loads(Path(args.cues).read_text(encoding="utf-8")) if args.cues else DEFAULT_CUES
    out_path = Path(args.out)
    synthesize(args.duration, cues, out_path)
    print(f"[OK] Synthesized 48kHz stereo soundtrack ({args.duration:.1f}s) -> {out_path}")


if __name__ == "__main__":
    main()

