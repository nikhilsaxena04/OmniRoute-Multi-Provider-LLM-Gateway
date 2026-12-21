import { chromium } from "../shots/node_modules/playwright/index.mjs";
import { mark, waterfall, cosine, arrow } from "./diagrams.mjs";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const dir = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(dir, "../..");
const read = name => fs.readFileSync(path.join(dir, name), "utf8");
const config = JSON.parse(read("config.json"));
const esc = s => s.replaceAll("&", "&amp;").replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;").replaceAll('"', "&quot;");
const label = url => esc(url.replace(/^(https:\/\/(www\.)?|mailto:)/, "").replace(/\/$/, ""));
const data = (file, type) => `data:${type};base64,${fs.readFileSync(path.join(dir,file)).toString("base64")}`;
const fonts = read("fonts.css").replace(/url\('\.\/(fonts\/[^']+)'\)/g,
  (_, file) => `url('${data(file, "font/ttf")}')`);
// The desktop screenshots are 3× PNGs. Crop in CSS at their original logical coordinates
// so PDF readers can still resolve the entire source at high zoom.
function shot(name, alt, [x, y, w, h] = [0, 0, 1272, 667]) {
  return `<div class="shot" style="aspect-ratio:${w}/${h}">
    <img alt="${esc(alt)}" src="${data(`screenshots/${name}.png`,"image/png")}"
      style="width:${127200/w}%;left:${-100*x/w}%;top:${-100*y/h}%">
  </div>`;
}
const links = [
  ["Live Playground",config.liveUrl],["GitHub",config.repoUrl],
  ["Portfolio",config.portfolio],["LinkedIn",config.linkedin],["Email","mailto:"+config.email],
];

// Read the running UI's own theme and component definitions in an isolated document.
// No connection to the app, production services or a screenshot server is needed.
async function readKit(page) {
  const css = read("../../gateway/ui/styles.css");
  const kit = read("../../gateway/ui/ui_kit.js");
  await page.route("http://deck.local/", route => route.fulfill({
    contentType:"text/html",body:`<!doctype html><style>${css}</style><h1></h1><code></code>`,
  }));
  await page.goto("http://deck.local/");
  await page.addScriptTag({content:kit});
  return page.evaluate(() => {
    const ui = window.OmniUI;
    const colors = {};
    for (const theme of ["daylight","obsidian"]) {
      ui.applyTheme(theme);
      const style = getComputedStyle(document.documentElement);
      const keys = ["bg","surface-1","surface-2","surface-3","ink","ink-2","ink-3","border","border-hi",
        "vermilion","green","green-text","green-soft","green-border","red","red-soft","red-border",
        "amber","amber-soft"];
      colors[theme] = Object.fromEntries(keys.map(key => [key,style.getPropertyValue("--"+key).trim()]));
    }
    const status = [["closed","Closed"],["half_open","Half-Open"],["open","Open"],["hit","L2 hit · cos 0.91"]]
      .map(([kind,label]) => ui.statusBadgeHTML(kind,label));
    const cards = [null,50].map(value => ui.statCardHTML({label:"Hit rate",value:value === null ? "-" : ui.formatPct(value)}));
    const types = ["h1","body","code"].map(tag => getComputedStyle(document.querySelector(tag)).fontFamily.split(",")[0].replaceAll('"',""));
    const selectors = [".status-badge",".status-badge.status-success",".status-badge.status-warning",
      ".status-badge.status-danger",".stat-card",".stat-label",".stat-value",".prov-meta-stack",
      ".prov-friendly",".prov-model-sub",".btn-subtle-xs"];
    const primitives = Array.from(document.styleSheets[0].cssRules)
      .filter(rule => selectors.includes(rule.selectorText)).map(rule => rule.cssText).join("\n");
    return {colors, status, cards, types, primitives};
  });
}

function phone(theme) {
  return `<div class="phone"><img src="${data(`screenshots/playground_mobile_${theme}.png`,"image/png")}"
    alt="390px mobile Playground · ${theme==="dark"?"Obsidian response":"Daylight routing graph"}"></div>`;
}
function desktop(content) {
  return `<div class="desktop"><div class="screen">${content}</div><div class="stand"></div></div>`;
}
function pane(title, content, detail="", css="") {
  return `<figure class="window ${css}">
    <figcaption><strong>${title}</strong>${detail}</figcaption>
    <div class="canvas">${content}</div>
  </figure>`;
}
function notes(items, variant="") {
  return `<div class="notes ${variant}">${items.map(([title,body]) => `<article><h3>${title}</h3><p>${body}</p></article>`).join("")}</div>`;
}
function heading(title,sub="") {
  return `<h1>${title}</h1>${sub?`<p class="lead">${sub}</p>`:""}`;
}

function guide({colors, types, status, cards}) {
  const names = ["bg","surface-1","surface-2","surface-3","border"];
  const swatch = (hex, name) => `<div><i style="background:${hex}"></i><code>${hex}</code><small>${name}</small></div>`;
  const palette = ["obsidian","daylight"].map(theme => `
    <div class="swatches">
      <span>${theme==="obsidian"?"Obsidian":"Daylight"}</span>
      ${names.map(key=>swatch(colors[theme][key],"--"+key)).join("")}
    </div>`).join("");
  return `<main class="guide-grid">
    <div class="tokens">
      <h2>Color &amp; surface tokens</h2>
      ${palette}
      <div class="semantics">
        ${swatch(colors.obsidian.vermilion,"Active route / CTA")}
        ${swatch(colors.obsidian.green,"Healthy / L2 hit")}
        ${swatch(colors.obsidian.red,"Open circuit")}
      </div>
    </div>
    <div class="typescale">
      <h2>Typography &amp; tabular grid</h2>
      <div><strong>${types[0]}</strong><span>Display headings</span></div>
      <div><b>${types[1]}</b><span>Controls &amp; labels</span></div>
      <div><code>${types[2]}</code><span>tabular-nums</span></div>
      <div class="numbers"><code>37 ms</code><code>345 ms</code><code>$0.00001</code></div>
      <p>Fixed digit widths keep streaming values aligned.</p>
    </div>
  </main>
  <div class="anatomy-head"><h2>Component anatomy</h2>
    <span class="aa">WCAG AA ≥ 4.5:1 · both themes</span>
  </div>
  <div class="components">
    <div><h4>State &amp; cache</h4><div class="pills">
      <div>${status.slice(0,3).join("")}</div>${status[3]}
    </div></div>
    <div><h4>Provider row</h4>
      <div class="provider-example">
        <div class="prov-meta-stack"><span class="prov-friendly">Demo Fast</span><span class="prov-model-sub">omni-demo-fast</span></div>
        <div><small>p50 / p95</small><code>68 / 95 ms</code></div>
        <div class="actions"><span class="btn-subtle-xs">Simulate outage</span></div>
      </div>
    </div>
    <div><h4>Empty → Live</h4><div class="meters">${cards.join("")}</div></div>
  </div>`;
}

function themeWindow({colors}) {
  // Widen only the empty gutters of the 1272 × 706 captures. Both layers
  // use identical source rectangles, with all controls at their native scale.
  // Each entry is [source x, source y, width, height, horizontal offset].
  const regions = [
    [0,0,222,706,0], [1258,0,14,706,376],             // Navigation and right edge
    [221,46,475,622,92], [696,46,561,622,194],         // Routing graph and prompt studio
    [0,0,302,48,0], [100,0,766,48,188], [667,0,605,48,376], // Title bar
    [0,666,809,40,0], [420,666,852,40,376],           // Log strip
  ];
  const layer = (theme, file) => {
    const src = data(`screenshots/empty_${file}.png`,"image/png");
    const crop = ([x,y,w,h,offset]) =>
      `<svg x="${x+offset}" y="${y}" width="${w}" height="${h}" viewBox="${x} ${y} ${w} ${h}" overflow="hidden">
        <use href="#empty-${file}"/>
      </svg>`;
    return `<svg class="theme-layer ${theme}" viewBox="0 0 1648 706" role="img" aria-label="Empty Playground in ${theme}">
      <defs><image id="empty-${file}" width="1272" height="706" href="${src}"/></defs>
      <rect width="1648" height="706" fill="${colors[theme].bg}"/>
      ${regions.map(crop).join("")}
    </svg>`;
  };
  return `<main class="theme-window window">
    ${layer("obsidian","dark")}
    ${layer("daylight","light")}
    <span class="theme-pill obsidian">Obsidian · ${colors.obsidian.bg}</span>
    <span class="theme-pill daylight">Daylight · ${colors.daylight.bg}</span>
  </main>
  <footer>Single token layer · WCAG AA contrast parity · Zero layout shift on toggle</footer>`;
}

function stories(kit) {
  const studio = shot("playground_dark","Playground with a green L2 route and semantic cache response",[0,0,1272,706]);
  const baseline = shot("before_console_3x","The original Switchboard showed fixed latencies before the first call",[238,270,444,290]);
  const empty = shot("empty_dark","Obsidian empty session",[238,355,444,290]);
  return [
    ["cover","OMNIROUTE · UI/UX &amp; PRODUCT ENGINEERING CASE STUDY",`
      <main>
        <div class="intro">
          <h1>An LLM gateway<br>you can actually<br>inspect.</h1>
          <p>Single Go binary with a live, zero-key playground. Covers the v1&nbsp;UX&nbsp;teardown, dual-theme tokens, failover UI, and QA.</p>
          <dl><dt>Role:</dt><dd>AI Product Engineer<br>(GenAI, Full-Stack, UI/UX, Go)</dd>
            <dt>Live:</dt><dd><a href="${esc(config.liveUrl)}">${label(config.liveUrl)}</a></dd></dl>
        </div>
        <div class="hero-devices">${desktop(studio)}${phone("dark")}</div>
      </main>`],
    ["teardown","01 / V1 → V2 UX TEARDOWN",`
      ${heading("Why I rebuilt the v1 dashboard.",
        "v1 showed fake latencies at zero calls and leaked circuit state across visitors.")}
      <main class="pair">
        ${pane("v1 · Before",baseline,'<div class="issues"><span>Fake cold-load latency</span><span>Raw internal IDs</span></div>')}
        ${pane("v2 · After",empty)}
      </main>
      ${notes([
        ["Real empty states","Metrics stay blank (-) until a real request runs."],
        ["Cleaner navigation","5 focused views. Human provider names sit above muted model IDs."],
        ["Keyboard-first","<kbd>Ctrl K</kbd> jumps views or trips circuits. <kbd>Enter</kbd> sends."],
      ])}`],
    ["themes","02 / DUAL-THEME UI",`
      ${heading("Obsidian and Daylight, same DOM.",
        "Toggling themes swaps CSS variables only. No layout shift, no duplicate components.")}
      ${themeWindow(kit)}`],
    ["guide","03 / UI &amp; DESIGN SYSTEM GUIDE",`
      ${heading("One token layer across Obsidian and Daylight.",
        "Both themes share the same CSS variables. Accent colors only fire on live routing state.")}
      ${guide(kit)}`],
    ["interaction","04 / INTERACTION DESIGN",`
      ${heading("Full routing loop in ~6 seconds, no API key.",
        "Semantic caching, failover, and provider speed tested live in the browser.")}
      <main class="pair">
        ${pane("Playground",shot("playground_dark","Routing graph and Playground presets with cached reply",[232,85,1016,562]),
          '<span class="positive">L2 hit · cos 0.91 · &lt;0.1 ms</span>')}
        ${pane("Compare",shot("compare_dark","Provider race and side-by-side responses",[218,82,1044,562]),
          '<span class="positive">Fastest · 37 ms</span>')}
      </main>
      ${notes([
        ["One-click presets","Cold call, paraphrase hit, and failover run in ~6.4&nbsp;s without keys."],
        ["Live trace","The active branch lights up on a cache hit or upstream relay."],
        ["Speed next to quality","Latency, tokens/sec, and cost sit right above the actual replies."],
      ])}`],

    ["arch","05 / BACKEND FOR UX",`
      ${heading("Two Go primitives that make the UI feel instant.",
        "No external vector DB, no setup keys, and mid-flight failover on 429s.")}
      <main>
        <article><h2>In-flight failover</h2>
          <p>60s sliding window. 3 failures open the circuit for 30s and reroute mid-request before the caller sees an error.</p>
          ${waterfall}
        </article>
        <article><h2>In-binary 384-dim embedder</h2>
          <p>&lt;0.3&nbsp;ms local hashing inside the Go binary (cos&nbsp;≥&nbsp;0.78). Upgrades to OpenAI or Gemini when a key is set.</p>
          ${cosine}
        </article>
      </main>`],
    ["isolation","06 / MULTI-SESSION SANDBOX",`
      ${heading("Let visitors break circuits without breaking each other.",
        "Simulating an outage on a shared demo shouldn't break the page for anyone else.")}
      <main>
        ${notes([
          ["Per-browser state","<code>X-OmniRoute-Session</code> cookie isolates cache, telemetry, and simulated outages."],
          ["Public guardrails","IP token bucket (20/min, 200/day)<br>and 2,000-char cap keep the demo open&nbsp;without&nbsp;login."],
          ["Race-tested","Concurrent multi-session isolation verified under <code>go test -race</code>."],
        ],"stack")}
        <div class="window providers">${shot("providers_dark","Providers showing Demo Fast open in this session, the complete amber alert, Simulate outage and Restore")}</div>
      </main>`],
    ["shipping","07 / CONNECT, MOBILE &amp; QA",`
      ${heading("One-line base_url swap, verified across viewports.")}
      <main>
        ${desktop(shot("connect_dark","Python SDK client, connected probe, response headers and health endpoints",[221,76,1038,478]))}
        ${phone("light")}
      </main>
      ${notes([
        ["go test -race","6 Go packages race-clean"],
        ["make shots","16 automated 2× UI snapshots<br>Obsidian &amp; Daylight"],
        ["Responsive","360px &amp; 390px viewports<br>Zero horizontal overflow"],
        ["Accessibility","WCAG AA ≥ 4.5:1 contrast<br>0 console errors"],
      ],"checks")}`],
    ["close","09 / 09",`
      <main>
        <div><h1>OmniRoute</h1><p>Built end to end by ${esc(config.name)} · AI Product Engineer (GenAI, Full-Stack &amp; Go).</p></div>
        <code class="command"><span>&gt;</span> make demo</code>
      </main>
      <nav>${links.map(([name,url])=>`<a href="${esc(url)}"><strong>${name} ${arrow}</strong><span>${label(url)}</span></a>`).join("")}</nav>`],
  ];
}

function html(kit,pages,og=false) {
  const pad = n => String(n).padStart(2,"0");
  const slides = (og ? pages.slice(0,1) : pages).map(([style, name, content],i) => `
    <section class="slide ${style}" id="slide-${pad(i+1)}">
      <header>
        <div>${i===0?mark:""}${name}</div>
        ${i===pages.length-1?mark:`<span>${i===0?"<b>2026</b>":""}<em>${pad(i+1)} / ${pad(pages.length)}</em></span>`}
      </header>${content}
    </section>`).join("");
  const tokens = Object.entries(kit.colors.obsidian).map(([key,value])=>`--${key}:${value};`).join("");
  return `<!doctype html><html lang="en"><head><meta charset="utf-8">
    <title>OmniRoute · Product &amp; UI/UX Design Engineering Case Study</title>
    <style>${fonts}:root{${tokens}}${kit.primitives}${read("deck.css")}</style></head>
    <body class="${og?"og":""}">${slides}</body></html>`;
}

async function load(page, source) {
  await page.setContent(source);
  await page.evaluate(async () => {
    await Promise.all([...document.images].map(img => img.decode()));
    await document.fonts.ready;
    const broken = [...document.fonts].filter(f => f.status === "error");
    if (broken.length) throw Error("Font load failed");
    const isPreview = document.body.classList.contains("og");
    if (!isPreview) {
      for (const capture of document.querySelectorAll(".theme-layer image")) {
        const img = new Image();
        img.src = capture.href.baseVal;
        await img.decode();
        if (img.naturalWidth !== 3816 || img.naturalHeight !== 2118)
          throw Error("Theme comparison expects matching 1272 × 706 captures at 3×");
      }
      const devices = [...document.querySelectorAll(".slide:has(.phone)")].map(s=>s.id).join(",");
      if (devices!=="slide-01,slide-08") throw Error("Unexpected device pages");
      for (const phone of document.querySelectorAll(".phone img")) {
        if (phone.naturalWidth !== 780 || Math.abs(phone.width * phone.naturalHeight / 780 - phone.height) > 1)
          throw Error("Expected a 390px mobile capture at 2x with its native aspect ratio");
      }
    }
    for (const slide of document.querySelectorAll(".slide")) {
      const box = slide.getBoundingClientRect();
      for (const el of slide.querySelectorAll("h1,h2,p,a,code,figcaption,footer,header,.shot,.diagram,.phone,.desktop,.window,.lead,.components,.notes")) {
        const r = el.getBoundingClientRect();
        const inset = isPreview ? 0 : 48;
        if (r.left < box.left + inset || r.right > box.right - inset ||
            r.top < box.top + inset || r.bottom > box.bottom - inset)
          throw Error(`${slide.id} overflow in ${el.tagName}: ${el.innerText}`);
      }
    }
  });
}

async function main() {
  const docs = path.join(root,"docs");
  const ui = path.join(root,"gateway","ui");
  const slides = path.join(docs,"slides");
  const pdf = "omniroute-case-study.pdf";
  const browser = await chromium.launch({executablePath: process.env.OMNIROUTE_CHROMIUM_EXECUTABLE});
  try {
    const page = await browser.newPage({viewport:{width:1920,height:1080}});
    const kit = await readKit(page);
    const pages = stories(kit);
    const source = html(kit,pages);
    await load(page,source);
    fs.mkdirSync(slides,{recursive:true});
    fs.writeFileSync(path.join(dir,"deck.html"),source);
    await page.pdf({path:path.join(docs,pdf),printBackground:true,preferCSSPageSize:true});
    for (const [i,el] of (await page.locator(".slide").all()).entries()) {
      await el.screenshot({path:path.join(slides, String(i+1).padStart(2,"0")+".png")});
    }
    await page.setViewportSize({width:1200,height:630});
    await load(page,html(kit,pages,true));
    await page.screenshot({path:path.join(slides,"og.png")});
    fs.copyFileSync(path.join(docs,pdf),path.join(ui,pdf));
    fs.copyFileSync(path.join(slides,"og.png"),path.join(ui,"og.png"));
    console.log(`Exported ${pages.length} pages to docs/${pdf} and gateway/ui/${pdf}`);
  } finally {
    await browser.close();
  }
}
await main();
