import { chromium } from "../shots/node_modules/playwright/index.mjs";
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const binPath = path.join(repoRoot, "gateway", "omni-router");
const rawDir = path.join(__dirname, "assets");
const port = 18796;
const baseUrl = `http://127.0.0.1:${port}`;
const prodOrigin = "https://omniroute.cohire.works";
const heroOnly = process.argv.includes("--hero-only");

const HIDE_CURSOR_CSS = `
  *, *::before, *::after { cursor: none !important; }
  #omniPointer, .omni-pointer { display: none !important; opacity: 0 !important; visibility: hidden !important; pointer-events: none !important; }
`;

async function waitForHealth(url, timeoutMs = 15000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(`${url}/healthz`);
      if (res.ok) return;
    } catch {}
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error("Server did not become healthy in time");
}

async function parkCursor(page) {
  await page.mouse.move(-100, -100);
  await page.evaluate(() => {
    if (document.activeElement && typeof document.activeElement.blur === "function") {
      document.activeElement.blur();
    }
    document.querySelectorAll(".omni-pointer, #omniPointer").forEach((el) => {
      el.classList.remove("is-visible");
      el.style.display = "none";
    });
  });
  await page.waitForTimeout(100);
}

async function clipEl(page, selector, outPath, pad = 0) {
  const loc = page.locator(selector).first();
  await loc.scrollIntoViewIfNeeded();
  await parkCursor(page);
  const box = await loc.boundingBox();
  if (!box) throw new Error(`Missing box for ${selector}`);
  await page.screenshot({
    path: outPath,
    type: "png",
    animations: "disabled",
    clip: {
      x: Math.max(0, box.x - pad),
      y: Math.max(0, box.y - pad),
      width: box.width + pad * 2,
      height: box.height + pad * 2,
    },
  });
}

async function main() {
  fs.mkdirSync(rawDir, { recursive: true });

  const proc = spawn(binPath, [], {
    cwd: path.join(repoRoot, "gateway"),
    env: { ...process.env, DEMO_MODE: "true", GATEWAY_PORT: String(port) },
    stdio: ["ignore", "pipe", "pipe"],
  });

  let browser;
  try {
    await waitForHealth(baseUrl);
    browser = await chromium.launch();

    // 1A: Full-bleed 16:9 flagship dark hero backdrop at 3x lossless PNG
    const ctxHero3x = await browser.newContext({
      viewport: { width: 1440, height: 810 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    const pageHero = await ctxHero3x.newPage();
    await pageHero.goto(baseUrl, { waitUntil: "networkidle" });
    await pageHero.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await pageHero.addStyleTag({
      content: `
        ${HIDE_CURSOR_CSS}
        html, body { overflow: hidden !important; }
        body > *:not(#hero):not(#heroCinemaCanvas):not(.site-cinema-veil),
        .top-nav-wrap, .hero-left { visibility: hidden !important; }
        .tilted-glass-window, .hero-cmd-float, #tiltScene {
          transform: none !important;
          perspective: none !important;
          mask-image: none !important;
          -webkit-mask-image: none !important;
          transition: none !important;
        }
        .tilted-glass-window { box-shadow: 0 34px 90px rgba(0, 0, 0, 0.84) !important; }
        .hero-cmd-float { box-shadow: 0 24px 60px rgba(0, 0, 0, 0.80) !important; }
      `,
    });
    await pageHero.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
    await parkCursor(pageHero);
    await pageHero.waitForTimeout(450);
    await pageHero.screenshot({
      path: path.join(rawDir, "hero_fullbleed_3x.png"),
      type: "png",
      clip: { x: 0, y: 0, width: 1440, height: 810 },
      animations: "disabled",
    });
    await ctxHero3x.close();

    if (heroOnly) {
      console.log("Captured 3x full-bleed Slide 1 hero backdrop cleanly.");
      return;
    }

    // 1B: Ultra-sharp 4x Semantic Cache node crop (flat, zero bokeh)
    const ctxCache4x = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 4,
      colorScheme: "dark",
    });
    const pageCache4x = await ctxCache4x.newPage();
    await pageCache4x.goto(baseUrl, { waitUntil: "networkidle" });
    await pageCache4x.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await pageCache4x.addStyleTag({
      content: `
        ${HIDE_CURSOR_CSS}
        .tilted-glass-window, .hero-cmd-float, #tiltScene {
          transform: none !important;
          perspective: none !important;
          mask-image: none !important;
          -webkit-mask-image: none !important;
          transition: none !important;
        }
        #heroCinemaCanvas, .site-cinema-veil { display: none !important; }
      `,
    });
    await pageCache4x.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
    await parkCursor(pageCache4x);
    await pageCache4x.waitForTimeout(150);
    const cacheBox = await pageCache4x.evaluate(() => {
      const texts = [...document.querySelectorAll(".hero-routing-svg text")];
      const lbl = texts.find((t) => t.textContent.includes("Semantic Cache"));
      const g = lbl?.closest("g");
      const r = g?.getBoundingClientRect();
      if (!r) throw new Error("Semantic Cache SVG node not found");
      return { x: r.left - 8, y: r.top - 8, width: r.width + 16, height: r.height + 16 };
    });
    await pageCache4x.screenshot({
      path: path.join(rawDir, "crop_hero_cache_4x.png"),
      type: "png",
      clip: cacheBox,
      animations: "disabled",
    });
    await ctxCache4x.close();

    // 1C: Fresh empty session for Slide 3 (3x lossless Obsidian & Daylight split)
    const ctx1 = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    const page1 = await ctx1.newPage();
    await page1.goto(baseUrl, { waitUntil: "networkidle" });
    await page1.addStyleTag({ content: HIDE_CURSOR_CSS });
    await page1.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await page1.waitForTimeout(250);

    await page1.click("#skipGuidedDemoBtn");
    await page1.evaluate(() => {
      const el = document.getElementById("desktopApp");
      if (el) window.scrollTo({ top: Math.max(0, el.getBoundingClientRect().top + window.scrollY - 88), behavior: "instant" });
    });
    await parkCursor(page1);
    await page1.waitForTimeout(150);
    await page1.locator("#desktopApp").screenshot({ path: path.join(rawDir, "empty_dark.png"), type: "png", animations: "disabled" });
    await clipEl(page1, ".graph-stat-strip", path.join(rawDir, "crop_empty_kpis.png"), 4);

    // Same exact state in Daylight theme for Slide 3 diagonal split
    await page1.evaluate(() => window.OmniUI.applyTheme("daylight", true));
    await page1.waitForFunction(() => getComputedStyle(document.querySelector(".sb-studio-panel")).backgroundColor === "rgb(250, 248, 243)");
    await parkCursor(page1);
    await page1.waitForTimeout(150);
    await page1.locator("#desktopApp").screenshot({ path: path.join(rawDir, "empty_light.png"), type: "png", animations: "disabled" });
    await ctx1.close();

    // Context 2: Live 4-step demo flow for Slides 4 & 6 at 3x lossless PNG
    const ctx2 = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    const page2 = await ctx2.newPage();
    await page2.goto(baseUrl, { waitUntil: "networkidle" });
    await page2.addStyleTag({ content: HIDE_CURSOR_CSS });
    await page2.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await parkCursor(page2);

    await page2.click("#startGuidedDemoBtn");
    await page2.waitForSelector("#demoSummaryWrap:not(.hidden)", { timeout: 45000 });
    await page2.click("#tryOwnPromptBtn");

    // Paraphrase in Playground
    await page2.click("#presetParaphraseBtn");
    await page2.waitForFunction(() => {
      const badge = document.querySelector("#respCacheBadge")?.textContent || "";
      return badge.includes("L2 hit") || badge.includes("L1 exact") || badge.includes("Upstream");
    }, { timeout: 25000 });
    await page2.evaluate(() => {
      const el = document.getElementById("desktopApp");
      if (el) window.scrollTo({ top: Math.max(0, el.getBoundingClientRect().top + window.scrollY - 88), behavior: "instant" });
    });
    await parkCursor(page2);
    await page2.waitForTimeout(150);
    await page2.locator("#desktopApp").screenshot({ path: path.join(rawDir, "playground_dark.png"), type: "png", animations: "disabled" });
    await clipEl(page2, ".response-card", path.join(rawDir, "crop_l2_hit.png"), 2);

    // Compare tab
    await page2.click('.snav-item[data-tab="compare"]');
    await parkCursor(page2);
    await page2.waitForTimeout(150);
    await page2.locator("#desktopApp").screenshot({ path: path.join(rawDir, "compare_dark.png"), type: "png", animations: "disabled" });
    await clipEl(page2, "#compareResultsWrap .data-table-wrap", path.join(rawDir, "crop_compare_table.png"), 2);

    // Providers tab (Slide 6): simulate outage on Demo Fast (velocity_wafer_8b) so Open + Restore + banner is live
    await page2.click('.snav-item[data-tab="providers"]');
    await page2.waitForTimeout(200);
    const firstTripBtn = page2.locator('#view-providers button[data-op-prov="velocity_wafer_8b"][data-op-act="trip"]').first();
    if (await firstTripBtn.count()) {
      await firstTripBtn.click();
      await page2.waitForFunction(() => document.querySelector('#view-providers button[data-op-prov="velocity_wafer_8b"]')?.textContent?.trim() === "Restore", { timeout: 5000 });
      await page2.evaluate(() => document.getElementById("toastStack")?.remove());
    }
    await parkCursor(page2);
    await page2.waitForTimeout(150);
    await page2.locator("#desktopApp").screenshot({ path: path.join(rawDir, "providers_dark.png"), type: "png", animations: "disabled" });
    await clipEl(page2, "#view-providers .data-table-wrap", path.join(rawDir, "crop_providers_table.png"), 2);
    await clipEl(page2, "#desktopApp .app-titlebar", path.join(rawDir, "crop_session_topbar.png"), 2);

    // Reset session circuits back to 4/4 Healthy before capturing Slides 5 & 7
    await page2.click("#resetAllCircuitsBtn");
    await page2.waitForFunction(() => document.getElementById("appHealthy")?.textContent?.trim() === "4/4", { timeout: 5000 });
    await page2.waitForTimeout(150);
    const sessionCookies = await ctx2.cookies(baseUrl);
    await ctx2.close();

    // Context 3 (Slides 5 & 7): Serve live gateway through https://omniroute.cohire.works proxy
    // so both Connect snippets/URL AND Failover diff line show https://omniroute.cohire.works/v1 with 4/4 Healthy
    const ctxProd = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    if (sessionCookies.length) {
      await ctxProd.addCookies(
        sessionCookies.map((c) => ({
          name: c.name,
          value: c.value,
          domain: "omniroute.cohire.works",
          path: c.path || "/",
          httpOnly: c.httpOnly,
          secure: true,
        }))
      );
    }
    const cookieHeader = sessionCookies.map((c) => `${c.name}=${c.value}`).join("; ");
    await ctxProd.route(`${prodOrigin}/**`, async (route) => {
      try {
        const req = route.request();
        const targetUrl = req.url().replace(prodOrigin, baseUrl);
        const fwdHeaders = { ...req.headers() };
        delete fwdHeaders["host"];
        if (cookieHeader && !fwdHeaders["cookie"]) fwdHeaders["cookie"] = cookieHeader;
        const res = await fetch(targetUrl, {
          method: req.method(),
          headers: fwdHeaders,
          body: req.method() !== "GET" && req.method() !== "HEAD" ? req.postDataBuffer() : undefined,
        });
        const buf = Buffer.from(await res.arrayBuffer());
        const outHeaders = {};
        res.headers.forEach((v, k) => {
          if (k.toLowerCase() !== "content-encoding" && k.toLowerCase() !== "transfer-encoding") {
            outHeaders[k] = v;
          }
        });
        await route.fulfill({ status: res.status, headers: outHeaders, body: buf });
      } catch {
        try { await route.abort(); } catch {}
      }
    });

    const pageProd = await ctxProd.newPage();
    await pageProd.addInitScript(() => {
      localStorage.setItem("omniroute_demo_done", "1");
    });
    await pageProd.goto(`${prodOrigin}/ui`, { waitUntil: "networkidle" });
    await pageProd.addStyleTag({ content: HIDE_CURSOR_CSS });
    await pageProd.evaluate(() => window.OmniUI.applyTheme("obsidian", true));

    // Architecture chambers (Slide 5: Failover, Vector Cosine Wedge, Embedder) at 3x lossless PNG, cursor hidden
    await pageProd.evaluate(() => document.querySelector(".arch-chamber-primary")?.scrollIntoView({ behavior: "instant", block: "center" }));
    await parkCursor(pageProd);
    await pageProd.waitForTimeout(180);
    await pageProd.locator(".arch-chamber-primary").screenshot({ path: path.join(rawDir, "failover_dark.png"), type: "png", animations: "disabled" });
    await clipEl(pageProd, ".arch-chamber-primary .waterfall-panel", path.join(rawDir, "crop_failover_span.png"), 2);

    await pageProd.evaluate(() => {
      const card = document.getElementById("bentoCacheCard");
      card?.scrollIntoView({ behavior: "instant", block: "center" });
      card?.dispatchEvent(new Event("mouseenter"));
      document.getElementById("tabVector")?.click();
    });
    await pageProd.waitForFunction(() => document.getElementById("cacheSlideVector")?.classList.contains("active"), { timeout: 5000 });
    await parkCursor(pageProd);
    await pageProd.waitForTimeout(260);
    await pageProd.locator(".arch-chamber-secondary").screenshot({ path: path.join(rawDir, "cache_dark.png"), type: "png", animations: "disabled" });

    await pageProd.evaluate(() => document.querySelector(".embedder-grid")?.scrollIntoView({ behavior: "instant", block: "center" }));
    await parkCursor(pageProd);
    await pageProd.waitForTimeout(180);
    await pageProd.locator(".embedder-grid").screenshot({ path: path.join(rawDir, "embedder_cards.png"), type: "png", animations: "disabled" });

    // Connect tab (Slide 7) with 4/4 Healthy & live https://omniroute.cohire.works/v1
    await pageProd.click('.snav-item[data-tab="connect"]');
    await pageProd.waitForFunction(
      () =>
        document.getElementById("appHealthy")?.textContent?.trim() === "4/4" &&
        document.getElementById("sdkBaseUrlField")?.value === "https://omniroute.cohire.works/v1" &&
        document.getElementById("codeBlock")?.textContent?.includes("https://omniroute.cohire.works/v1"),
      { timeout: 8000 }
    );
    await pageProd.evaluate(async () => {
      await fetch("/healthz", { cache: "no-store" });
      await fetch("/v1/models", { cache: "no-store" });
    });
    await pageProd.click("#testConnectionBtn");
    await pageProd.waitForFunction(() => document.querySelector("#connectTestResult")?.textContent?.includes("Connected"), { timeout: 8000 });
    await pageProd.evaluate(() => {
      const el = document.getElementById("desktopApp");
      if (el) window.scrollTo({ top: Math.max(0, el.getBoundingClientRect().top + window.scrollY - 88), behavior: "instant" });
      const pre = document.querySelector("#view-connect .sdk-pre");
      if (pre) pre.scrollLeft = 0;
    });
    await parkCursor(pageProd);
    await pageProd.waitForTimeout(180);

    const scrollCheck = await pageProd.evaluate(() => {
      const pre = document.querySelector("#view-connect .sdk-pre");
      return pre ? { scrollLeft: pre.scrollLeft, scrollWidth: pre.scrollWidth, clientWidth: pre.clientWidth } : null;
    });
    console.log("Slide 7 Connect code box check:", JSON.stringify(scrollCheck));

    await pageProd.locator("#desktopApp").screenshot({ path: path.join(rawDir, "connect_dark.png"), type: "png", animations: "disabled" });
    await clipEl(pageProd, "#connectTestResult", path.join(rawDir, "crop_connect_probe.png"), 6);

    await ctxProd.unrouteAll({ behavior: "ignoreErrors" });
    await ctxProd.close();
    console.log("Captured 3x/4x lossless PNG assets cleanly into scripts/deck/assets/");
  } finally {
    if (browser) await browser.close();
    proc.kill("SIGTERM");
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
