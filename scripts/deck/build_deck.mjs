import { chromium } from "../shots/node_modules/playwright/index.mjs";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const config = JSON.parse(fs.readFileSync(path.join(__dirname, "config.json"), "utf8"));
const pngDir = path.join(__dirname, "assets", "png");
const outPdf = path.join(repoRoot, "docs", "omniroute-case-study.pdf");
const uiPdf = path.join(repoRoot, "gateway", "ui", "omniroute-case-study.pdf");
const slidesDir = path.join(repoRoot, "docs", "slides");
const fontsCss = fs.readFileSync(path.join(__dirname, "fonts.css"), "utf8");

function esc(str) {
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function shortUrl(url) {
  return String(url).replace(/^https?:\/\//, "").replace(/\/$/, "");
}

function dataUri(relName) {
  const filePath = path.join(pngDir, `${relName}.png`);
  const buf = fs.readFileSync(filePath);
  return `data:image/png;base64,${buf.toString("base64")}`;
}

function inlineFontsCss() {
  return fontsCss.replace(/url\('\.\/fonts\/([^']+)'\)\s*format\('([^']+)'\)/g, (_m, fname, fmt) => {
    const fpath = path.join(__dirname, "fonts", fname);
    const b64 = fs.readFileSync(fpath).toString("base64");
    const mime = fmt === "truetype" ? "font/ttf" : "font/woff2";
    return `url('data:${mime};base64,${b64}') format('${fmt}')`;
  });
}

const imgs = {
  bg01: dataUri("bg_01"),
  bg02: dataUri("bg_02"),
  bg03: dataUri("bg_03"),
  bg04: dataUri("bg_04"),
  bg05: dataUri("bg_05"),
  bg06: dataUri("bg_06"),
  bg07: dataUri("bg_07"),
  bg08: dataUri("bg_08"),
  heroFullbleed3x: dataUri("hero_fullbleed_3x"),
  beforeConsole: dataUri("before_console"),
  cropBefore42ms: dataUri("crop_before_42ms"),
  emptyDark: dataUri("empty_dark"),
  emptyLight: dataUri("empty_light"),
  cropEmptyKpis: dataUri("crop_empty_kpis"),
  playgroundDark: dataUri("playground_dark"),
  compareDark: dataUri("compare_dark"),
  failoverDark: dataUri("failover_dark"),
  cacheDark: dataUri("cache_dark"),
  cropEmbedderLocal: dataUri("crop_embedder_local"),
  providersDark: dataUri("providers_dark"),
  connectDark: dataUri("connect_dark"),
  cropConnectProbe: dataUri("crop_connect_probe"),
};

const LOGO_SVG = `<svg width="28" height="28" viewBox="0 0 32 32" fill="none" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
  <rect x="1" y="1" width="30" height="30" rx="8" fill="#0f1116" stroke="rgba(255,255,255,0.16)"/>
  <path d="M8 10.5H13.5C15.5 10.5 16.5 16 18.5 16H24" stroke="#E85325" stroke-width="2.2" stroke-linecap="round"/>
  <path d="M8 21.5H13.5C15.5 21.5 16.5 16 18.5 16H24" stroke="#F4F4F6" stroke-width="2.2" stroke-linecap="round"/>
  <circle cx="24" cy="16" r="2.3" fill="#22C55E"/>
</svg>`;

function rail(num) {
  return `
    <header class="rail">
      <div class="rail-brand">
        ${LOGO_SVG}
        <span>OmniRoute</span>
      </div>
      <div class="rail-index">${String(num).padStart(2, "0")} / 08</div>
    </header>
  `;
}

function buildHtml(isOg = false) {
  const embeddedFonts = inlineFontsCss();
  const slidesHtml = `
    <!-- SLIDE 01: COVER -->
    <section class="slide slide-01" id="slide-01">
      <img class="s1-fullbleed-bg" src="${imgs.heroFullbleed3x}" alt="OmniRoute live routing-trace hero over atmospheric light streaks" />
      <div class="s1-left-scrim" aria-hidden="true"></div>
      ${rail(1)}
      <div class="s1-grid">
        <div class="s1-left">
          <div class="eyebrow vermilion">OMNIROUTE · LIVE LLM GATEWAY</div>
          <h1 class="h1-s1">
            <span class="nowrap">Built to route</span><br>
            <span class="dim nowrap">past outages.</span>
          </h1>
          <p class="body-lg s1-sub">One OpenAI-compatible endpoint. Failover, semantic caching, and multi-provider compare in one Go binary.</p>
          <div class="s1-meta">
            <a class="url-pill" href="${esc(config.liveUrl)}">
              <span class="dot-ok"></span>
              <span class="mono">${esc(shortUrl(config.liveUrl))}</span>
            </a>
            <span class="stat-chip mono">4/4 providers</span>
            <span class="stat-chip mono">&lt;0.3 ms embedder</span>
          </div>
        </div>
      </div>
    </section>

    ${isOg ? "" : `
    <!-- SLIDE 02: PROBLEM -->
    <section class="slide slide-02" id="slide-02" style="background-image:url('${imgs.bg02}')">
      ${rail(2)}
      <div class="grid s2-grid">
        <div class="s2-left">
          <div class="eyebrow">02 / PROBLEM</div>
          <h1 class="h1-lg">Demo LLM dashboards<br><span class="dim">lie to visitors.</span></h1>
          <p class="body-lg s2-sub">My first console printed <span class="mono chip-verm">42ms · 96ms · 185ms</span> beside providers with zero traffic—and global reset controls let one visitor break state for everyone else.</p>
          <div class="s2-bullets">
            <div class="fact-row"><span class="mono-tag">01</span><span>Fabricated latencies shown at <strong>0 calls</strong> destroy credibility.</span></div>
            <div class="fact-row"><span class="mono-tag">02</span><span>Global circuit trips leaked across concurrent visitors.</span></div>
          </div>
          <div class="decision-line">Decision: never render synthetic telemetry before real calls arrive.</div>
        </div>
        <div class="s2-right">
          <div class="shot-frame bleed-r">
            <img class="shot-img" src="${imgs.beforeConsole}" alt="Pre-revamp console showing 0.0% hit rate and static 42ms latency" />
          </div>
          <div class="callout s2-c1">
            <svg class="callout-pin s2-pin1" viewBox="0 0 80 318" fill="none"><path d="M40 316 L40 6" stroke="rgba(255,255,255,0.42)" stroke-width="1.5"/><circle cx="40" cy="6" r="4" fill="#f4f4f6"/></svg>
            <div class="callout-card s2-card-clean">
              <img src="${imgs.cropBefore42ms}" alt="42ms 96ms 185ms static rows" />
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- SLIDE 03: INSIGHT -->
    <section class="slide slide-03" id="slide-03" style="background-image:url('${imgs.bg03}')">
      ${rail(3)}
      <div class="grid s3-grid">
        <div class="s3-left">
          <div class="eyebrow vermilion">03 / THE TRUTH RULE</div>
          <h1 class="h1-lg">No traffic.<br><span class="dim">No numbers.</span></h1>
          <p class="body-lg s3-sub">Every metric renders from live backend session stats—or shows <span class="mono white">&ldquo;&mdash;&rdquo;</span> until real traffic runs. Obsidian and Daylight come from one shared token set.</p>
          <div class="s3-theme-legend">
            <span class="stat-chip mono">Left · Obsidian #07080a</span>
            <span class="stat-chip mono">Right · Daylight #f5f2ea</span>
          </div>
          <div class="decision-line">Decision: show a dash, not a guess.</div>
        </div>
        <div class="s3-right">
          <div class="shot-frame bleed-rb split-frame">
            <img class="shot-img split-dark" src="${imgs.emptyDark}" alt="Empty session state in Obsidian theme" />
            <img class="split-light" src="${imgs.emptyLight}" alt="Empty session state in Daylight theme" />
            <svg class="split-seam" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
              <line x1="56" y1="0" x2="42" y2="100" stroke="rgba(255,255,255,0.55)" stroke-width="2" vector-effect="non-scaling-stroke" />
            </svg>
          </div>
          <div class="callout s3-callout">
            <svg class="callout-pin s3-pin" viewBox="0 0 80 224" fill="none"><path d="M40 222 L40 4" stroke="rgba(255,255,255,0.44)" stroke-width="1.5"/><circle cx="40" cy="4" r="4" fill="#22c55e"/></svg>
            <div class="callout-card s3-card-clean">
              <img src="${imgs.cropEmptyKpis}" alt="Hit rate dash, L1/L2 dash, Saved dash" />
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- SLIDE 04: PRODUCT IN 10 SECONDS -->
    <section class="slide slide-04" id="slide-04" style="background-image:url('${imgs.bg04}')">
      ${rail(4)}
      <div class="s4-head">
        <div>
          <div class="eyebrow">04 / WALKTHROUGH</div>
          <h1 class="h1-lg">Four steps prove<br><span class="dim">the whole loop.</span></h1>
        </div>
        <p class="body-lg s4-sub">The 30s guided demo finishes live in <span class="vermilion-inline">~6.4 seconds</span> without an API key.</p>
      </div>

      <div class="timeline-row">
        <div class="t-step">
          <span class="t-num mono">01</span>
          <div>
            <div class="t-title">Cold miss</div>
            <div class="t-desc">First prompt routes upstream and logs real ms + cost.</div>
          </div>
        </div>
        <div class="t-arrow">&rarr;</div>
        <div class="t-step">
          <span class="t-num mono">02</span>
          <div>
            <div class="t-title">Semantic hit</div>
            <div class="t-desc">Paraphrase matches locally via 384-dim cosine vector.</div>
          </div>
        </div>
        <div class="t-arrow">&rarr;</div>
        <div class="t-step">
          <span class="t-num mono">03</span>
          <div>
            <div class="t-title">Session outage</div>
            <div class="t-desc">Trip primary provider; next request fails over cleanly.</div>
          </div>
        </div>
        <div class="t-arrow">&rarr;</div>
        <div class="t-step">
          <span class="t-num mono">04</span>
          <div>
            <div class="t-title">Parallel compare</div>
            <div class="t-desc">Race all active models side by side for TTFT &amp; cost.</div>
          </div>
        </div>
      </div>

      <div class="s4-visuals">
        <div class="s4-shot-col">
          <div class="shot-frame s4-frame">
            <img class="shot-img" src="${imgs.playgroundDark}" alt="Playground L2 semantic hit" />
          </div>
        </div>
        <div class="s4-shot-col">
          <div class="shot-frame s4-frame">
            <img class="shot-img" src="${imgs.compareDark}" alt="Compare parallel provider race" />
          </div>
        </div>
      </div>
    </section>

    <!-- SLIDE 05: UNDER THE HOOD -->
    <section class="slide slide-05" id="slide-05" style="background-image:url('${imgs.bg05}')">
      ${rail(5)}
      <div class="s5-top">
        <div>
          <div class="eyebrow vermilion">05 / UNDER THE HOOD</div>
          <h1 class="h1-md">Failover and cache<br><span class="dim">in one Go binary.</span></h1>
        </div>
        <div class="s5-chips">
          <span class="stat-chip mono nowrap">384-dim vectors</span>
          <span class="stat-chip mono nowrap">&lt;0.3 ms local embed</span>
        </div>
      </div>

      <div class="bento-grid">
        <div class="bento-left">
          <div class="shot-frame bento-frame">
            <img class="shot-img" src="${imgs.failoverDark}" alt="Automatic in-request failover trace" />
          </div>
        </div>

        <div class="bento-right">
          <div class="shot-frame bento-frame">
            <img class="shot-img" src="${imgs.cacheDark}" alt="Angular cosine similarity wedge cos(u,v) >= tau (0.78)" />
          </div>
          <div class="shot-frame bento-frame">
            <img class="shot-img" src="${imgs.cropEmbedderLocal}" alt="Built-in local embedder local-semantic-384 (<0.3 ms · Zero keys)" />
          </div>
        </div>
      </div>
    </section>

    <!-- SLIDE 06: TRUST -->
    <section class="slide slide-06" id="slide-06" style="background-image:url('${imgs.bg06}')">
      ${rail(6)}
      <div class="grid s6-grid">
        <div class="s6-left">
          <div class="eyebrow vermilion">06 / TRUST &amp; ISOLATION</div>
          <h1 class="h1-s6">Every visitor gets<br><span class="dim">an isolated sandbox.</span></h1>
          <p class="body-lg s6-sub">Public demo requests scope cache, telemetry, and simulated circuit breaks per browser cookie—protected by an IP token bucket and 2,000-char ceiling.</p>
          <div class="s6-specs">
            <div class="fact-row"><span class="mono-tag">COOKIE</span><span><code>X-OmniRoute-Session</code> partitions cache &amp; breakers.</span></div>
            <div class="fact-row"><span class="mono-tag">GUARD</span><span>IP bucket (20 req/min, 200/day) + 429 inline handling.</span></div>
            <div class="fact-row"><span class="mono-tag">PROOF</span><span>Verified by <code>TestDemoMode_TwoSessionsIsolatedAndProtected</code>.</span></div>
          </div>
          <div class="decision-line">Decision: an outage belongs to the visitor who started it.</div>
        </div>
        <div class="s6-right">
          <div class="shot-frame">
            <img class="shot-img" src="${imgs.providersDark}" alt="Providers tab with session-scoped Simulate outage controls" />
          </div>
        </div>
      </div>
    </section>

    <!-- SLIDE 07: BUILT TO SHIP -->
    <section class="slide slide-07" id="slide-07" style="background-image:url('${imgs.bg07}')">
      ${rail(7)}
      <div class="grid s7-grid">
        <div class="s7-left">
          <div class="shot-frame">
            <img class="shot-img" src="${imgs.connectDark}" alt="Connect SDK snippet and live Test connection probe" />
          </div>
          <div class="callout s7-callout">
            <svg class="callout-pin s7-pin" viewBox="0 0 120 492" fill="none"><path d="M60 490 L60 4" stroke="rgba(255,255,255,0.44)" stroke-width="1.5"/><circle cx="60" cy="4" r="4" fill="#22c55e"/></svg>
            <div class="callout-card s7-card-clean">
              <img src="${imgs.cropConnectProbe}" alt="Connected 7 models" />
            </div>
          </div>
        </div>

        <div class="s7-right">
          <div class="eyebrow">07 / SHIP QUALITY</div>
          <h1 class="h1-md">Change one line.<br><span class="dim">Automated gates verify the rest.</span></h1>
          <div class="gate-list">
            <div class="gate-row"><span class="ok-dot-sq"></span><span class="mono gate-k">go test -race</span><span>6 tested Go packages (race-clean)</span></div>
            <div class="gate-row"><span class="ok-dot-sq"></span><span class="mono gate-k">make shots</span><span>16 screenshots · Obsidian &amp; Daylight at 2&times;</span></div>
            <div class="gate-row"><span class="ok-dot-sq"></span><span class="mono gate-k">360 / 390 px</span><span>Zero horizontal overflow verified</span></div>
            <div class="gate-row"><span class="ok-dot-sq"></span><span class="mono gate-k">WCAG AA</span><span>&ge; 4.5:1 contrast &middot; 0 console errors</span></div>
          </div>
          <div class="token-bar">
            <span class="tok"><i class="sw sw-obs"></i>Obsidian #07080a</span>
            <span class="tok tok-verm"><i class="sw sw-verm"></i>Vermilion #e85325</span>
            <span class="tok"><i class="sw sw-ok"></i>Healthy #22c55e</span>
          </div>
          <div class="decision-line">Decision: if it isn't tested, it isn't claimed.</div>
        </div>
      </div>
    </section>

    <!-- SLIDE 08: CLOSE -->
    <section class="slide slide-08" id="slide-08" style="background-image:url('${imgs.bg08}')">
      ${rail(8)}
      <div class="s8-center">
        <div class="eyebrow">08 / LINKS</div>
        <h1 class="h1-xl">Designed. Built.<br><span class="dim">Verified. Shipped.</span></h1>
        <p class="body-lg s8-sub">Go gateway, interactive UI, and automated QA - Nikhil Saxena</p>

        <div class="cta-grid">
          <a class="cta-primary" href="${esc(config.liveUrl)}">
            <span class="cta-label">Live Demo</span>
            <span class="cta-val mono">${esc(shortUrl(config.liveUrl))} &rarr;</span>
          </a>
          <a class="cta-secondary" href="${esc(config.repoUrl)}">
            <span class="cta-label">GitHub</span>
            <span class="cta-val mono">${esc(shortUrl(config.repoUrl))}</span>
          </a>
        </div>

        <div class="contact-strip">
          <a class="contact-item" href="mailto:${esc(config.email)}">
            <span class="c-k mono">EMAIL</span>
            <span class="c-v">${esc(config.email)}</span>
          </a>
          <a class="contact-item" href="${esc(config.linkedin)}">
            <span class="c-k mono">LINKEDIN</span>
            <span class="c-v">${esc(shortUrl(config.linkedin))}</span>
          </a>
        </div>
      </div>
    </section>
    `}
  `;

  return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <title>OmniRoute - Case Study</title>
  <style>
    ${embeddedFonts}
    :root {
      --bg: #07080a;
      --surface: #0e1015;
      --surface-raised: #14171f;
      --text: #f4f4f6;
      --text-dim: rgba(244, 244, 246, 0.56);
      --text-mid: rgba(244, 244, 246, 0.78);
      --vermilion: #e85325;
      --healthy: #22c55e;
      --r-ctrl: 8px;
      --r-card: 12px;
      --r-frame: 14px;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    @page { size: 1920px 1080px; margin: 0; }
    html, body {
      width: 1920px;
      background: var(--bg);
      color: var(--text);
      font-family: 'Inter', -apple-system, sans-serif;
      -webkit-font-smoothing: antialiased;
    }
    .slide {
      width: 1920px;
      height: 1080px;
      padding: 44px 96px 64px 96px;
      position: relative;
      overflow: hidden;
      background-size: 1920px 1080px;
      background-repeat: no-repeat;
      display: flex;
      flex-direction: column;
      page-break-after: always;
    }
    .slide > * {
      position: relative;
      z-index: 1;
    }
    .rail {
      display: flex;
      align-items: center;
      justify-content: space-between;
      height: 44px;
      margin-bottom: 32px;
      flex-shrink: 0;
    }
    .rail-brand {
      display: flex;
      align-items: center;
      gap: 12px;
      font-family: 'Space Grotesk', sans-serif;
      font-size: 24px;
      font-weight: 600;
      letter-spacing: -0.02em;
      color: var(--text);
    }
    .rail-index {
      font-family: 'JetBrains Mono', monospace;
      font-size: 20px;
      font-weight: 500;
      letter-spacing: 0.08em;
      color: var(--text-dim);
    }
    .mono { font-family: 'JetBrains Mono', monospace; }
    .nowrap { white-space: nowrap; }
    .eyebrow {
      font-family: 'JetBrains Mono', monospace;
      font-size: 20px;
      font-weight: 500;
      letter-spacing: 0.14em;
      text-transform: uppercase;
      color: var(--text-dim);
      margin-bottom: 18px;
    }
    .vermilion { color: var(--vermilion); }
    .vermilion-inline { color: var(--vermilion); font-weight: 600; }
    .ok-txt { color: var(--healthy); font-weight: 600; }
    .white { color: var(--text); }
    .dim { color: var(--text-dim); }
    .h1-xl {
      font-family: 'Space Grotesk', sans-serif;
      font-size: 114px;
      font-weight: 600;
      line-height: 0.95;
      letter-spacing: -0.04em;
      margin-bottom: 26px;
    }
    .h1-lg {
      font-family: 'Space Grotesk', sans-serif;
      font-size: 98px;
      font-weight: 600;
      line-height: 0.95;
      letter-spacing: -0.04em;
      margin-bottom: 24px;
    }
    .h1-md {
      font-family: 'Space Grotesk', sans-serif;
      font-size: 84px;
      font-weight: 600;
      line-height: 0.95;
      letter-spacing: -0.04em;
      margin-bottom: 22px;
    }
    .h1-s6 {
      font-family: 'Space Grotesk', sans-serif;
      font-size: 86px;
      font-weight: 600;
      line-height: 0.95;
      letter-spacing: -0.04em;
      margin-bottom: 22px;
    }
    .body-lg {
      font-size: 28px;
      line-height: 1.42;
      color: var(--text-mid);
      font-weight: 400;
    }
    .grid {
      display: grid;
      grid-template-columns: repeat(12, 1fr);
      gap: 32px;
      flex: 1;
      min-height: 0;
    }
    .shot-frame {
      padding: 1px;
      border-radius: var(--r-frame);
      background: linear-gradient(155deg, rgba(255,255,255,0.24) 0%, rgba(255,255,255,0.05) 55%, rgba(255,255,255,0.12) 100%);
      box-shadow: 0 36px 96px rgba(0, 0, 0, 0.72), 0 8px 24px rgba(0, 0, 0, 0.48), inset 0 1px 0 rgba(255,255,255,0.14);
      overflow: hidden;
      background-clip: padding-box;
    }
    .shot-img {
      display: block;
      width: 100%;
      height: auto;
      border-radius: 13px;
    }
    .tilt-6 {
      transform: perspective(1900px) rotateY(-5deg) rotateX(2deg);
      transform-origin: left center;
    }
    .bleed-rb { margin-right: -130px; margin-bottom: -80px; }
    .bleed-r { margin-right: -130px; }
    .bleed-b { margin-bottom: -80px; }
    .stat-chip {
      display: inline-flex;
      align-items: center;
      padding: 8px 16px;
      border-radius: var(--r-ctrl);
      background: rgba(255,255,255,0.05);
      border: 1px solid rgba(255,255,255,0.12);
      font-size: 22px;
      color: var(--text-mid);
    }
    .chip-verm {
      display: inline-block;
      padding: 2px 12px;
      border-radius: var(--r-ctrl);
      background: rgba(232,83,37,0.16);
      border: 1px solid rgba(232,83,37,0.65);
      color: #ff8661;
      font-size: 24px;
    }
    .decision-line {
      margin-top: auto;
      padding-top: 20px;
      border-top: 1px solid rgba(255,255,255,0.10);
      font-family: 'JetBrains Mono', monospace;
      font-size: 20px;
      line-height: 1.4;
      color: var(--text-dim);
    }
    .callout { position: relative; z-index: 4; }
    .callout-pin { position: absolute; pointer-events: none; z-index: 5; }
    .callout-card {
      background: #0d1016;
      border: 1px solid rgba(255,255,255,0.22);
      border-radius: var(--r-card);
      padding: 12px;
      box-shadow: 0 24px 60px rgba(0,0,0,0.86);
    }
    .callout-card img {
      display: block;
      width: 100%;
      height: auto;
      border-radius: 8px;
      margin-bottom: 10px;
    }
    .callout-cap {
      font-family: 'JetBrains Mono', monospace;
      font-size: 22px;
      line-height: 1.3;
      color: var(--text-mid);
    }
    .fact-row {
      display: flex;
      align-items: baseline;
      gap: 16px;
      font-size: 26px;
      line-height: 1.38;
      color: var(--text-mid);
    }
    .fact-row code {
      font-family: 'JetBrains Mono', monospace;
      font-size: 22px;
      color: var(--text);
      background: rgba(255,255,255,0.06);
      padding: 2px 8px;
      border-radius: 6px;
    }
    .mono-tag {
      font-family: 'JetBrains Mono', monospace;
      font-size: 20px;
      font-weight: 600;
      color: var(--text-dim);
      min-width: 72px;
    }

    .slide > .rail,
    .slide-01 > .s1-grid { position: relative; z-index: 2; }
    .s1-fullbleed-bg {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      object-fit: cover;
      object-position: center center;
      z-index: 0;
    }
    .s1-left-scrim {
      position: absolute;
      inset: 0;
      background: linear-gradient(90deg, rgba(7, 8, 10, 0.92) 0%, rgba(7, 8, 10, 0.80) 34%, rgba(7, 8, 10, 0.30) 50%, rgba(7, 8, 10, 0) 64%);
      pointer-events: none;
      z-index: 1;
    }
    /* Slide 01 */
    .s1-grid {
      display: grid;
      grid-template-columns: 820px 1fr;
      gap: 44px;
      flex: 1;
      min-height: 0;
      align-items: stretch;
    }
    .s1-left { display: flex; flex-direction: column; justify-content: center; padding-bottom: 36px; }
    .h1-s1 {
      font-family: 'Space Grotesk', sans-serif;
      font-size: 98px;
      font-weight: 600;
      line-height: 0.96;
      letter-spacing: -0.04em;
      margin-bottom: 28px;
    }
    .s1-sub { max-width: 660px; margin-bottom: 36px; }
    .s1-meta {
      display: flex;
      flex-wrap: nowrap;
      gap: 10px;
      align-items: center;
      white-space: nowrap;
    }
    .s1-meta .url-pill {
      display: inline-flex;
      align-items: center;
      padding: 8px 13px;
      gap: 9px;
      border-radius: var(--r-ctrl);
      background: rgba(7, 8, 10, 0.72);
      border: 1px solid rgba(255,255,255,0.22);
      color: var(--text);
      text-decoration: none;
      font-size: 22px;
      letter-spacing: -0.02em;
      white-space: nowrap;
    }
    .s1-meta .stat-chip {
      padding: 8px 12px;
      font-size: 22px;
      letter-spacing: -0.02em;
      white-space: nowrap;
      background: rgba(7, 8, 10, 0.72);
    }
    .dot-ok { width: 10px; height: 10px; border-radius: 50%; background: var(--healthy); display: inline-block; flex-shrink: 0; }

    /* Slide 02 */
    .s2-left { grid-column: 1 / 6; display: flex; flex-direction: column; padding-top: 8px; }
    .s2-right { grid-column: 6 / 13; position: relative; padding-top: 12px; }
    .s2-sub { margin-bottom: 24px; }
    .s2-bullets { display: flex; flex-direction: column; gap: 14px; margin-bottom: 20px; }
    .s2-c1 { position: absolute; left: 48px; bottom: 24px; width: 490px; }
    .s2-pin1 { left: 345px; top: -314px; width: 80px; height: 318px; }
    .s2-card-clean img { margin-bottom: 0; }

    /* Slide 03 */
    .s3-left { grid-column: 1 / 6; display: flex; flex-direction: column; padding-top: 12px; }
    .s3-right { grid-column: 6 / 13; position: relative; padding-top: 8px; }
    .s3-sub { margin-bottom: 24px; }
    .s3-theme-legend { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 20px; }
    .split-frame { position: relative; }
    .split-light {
      position: absolute;
      inset: 1px;
      width: calc(100% - 2px);
      height: calc(100% - 2px);
      object-fit: cover;
      object-position: top left;
      border-radius: 13px;
      clip-path: polygon(56% 0, 100% 0, 100% 100%, 42% 100%);
    }
    .split-seam {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      pointer-events: none;
    }
    .s3-callout { position: absolute; left: 40px; bottom: 20px; width: 530px; }
    .s3-pin { left: 260px; top: -220px; width: 80px; height: 224px; }
    .s3-card-clean img, .s7-card-clean img { margin-bottom: 0; }

    /* Slide 04 */
    .s4-head { display: flex; align-items: flex-end; justify-content: space-between; gap: 48px; margin-bottom: 22px; }
    .s4-sub { max-width: 560px; padding-bottom: 22px; }
    .timeline-row {
      display: grid;
      grid-template-columns: 1fr auto 1fr auto 1fr auto 1fr;
      align-items: center;
      gap: 16px;
      margin-bottom: 24px;
      padding: 18px 24px;
      border-radius: var(--r-card);
      background: rgba(255,255,255,0.03);
      border: 1px solid rgba(255,255,255,0.10);
    }
    .t-step { display: flex; align-items: flex-start; gap: 14px; }
    .t-num { font-size: 22px; font-weight: 600; color: var(--text-dim); padding-top: 2px; }
    .t-title { font-family: 'Space Grotesk', sans-serif; font-size: 26px; font-weight: 600; margin-bottom: 4px; color: var(--text); }
    .t-desc { font-size: 22px; line-height: 1.3; color: var(--text-dim); }
    .t-arrow { font-family: 'JetBrains Mono', monospace; font-size: 26px; color: var(--text-dim); }
    .s4-visuals { display: grid; grid-template-columns: 1fr 1fr; gap: 36px; flex: 1; min-height: 0; align-items: start; }
    .s4-shot-col { position: relative; }
    .s4-frame { width: 100%; }

    /* Slide 05 */
    .s5-top { display: flex; align-items: flex-end; justify-content: space-between; margin-bottom: 16px; }
    .s5-top .h1-md { font-size: 78px; margin-bottom: 14px; }
    .s5-chips { display: flex; gap: 12px; padding-bottom: 16px; }
    .bento-grid { display: grid; grid-template-columns: 7fr 5fr; gap: 32px; flex: 1; min-height: 0; align-items: start; }
    .bento-left { position: relative; }
    .bento-right { display: flex; flex-direction: column; gap: 22px; }
    .bento-frame { background-color: #0b0d12; }

    /* Slide 06 */
    .s6-left { grid-column: 1 / 6; display: flex; flex-direction: column; padding-top: 4px; }
    .s6-right { grid-column: 6 / 13; position: relative; display: flex; align-items: center; }
    .s6-sub { margin-bottom: 20px; }
    .s6-specs { display: flex; flex-direction: column; gap: 12px; margin-bottom: 16px; }

    /* Slide 07 */
    .s7-left { grid-column: 1 / 7; position: relative; padding-top: 8px; }
    .s7-right { grid-column: 7 / 13; display: flex; flex-direction: column; padding-top: 8px; }
    .s7-callout { position: absolute; right: 12px; bottom: 112px; width: 490px; }
    .s7-pin { right: 118px; top: -488px; width: 120px; height: 492px; }
    .gate-list { display: flex; flex-direction: column; gap: 16px; margin-top: 4px; margin-bottom: 24px; }
    .gate-row { display: flex; align-items: center; gap: 16px; font-size: 25px; color: var(--text-mid); }
    .ok-dot-sq { width: 12px; height: 12px; border-radius: 3px; background: var(--healthy); flex-shrink: 0; }
    .gate-k { font-size: 22px; color: var(--text); min-width: 190px; }
    .token-bar { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
    .tok {
      display: inline-flex;
      align-items: center;
      gap: 10px;
      padding: 10px 16px;
      border-radius: var(--r-ctrl);
      background: rgba(255,255,255,0.04);
      border: 1px solid rgba(255,255,255,0.12);
      font-family: 'JetBrains Mono', monospace;
      font-size: 22px;
      color: var(--text-mid);
    }
    .tok-verm { border-color: rgba(232,83,37,0.6); color: #ff8661; }
    .sw { width: 16px; height: 16px; border-radius: 4px; display: inline-block; border: 1px solid rgba(255,255,255,0.22); }
    .sw-obs { background: #07080a; }
    .sw-verm { background: #e85325; }
    .sw-ok { background: #22c55e; }

    /* Slide 08 */
    .s8-center { flex: 1; display: flex; flex-direction: column; justify-content: center; max-width: 1520px; }
    .s8-sub { font-size: 32px; margin-bottom: 44px; max-width: 1400px; white-space: nowrap; }
    .cta-grid { display: grid; grid-template-columns: 0.85fr 1.35fr; gap: 24px; margin-bottom: 36px; }
    .cta-primary, .cta-secondary {
      display: flex;
      flex-direction: column;
      gap: 8px;
      padding: 28px 32px;
      border-radius: var(--r-card);
      text-decoration: none;
    }
    .cta-primary {
      background: var(--vermilion);
      color: #07080a;
    }
    .cta-primary .cta-label { font-weight: 700; }
    .cta-primary .cta-val { font-weight: 600; opacity: 1; }
    .cta-secondary {
      background: rgba(255,255,255,0.05);
      border: 1px solid rgba(255,255,255,0.16);
      color: var(--text);
    }
    .cta-label { font-family: 'Space Grotesk', sans-serif; font-size: 30px; font-weight: 600; }
    .cta-val { font-size: 22px; opacity: 0.92; word-break: break-word; }
    .contact-strip {
      display: grid;
      grid-template-columns: 0.85fr 1.35fr;
      gap: 24px;
      padding-top: 28px;
      border-top: 1px solid rgba(255,255,255,0.12);
    }
    .contact-item {
      display: flex;
      flex-direction: column;
      gap: 6px;
      text-decoration: none;
      color: var(--text);
    }
    .c-k { font-size: 20px; letter-spacing: 0.12em; color: var(--text-dim); }
    .c-v { font-size: 24px; color: var(--text-mid); word-break: break-word; }

    /* OG 1200x630 exact framing from Slide 1 */
    body.og-mode { width: 1200px; height: 630px; overflow: hidden; }
    body.og-mode .slide-01 {
      width: 1920px;
      height: 1008px;
      transform: scale(0.625);
      transform-origin: top left;
      padding: 36px 96px 40px 96px;
    }
    body.og-mode .rail { margin-bottom: 14px; }
  </style>
</head>
<body class="${isOg ? "og-mode" : ""}">
  ${slidesHtml}
</body>
</html>`;
}

async function main() {
  fs.mkdirSync(slidesDir, { recursive: true });
  const html = buildHtml(false);
  fs.writeFileSync(path.join(__dirname, "deck.html"), html, "utf8");

  const browser = await chromium.launch();
  try {
    const ctx = await browser.newContext({ viewport: { width: 1920, height: 1080 }, deviceScaleFactor: 1 });
    const page = await ctx.newPage();
    await page.setContent(html, { waitUntil: "networkidle" });
    await page.evaluate(() => document.fonts.ready);

    await page.pdf({
      path: outPdf,
      width: "1920px",
      height: "1080px",
      printBackground: true,
      margin: { top: 0, right: 0, bottom: 0, left: 0 },
    });
    fs.copyFileSync(outPdf, uiPdf);

    for (let i = 1; i <= 8; i++) {
      const id = `0${i}`;
      await page.locator(`#slide-${id}`).screenshot({ path: path.join(slidesDir, `${id}.png`) });
    }
    await ctx.close();

    const ogCtx = await browser.newContext({ viewport: { width: 1200, height: 630 }, deviceScaleFactor: 1 });
    const ogPage = await ogCtx.newPage();
    await ogPage.setContent(buildHtml(true), { waitUntil: "networkidle" });
    await ogPage.evaluate(() => document.fonts.ready);
    await ogPage.screenshot({ path: path.join(slidesDir, "og.png"), clip: { x: 0, y: 0, width: 1200, height: 630 } });
    await ogCtx.close();

    console.log("Generated PDF, 8 slide PNGs, and og.png");
  } finally {
    await browser.close();
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
