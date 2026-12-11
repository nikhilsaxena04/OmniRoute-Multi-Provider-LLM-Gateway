import { chromium } from "playwright";
import { spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const binPath = path.join(repoRoot, "gateway", "omni-router");
const outDir = path.join(repoRoot, "docs", "shots");
const port = 18794;
const baseUrl = `http://127.0.0.1:${port}`;

async function waitForHealth(url, timeoutMs = 12000) {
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

async function captureTheme(browser, framerPage, theme) {
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
    colorScheme: theme,
  });
  const page = await ctx.newPage();

  await page.goto(baseUrl, { waitUntil: "networkidle" });
  await page.evaluate((t) => window.OmniUI.applyTheme(t, true), theme);
  await page.waitForTimeout(150);

  // Run the 4-step demo on a fresh session so every dashboard panel has real live data
  await page.click("#startGuidedDemoBtn");
  await page.waitForSelector("#demoSummaryWrap:not(.hidden)", { timeout: 35000 });
  await page.click("#tryOwnPromptBtn");

  // Run one live paraphrase in Playground so Playground displays a real L2 cached trace + green route graph
  await page.click("#presetParaphraseBtn");
  await page.waitForFunction(() => {
    const badge = document.querySelector("#respCacheBadge")?.textContent || "";
    return badge.includes("L2 hit") || badge.includes("L1 exact") || badge.includes("Upstream");
  }, { timeout: 20000 });
  await page.waitForTimeout(200);

  // 1. Hero (top of page, 1440x900)
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.waitForTimeout(150);
  const heroRaw = await page.screenshot({ clip: { x: 0, y: 0, width: 1440, height: 780 } });
  await frameShot(framerPage, heroRaw, path.join(outDir, `hero-${theme}.png`), theme);

  // 2. Failover feature block
  const failoverLoc = page.locator("#features .feature-card").nth(0);
  await failoverLoc.scrollIntoViewIfNeeded();
  const failoverRaw = await failoverLoc.screenshot();
  await frameShot(framerPage, failoverRaw, path.join(outDir, `failover-${theme}.png`), theme);

  // 3. Semantic cache angular-wedge feature block
  const cacheFeatureLoc = page.locator("#features .feature-card").nth(1);
  await cacheFeatureLoc.scrollIntoViewIfNeeded();
  const cacheRaw = await cacheFeatureLoc.screenshot();
  await frameShot(framerPage, cacheRaw, path.join(outDir, `cache-${theme}.png`), theme);

  // 4. Playground after demo
  await page.click('.snav-item[data-tab="playground"]');
  const appLoc = page.locator("#desktopApp");
  await appLoc.scrollIntoViewIfNeeded();
  await page.waitForTimeout(150);
  const playgroundRaw = await appLoc.screenshot();
  await frameShot(framerPage, playgroundRaw, path.join(outDir, `playground-${theme}.png`), theme);

  // 5. Compare results
  await page.click('.snav-item[data-tab="compare"]');
  await page.waitForTimeout(150);
  const compareRaw = await appLoc.screenshot();
  await frameShot(framerPage, compareRaw, path.join(outDir, `compare-${theme}.png`), theme);

  // 6. Providers
  await page.click('.snav-item[data-tab="providers"]');
  await page.waitForTimeout(150);
  const providersRaw = await appLoc.screenshot();
  await frameShot(framerPage, providersRaw, path.join(outDir, `providers-${theme}.png`), theme);

  // 7. Connect (with live Test connection result)
  await page.click('.snav-item[data-tab="connect"]');
  await page.click("#testConnectionBtn");
  await page.waitForSelector("#connectTestResult:not(.hidden)", { timeout: 5000 });
  await page.waitForTimeout(150);
  const connectRaw = await appLoc.screenshot();
  await frameShot(framerPage, connectRaw, path.join(outDir, `connect-${theme}.png`), theme);

  await ctx.close();

  // 8. Mobile Hero (390x844)
  const mCtx = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    colorScheme: theme,
  });
  const mPage = await mCtx.newPage();
  await mPage.goto(baseUrl, { waitUntil: "networkidle" });
  await mPage.evaluate((t) => window.OmniUI.applyTheme(t, true), theme);
  await mPage.waitForTimeout(150);
  const mobileHeroRaw = await mPage.screenshot({ clip: { x: 0, y: 0, width: 390, height: 844 } });
  await frameShot(framerPage, mobileHeroRaw, path.join(outDir, `hero-mobile-${theme}.png`), theme);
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
    browser = await chromium.launch();
    const framerCtx = await browser.newContext({ deviceScaleFactor: 2 });
    const framerPage = await framerCtx.newPage();

    await captureTheme(browser, framerPage, "dark");
    await captureTheme(browser, framerPage, "light");

    await framerCtx.close();
    console.log("Captured all framed screenshots to docs/shots/");
  } finally {
    if (browser) await browser.close();
    proc.kill("SIGTERM");
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
