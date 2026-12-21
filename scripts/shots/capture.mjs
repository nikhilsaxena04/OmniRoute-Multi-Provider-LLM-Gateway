import { chromium } from "playwright";
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const binPath = path.join(repoRoot, "gateway", "omni-router");
const outDir = process.env.OMNIROUTE_SHOTS_DIR || path.join(repoRoot, "docs", "shots");
const deckDir = path.join(repoRoot, "scripts", "deck");
const port = 18794;
const baseUrl = `http://127.0.0.1:${port}`;

async function waitForHealth(url, timeoutMs = 12000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(`${url}/healthz`);
      if (res.ok) return;
    } catch { }
    await new Promise((r) => setTimeout(r, 150));
  }
  throw new Error("Server did not become healthy in time");
}

async function frameShot(framerPage, rawBuffer, outPath, theme) {
  const b64 = rawBuffer.toString("base64");
  const bgGradient =
    theme === "light"
      ? "linear-gradient(135deg, #f8efe9 0%, #f5f5f7 52%, #fbe8de 100%)"
      : "linear-gradient(135deg, #1b110e 0%, #0d0f14 55%, #23120d 100%)";
  const shadow =
    theme === "light"
      ? "0 20px 56px rgba(17, 24, 39, 0.16)"
      : "0 24px 64px rgba(0, 0, 0, 0.55)";

  await framerPage.setContent(`
    <!DOCTYPE html>
    <html>
      <body style="margin:0;padding:64px;display:inline-flex;align-items:center;justify-content:center;background:${bgGradient};">
        <img src="data:image/png;base64,${b64}"
          style="display:block;border-radius:12px;box-shadow:${shadow};max-width:none;" />
      </body>
    </html>
  `);

  const box = await framerPage.locator("body").boundingBox();
  await framerPage.setViewportSize({
    width: Math.ceil(box.width),
    height: Math.ceil(box.height),
  });
  await framerPage.locator("body").screenshot({ path: outPath });
}

// Keep the mobile screen at native 2x for print. The regular gallery frame adds
// padding and scales the same pixels a second time.
async function capturePlayground(page, label) {
  await page.click("#skipGuidedDemoBtn");
  for (const id of ["#presetAskBtn", "#presetParaphraseBtn"]) {
    const reply = page.waitForResponse(r => r.url() === baseUrl + "/v1/chat/completions");
    await page.click(id);
    const response = await reply;
    if (!response.ok()) throw Error("Playground request failed");
    await page.waitForFunction(() => !document.querySelector("#sendChatBtn").disabled);
  }
  await page.waitForFunction(() => document.querySelector("#respCacheBadge").textContent.includes("cos 0.91"));
  await page.evaluate(() => document.fonts.ready);
  const selector = label === "dark" ? "#playgroundStudioPane" : "#playgroundGraphPane";
  const top = 72;
  for (const width of [360, 390]) {
    await page.setViewportSize({width, height:844});
    const pane = page.locator(selector);
    await pane.scrollIntoViewIfNeeded();
    const tabs = page.locator(".mobile-bottom-bar");
    await tabs.waitFor({state:"visible"});
    const height = Math.ceil(top + (await pane.boundingBox()).height + 12 + (await tabs.boundingBox()).height);
    await page.setViewportSize({width, height});
    await pane.evaluate((el, top) => {
      window.scrollBy({top:el.getBoundingClientRect().top - top, behavior:"instant"});
    }, top);
    await page.waitForTimeout(450);
    const box = await pane.boundingBox();
    if (box.y + box.height > (await tabs.boundingBox()).y || box.y < 55)
      throw Error("Mobile navigation overlaps the Playground pane");
    const actual = await page.evaluate(() => document.documentElement.scrollWidth);
    if (actual > width) throw Error(`Horizontal overflow at ${width}px (${actual}px)`);
    console.log(`${label} Playground • ${width}px viewport • ${actual}px document`);
  }
  await page.screenshot({
    path: path.join(deckDir, "screenshots", `playground_mobile_${label}.png`),
    animations:"disabled",
  });
}

async function captureTheme(browser, framerPage, label) {
  const theme = label === "light" ? "daylight" : "obsidian";
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
    colorScheme: label,
  });
  const page = await ctx.newPage();

  await page.goto(baseUrl, { waitUntil: "networkidle" });
  await page.evaluate((t) => window.OmniUI.applyTheme(t, true), theme);
  await page.waitForTimeout(250);

  // Run the 4-step demo on a fresh session so every dashboard panel has real live data
  await page.click("#startGuidedDemoBtn");
  await page.waitForSelector("#demoSummaryWrap:not(.hidden)", { timeout: 35000 });
  await page.click("#tryOwnPromptBtn");

  // Run one live paraphrase in Playground so Playground displays a real L2 cached trace + green route graph
  await page.click("#presetParaphraseBtn");
  await page.waitForFunction(() => {
    const badge = document.querySelector("#respCacheBadge")?.textContent || "";
    return badge.includes("L2 semantic hit") || badge.includes("L2 hit") || badge.includes("L1 exact") || badge.includes("Upstream");
  }, { timeout: 20000 });
  await page.waitForTimeout(250);

  // 1. Hero (top of page, 1440x900)
  await page.evaluate(() => window.scrollTo({ top: 0, behavior: "instant" }));
  await page.waitForTimeout(350);
  const heroRaw = await page.screenshot({ clip: { x: 0, y: 0, width: 1440, height: 780 }, animations: "disabled" });
  await frameShot(framerPage, heroRaw, path.join(outDir, `hero-${label}.png`), label);

  // 2. Failover bento chamber
  await page.evaluate(() => document.querySelector(".arch-chamber-primary")?.scrollIntoView({ behavior: "instant", block: "center" }));
  await page.waitForTimeout(200);
  const failoverRaw = await page.locator(".arch-chamber-primary").screenshot({ animations: "disabled" });
  await frameShot(framerPage, failoverRaw, path.join(outDir, `failover-${label}.png`), label);

  // 3. Semantic cache angular-wedge bento chamber
  await page.click('button[data-cache-view="vector"]');
  await page.evaluate(() => document.querySelector(".arch-chamber-secondary")?.scrollIntoView({ behavior: "instant", block: "center" }));
  await page.waitForTimeout(250);
  const cacheRaw = await page.locator(".arch-chamber-secondary").screenshot({ animations: "disabled" });
  await frameShot(framerPage, cacheRaw, path.join(outDir, `cache-${label}.png`), label);

  // 4. Playground after demo
  await page.click('.snav-item[data-tab="playground"]');
  await page.waitForTimeout(350);
  await page.evaluate(() => {
    const el = document.getElementById("desktopApp");
    if (el) window.scrollTo({ top: Math.max(0, el.getBoundingClientRect().top + window.scrollY - 96), behavior: "instant" });
  });
  await page.waitForTimeout(150);
  const appLoc = page.locator("#desktopApp");
  const playgroundRaw = await appLoc.screenshot({ animations: "disabled" });
  await frameShot(framerPage, playgroundRaw, path.join(outDir, `playground-${label}.png`), label);

  // 5. Compare results
  await page.click('.snav-item[data-tab="compare"]');
  await page.waitForTimeout(200);
  const compareRaw = await appLoc.screenshot({ animations: "disabled" });
  await frameShot(framerPage, compareRaw, path.join(outDir, `compare-${label}.png`), label);

  // 6. Providers
  await page.click('.snav-item[data-tab="providers"]');
  await page.waitForTimeout(200);
  const providersRaw = await appLoc.screenshot({ animations: "disabled" });
  await frameShot(framerPage, providersRaw, path.join(outDir, `providers-${label}.png`), label);

  // 7. Connect (with live Test connection result)
  await page.click('.snav-item[data-tab="connect"]');
  await page.click("#testConnectionBtn");
  await page.waitForFunction(() => document.querySelector("#connectTestResult")?.textContent?.includes("Connected"), { timeout: 5000 });
  await page.waitForTimeout(200);
  const connectRaw = await appLoc.screenshot({ animations: "disabled" });
  await frameShot(framerPage, connectRaw, path.join(outDir, `connect-${label}.png`), label);

  await ctx.close();

  // 8. Mobile Hero (390x844)
  const mCtx = await browser.newContext({
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
    deviceScaleFactor: 2,
    colorScheme: label,
  });
  const mPage = await mCtx.newPage();
  if (process.env.OMNIROUTE_DECK_SHOTS) {
    const fontCSS = fs.readFileSync(path.join(deckDir, "fonts.css"), "utf8")
      .replace(/\.\/fonts\/([^']+\.ttf)/g, (_, font) =>
        "data:font/ttf;base64," + fs.readFileSync(path.join(deckDir, "fonts", font)).toString("base64"));
    await mPage.route("https://fonts.googleapis.com/**", route =>
      route.fulfill({contentType:"text/css", body:fontCSS}));
  }
  await mPage.goto(baseUrl, { waitUntil: "networkidle" });
  await mPage.evaluate((t) => window.OmniUI.applyTheme(t, true), theme);
  await mPage.waitForTimeout(250);
  const mobileHeroRaw = await mPage.screenshot({ clip: { x: 0, y: 0, width: 390, height: 844 }, animations: "disabled" });
  await frameShot(framerPage, mobileHeroRaw, path.join(outDir, `hero-mobile-${label}.png`), label);
  if (process.env.OMNIROUTE_DECK_SHOTS) await capturePlayground(mPage, label);
  await mCtx.close();
}

async function main() {
  fs.mkdirSync(outDir, { recursive: true });
  const proc = spawn(binPath, [], {
    cwd: path.join(repoRoot, "gateway"),
    env: { ...process.env, DEMO_MODE: "true", GATEWAY_PORT: String(port) },
    stdio: ["ignore", "pipe", "pipe"],
  });

  let browser;
  try {
    await waitForHealth(baseUrl);
    browser = await chromium.launch({executablePath:process.env.OMNIROUTE_CHROMIUM_EXECUTABLE});
    const framerCtx = await browser.newContext({ deviceScaleFactor: 2 });
    const framerPage = await framerCtx.newPage();

    await captureTheme(browser, framerPage, "dark");
    await captureTheme(browser, framerPage, "light");

    await framerCtx.close();
    console.log(`Captured all framed screenshots to ${outDir}`);
  } finally {
    if (browser) await browser.close();
    proc.kill("SIGTERM");
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});

