# OmniRoute GenAI Motion & 3D Production Kit (`genai/`)

Self-contained motion-graphics, 3D hardware visualization, and deterministic 30fps video production harness for **OmniRoute**, built for long-horizon **GPT-6.3 Astra** persistence runs (`5–8 minutes`).

Instead of relying on generic neon sci-fi graphics or obscure free-proxy slugs, this kit runs the **real `./gateway/omni-router` Go binary** against a deterministic local benchmark upstream configured with OmniRoute's four flagship production models:
- **OpenAI GPT-4o mini** (`gpt-4o-mini`)
- **Gemini 2.5 Flash** (`gemini-2.5-flash`)
- **Groq Llama 3.3 70B** (`llama-3.3-70b-versatile`)
- **Claude 3.5 Haiku** (`claude-3-5-haiku-latest`)

All generated renders, WAV audio, and retina plates write to `genai/out/` (gitignored).

---

## 1. Files in `genai/`

| File | Purpose |
| :--- | :--- |
| `design_tokens.json` | Exact synced Obsidian & Archival Daylight hex tokens, `#omnirouteLogoMark` SVG geometry, sentence-case typography rules, font paths (`scripts/deck/fonts/`), and flagship provider roster. |
| `probe_showcase_telemetry.py` | Boots `./gateway/omni-router` against a deterministic local 4-provider benchmark server, runs the 5-stage proof loop (empty `—` state → cold seed → `cos = 0.9083` L2 semantic hit at `τ = 0.78` → `HTTP 429` in-request failover + session isolation → 4-model `/v1/compare` race), and writes `genai/out/measured_telemetry.json`. |
| `capture_showcase_ui.mjs` | Uses Playwright (`genai/playwright_browser.mjs`) to capture 9 ultra-high-res `3x` retina (`4320×2700` desktop + `1170×2532` mobile) Obsidian & Daylight UI plates (`genai/out/plates/*.png`) showing the 4 flagship models live in OmniRoute. |
| `playwright_browser.mjs` | Reusable zero-friction Chromium launcher (`launchChromium()`) that resolves Playwright from `scripts/shots/node_modules` and auto-discovers cached `~/.cache/ms-playwright/chromium-*` or system Chrome/Chromium/Brave binaries. |
| `synth_soundtrack.py` | Pure-Python `48 kHz` 16-bit stereo tactile hardware foley & minimal studio sound generator (`genai/out/soundtrack.wav`). |
| `blender_gpu_harness.py` | Blender 4.x Cycles + **AgX** + persistent-data + GPU compute auto-detector (`OPTIX → CUDA → HIP → ONEAPI → METAL → CPU`), CNC anodized-aluminum/slate/aramid/optical-glass PBR materials, recessed clearcoat OLED texture mapper, keyframe preview renderer, and `ffmpeg` 30fps MP4 masterer. |

---

## 2. Prerequisites & Installation

### Build 1 — 34s Real-Product Launch Film (WebGL2 / Three.js + Playwright Frame Stepper + FFmpeg)
- **Already installed in this workspace:** `go`, `node`, `python3`, `ffmpeg`, self-hosted fonts (`scripts/deck/fonts/`), and Playwright + Chromium (`scripts/shots/node_modules`).
- If running on a fresh machine without `scripts/shots/node_modules`:
  ```bash
  (cd scripts/shots && npm install && npx playwright install chromium)
  ```

### Build 2 — 32s Raytraced Physical Hardware + OLED Film (Blender 4.x Cycles + GPU + FFmpeg)
- **Fedora Linux:**
  ```bash
  sudo dnf install -y blender ffmpeg
  ```
- **Ubuntu / Debian:**
  ```bash
  sudo snap install blender --classic && sudo apt-get install -y ffmpeg
  ```
- **Dedicated GPU Pro-Tip (NVIDIA RTX / AMD / Intel Arc):** Prefer the official portable Blender 4.3+ tarball from `https://www.blender.org/download/` so precompiled **OptiX / CUDA / HIP / oneAPI** GPU raytracing kernels are enabled automatically by `blender_gpu_harness.py`.

### One-Command Asset & Telemetry Prep (Optional — Astra also runs this automatically)
```bash
python3 genai/probe_showcase_telemetry.py && node genai/capture_showcase_ui.mjs && python3 genai/synth_soundtrack.py --duration 34
```

---

## 3. Final Master Prompt 1 — 34-Second Cinema Product Launch Film (`30fps`, Zero Blender Needed)

Paste directly into **GPT-6.3 Astra** (5–8 min persistence mode):

```text
You have a full 5–8 minute persistence budget. Build, visually self-critique, and render a commercial-grade 34-second (1,020 frames @ 30fps, 1920x1080, 2x supersampled) product launch film for OmniRoute at `genai/out/omniroute_launch_film_1080p30.mp4`. Keep all generated code and outputs inside `genai/out/` so `git status` stays completely clean.

### 1. Ground Truth & Flagship Showcase Preparation (Run First)
1. Read `genai/design_tokens.json`, `docs/UI_REVAMP.md`, and `gateway/ui/styles.css`.
2. Execute:
   - `python3 genai/probe_showcase_telemetry.py`
   - `node genai/capture_showcase_ui.mjs`
3. Read `genai/out/measured_telemetry.json` and inspect the 9 captured 3x-retina (4320x2700 desktop / 1170x2532 mobile) UI plates in `genai/out/plates/` (`01_hero_dark.png`, `01_hero_light.png`, `02_empty_truth_dark.png`, `03_semantic_hit_dark.png`, `04_cache_analytics_dark.png`, `05_compare_race_dark.png`, `05_compare_race_light.png`, `06_providers_outage_dark.png`, `07_mobile_hero_dark.png`).
4. Every provider name, model ID, latency, cosine similarity, and failover count shown in the film MUST come from `genai/out/measured_telemetry.json` using the clean flagship roster (`OpenAI GPT-4o mini` / `gpt-4o-mini`, `Gemini 2.5 Flash` / `gemini-2.5-flash`, `Groq Llama 3.3 70B` / `llama-3.3-70b-versatile`, `Claude 3.5 Haiku` / `claude-3-5-haiku-latest`). Never show obscure free-proxy names or invented metrics.

### 2. Visual & Rendering Engine (Linear / Vercel / Resend Launch Quality)
Build an offline deterministic frame-stepped Three.js (WebGL2) + crisp SVG/DOM typography compositor under `genai/out/launch_scene/` driven by Playwright (`import { launchChromium } from "../../playwright_browser.mjs"`) via `await page.evaluate((f) => window.__setFrame(f, 30), frame)` for `frame = 0..1019`:
- **Exact Aesthetic:** Lock strictly to `genai/design_tokens.json` — Obsidian (`#07080A` void, `#0C0E13` matte chassis, `#12151C` surface-2, `#222631` 1px crisp borders, `#F4F5F7` ink, `#E85325` vermilion, `#22C55E` emerald) + Archival Daylight (`#F5F2EA`, `#FFFFFF`, `#DAD4C7`, `#141518`, `#D94E1F`, `#15803D`). Load the local fonts from `scripts/deck/fonts/` (`Space Grotesk`, `Inter`, `JetBrains Mono`).
- **Strict Anti-Slop Rules:** Sentence case everywhere (never screaming ALL-CAPS HUD headers). Zero purple/indigo gradients, zero sci-fi brains, zero matrix rain, zero emojis, zero cheap particle clutter.
- **Tactile 3D Stagecraft:** Mount the real `4320x2700` 3x-retina plates from `genai/out/plates/` onto beveled 3D dark-glass & anodized-metal display slabs in Three.js with studio area-light sheen (`PMREMGenerator` + `ACESFilmicToneMapping`), subtle dark floor reflection, smooth cubic-bezier 50mm cinema camera dolly/tilt transitions, and clean focus pulls.

### 3. Frame-Accurate 34-Second (1,020-Frame @ 30fps) Storyboard
- **0.0s–5.0s (Frames 0–150) — Brand & One-Line Swap:** Draw the exact `#omnirouteLogoMark` vector paths from `genai/design_tokens.json` (vermilion top curve + ivory bottom curve converging into the emerald node). Reveal `"Built to route past outages."` and animate the 1-line SDK diff (`api.openai.com/v1` struck through -> `omniroute.cohire.works/v1`), sliding smoothly into `02_empty_truth_dark.png` where empty KPIs display honest `"—"` dashes before traffic.
- **5.0s–12.5s (Frames 150–375) — Cold Seed -> Angular Cosine L2 Hit:** Track `"What HTTP status code means Too Many Requests?"` hitting `OpenAI GPT-4o mini` (measured cold latency from `measured_telemetry.json`), followed immediately by the paraphrase `"Which HTTP code is returned when rate limiting / too many requests?"`. Render a crisp, mathematically accurate **angular wedge from `(0,0)`** (`cos(u, v) >= τ`) showing measured `cos = 0.9083` landing inside `τ = 0.78` (`SEMANTIC_HIT`, sub-ms replay via `local-semantic-384`, `$0.00` upstream spend) vs narrowing the wedge to `τ = 0.98` (`MISS`), locking into `03_semantic_hit_dark.png`.
- **12.5s–20.5s (Frames 375–615) — Automatic `429` Failover & Session Isolation:** Inject `HTTP 429 Rate limited` on `OpenAI GPT-4o mini` (`gpt-4o-mini`). Animate the curved vermilion routing trace tripping `Open` and seamlessly relaying in-request to `Gemini 2.5 Flash` (`200 OK`, `failover_count = 1`), while a secondary floating glass card (`Session B · X-OmniRoute-Session`) stays `Closed` and unaffected on `OpenAI GPT-4o mini`.
- **20.5s–28.5s (Frames 615–855) — 4-Model Parallel `/v1/compare` Race & Daylight Parity:** Kinetic 4-lane comparison bars driven by the exact `step_4_parallel_compare` timings (`Groq Llama 3.3 70B` -> `Gemini 2.5 Flash` -> `OpenAI GPT-4o mini` -> `Claude 3.5 Haiku`), followed by a razor-sharp diagonal light sweep morphing `05_compare_race_dark.png` into `05_compare_race_light.png` alongside the tilted `07_mobile_hero_dark.png` phone frame.
- **28.5s–34.0s (Frames 855–1020) — Architectural Close:** Clean pull-back showing `Single Go binary · OpenAI-compatible wire · L1/L2 semantic cache · Sliding-window circuits` with `#omnirouteLogoMark` and `omniroute.cohire.works`.

### 4. Mandatory Multimodal Self-Critique Pass & Final MP4 Master
1. Render 7 preview stills (`frames 75, 220, 330, 490, 700, 810, 960`) to `genai/out/launch_scene/previews/` and **visually inspect every PNG yourself**. Fix any clipped text, overlapping badges, muddy exposure, or awkward framing, and re-verify.
2. Write a frame-accurate audio cues JSON matching your exact cut frames and run `python3 genai/synth_soundtrack.py --duration 34 --cues genai/out/launch_scene/cues.json --out genai/out/soundtrack.wav`.
3. Render all 1,020 PNG frames and mux via `ffmpeg` (`-framerate 30 -c:v libx264 -preset slow -crf 15 -pix_fmt yuv420p -c:a aac -b:a 192k -movflags +faststart`) into `genai/out/omniroute_launch_film_1080p30.mp4`. Verify streams with `ffprobe` and confirm `git status` is clean.
```

---

## 4. Final Master Prompt 2 — 32-Second Raytraced Physical Hardware & OLED Film (Blender 4.x Cycles + GPU)

Paste directly into **GPT-6.3 Astra** on a machine with `blender` + GPU (and `ffmpeg`):

```text
You have a full 5–8 minute persistence budget. Build, visually self-critique, and render a photorealistic 32-second (960 frames @ 30fps, 1920x1080) Blender 4.x Cycles raytraced industrial-hardware + live-OLED product film for OmniRoute at `genai/out/omniroute_hardware_cycles_1080p30.mp4`. Keep all generated scripts, frames, and media inside `genai/out/` so `git status` stays clean.

### 1. Ground Truth & Harness Setup (Run First)
1. Execute:
   - `python3 genai/probe_showcase_telemetry.py`
   - `node genai/capture_showcase_ui.mjs`
2. Import `genai/blender_gpu_harness.py` (`configure_cycles_gpu_and_color`, `build_omniroute_materials`, `make_oled_screen_material`, `load_showcase_data`, `render_preview_keyframes`, `render_full_and_mux_mp4`).
3. Read `genai/design_tokens.json` and `genai/out/measured_telemetry.json`. Every engraved bay label and OLED metric MUST use the four flagship showcase models (`OpenAI GPT-4o mini` / `gpt-4o-mini`, `Gemini 2.5 Flash` / `gemini-2.5-flash`, `Groq Llama 3.3 70B` / `llama-3.3-70b-versatile`, `Claude 3.5 Haiku` / `claude-3-5-haiku-latest`) and their real measured numbers from `measured_telemetry.json`.

### 2. Industrial Design Direction (Teenage Engineering × Apple CNC Optical Switchboard)
Author a procedural Blender Python builder (`genai/out/build_hardware_film.py`) constructing a tactile physical tabletop switchboard resting on dark sealed architectural slate (`#07080A`), lit by 3 large soft overhead studio area lights + subtle warm vermilion rim light:
- **CNC Chassis:** Beveled anodized-obsidian machined aluminum deck (`#0C0E13`) with chamfered edges, recessed M2 hex socket screws, precision cooling fins, and the extruded `#omnirouteLogoMark` inlay badge from `design_tokens.json`.
- **Module A — Braided Aramid Ingress Bus:** Woven vermilion (`#E85325`) fiber-optic cables (`aramid_cable` PBR material) hanging in natural catenary curves into an optical transceiver port (`POST /v1/chat/completions`).
- **Module B — Refractive Optical Cosine Wedge (IOR 1.52 Glass):** Machine a real physical optical glass **angular wedge prism** mounted on a calibrated brass/steel vernier ring marked `τ = 0.78`. Do NOT use a generic glowing sci-fi sphere: cosine similarity is an angle. When the paraphrase laser pulse enters at the measured angle (`cos = 0.9083`), internally reflect a sharp emerald (`#22C55E`) optical beam straight back to caller (`0.6 ms` measured L2 hit) with real Cycles glass dispersion/caustics on the dark aluminum bezel.
- **Module C — 4 Physical Sliding-Window Relay Bays + Flush Clearcoat OLED Display:** Four machined mechanical copper/steel relay switches engraved in clean sentence-case + mono (`OpenAI GPT-4o mini`, `Gemini 2.5 Flash`, `Groq Llama 3.3 70B`, `Claude 3.5 Haiku`) next to a recessed widescreen glass OLED display using `make_oled_screen_material` mapped with `genai/out/plates/03_semantic_hit_dark.png` (switching smoothly to `05_compare_race_dark.png` in Act 4).

### 3. 32-Second (960-Frame @ 30fps) 85mm Macro Camera Choreography
Animate an `85mm` cinema macro camera (`f/2.4` physical Depth-of-Field tracking a smooth Bezier-interpolated focus Empty, `motion_blur_shutter = 0.45`):
- **Frames 1–180 (0–6s) — Cold Ingress:** Low macro dolly gliding along the braided vermilion fiber cable into the CNC chassis as the first optical pulse routes cleanly through the `OpenAI GPT-4o mini` relay bay.
- **Frames 181–420 (6–14s) — Optical Cosine Wedge Hit:** Smooth rack-focus onto the central **IOR 1.52 Glass Angular Wedge** (`τ = 0.78`). The paraphrase beam enters inside the wedge angle (`cos = 0.9083`), flashes emerald internal reflection, and illuminates the adjacent recessed OLED (`03_semantic_hit_dark.png`) without touching the upstream relay bank.
- **Frames 421–690 (14–23s) — Mechanical `429` Trip & Instant Failover:** `OpenAI GPT-4o mini` relay lever physically snaps `OPEN` (`HTTP 429`) with a warm crimson LED bounce across neighboring brushed aluminum; in the same continuous camera tracking move, the incoming optical pulse diverts down the curved optical channel into `Gemini 2.5 Flash` (`200 OK`, emerald beacon) while the isolated secondary lane indicator (`Session B`) remains green `Closed`.
- **Frames 691–960 (23–32s) — 4-Lane Parallel Compare & Hero Reveal:** Camera cranes upward and pulls focus onto all 4 relay filaments firing concurrently (`Groq Llama 3.3 70B` finishing first, followed by `Gemini 2.5 Flash`, `OpenAI GPT-4o mini`, `Claude 3.5 Haiku`) while the flush clearcoat OLED displays `05_compare_race_dark.png`, ending on the machined `#omnirouteLogoMark` and `omniroute.cohire.works` etching.

### 4. Mandatory Two-Pass Visual Verification & FFmpeg Master
1. Run `blender -b -P genai/out/build_hardware_film.py -- --mode preview` rendering 6 keyframes (`frames 45, 240, 360, 540, 760, 910`) at 48 adaptive samples to `genai/out/previews/`.
2. **Open and visually inspect all 6 rendered PNGs yourself.** Check for out-of-focus hero details, crushed blacks, blown-out emissive highlights, flipped/stretched OLED UVs, or intersecting meshes. Refine camera focus targets, lighting, and materials until all 6 keyframes look like real macro studio photography.
3. Generate frame-synced 48 kHz audio cues matching your exact keyframe timestamps via `python3 genai/synth_soundtrack.py --duration 32 --cues genai/out/hardware_cues.json --out genai/out/soundtrack.wav`.
4. Run `--mode full` (tuning adaptive samples `64–96` to your detected GPU backend so all 960 frames complete comfortably inside budget) and master to `genai/out/omniroute_hardware_cycles_1080p30.mp4` via `render_full_and_mux_mp4`. Verify video/audio streams with `ffprobe` and confirm `git status` is clean.
```
