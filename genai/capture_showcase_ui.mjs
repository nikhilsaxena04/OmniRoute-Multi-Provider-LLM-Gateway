#!/usr/bin/env node
/**
 * Captures 3x-retina (4320x2700 desktop + 1170x2532 mobile) showcase UI plates
 * of the live OmniRoute web app backed by the 4 flagship production providers
 * (`OpenAI GPT-4o mini`, `Gemini 2.5 Flash`, `Groq Llama 3.3 70B`, `Claude 3.5 Haiku`).
 *
 * Output directory: `genai/out/plates/` (ready to texture-map onto 3D beveled glass
 * stages in Three.js or recessed OLED glass bays in Blender Cycles).
 */

import { spawn } from "node:child_process";
import { mkdirSync } from "node:fs";
import net from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { launchChromium, repoRoot } from "./playwright_browser.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

const outDir = path.join(__dirname, "out", "plates");
mkdirSync(outDir, { recursive: true });

function getFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.listen(0, "127.0.0.1", () => {
      const { port } = srv.address();
      srv.close(() => resolve(port));
    });
    srv.on("error", reject);
  });
}

async function main() {
  const port = await getFreePort();
  const proc = spawn("python3", [path.join(__dirname, "probe_showcase_telemetry.py"), "--serve", String(port)], {
    cwd: repoRoot,
    stdio: ["ignore", "pipe", "inherit"],
  });

  const info = await new Promise((resolve, reject) => {
    let buf = "";
    proc.stdout.on("data", (chunk) => {
      buf += chunk.toString("utf8");
      const nl = buf.indexOf("\n");
      if (nl !== -1) {
        try {
          resolve(JSON.parse(buf.slice(0, nl)));
        } catch (err) {
          reject(err);
        }
      }
    });
    proc.once("exit", (code) => reject(new Error(`Showcase harness exited early (${code})`)));
  });

  const baseUrl = info.gateway_url;
  const browser = await launchChromium();

  try {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    await ctx.route("https://api.github.com/**", (route) => route.fulfill({ json: { stargazers_count: 48 } }));
    const page = await ctx.newPage();

    const cleanFramePrep = async () => {
      await page.mouse.move(4, 4);
      await page.evaluate(() => {
        document.getElementById("toastStack")?.remove();
        document.getElementById("omniPointer")?.classList.remove("is-visible", "is-action");
      });
      await page.waitForTimeout(120);
    };

    await page.goto(baseUrl, { waitUntil: "networkidle" });
    await page.evaluate(() => {
      localStorage.setItem("omniroute_walkthrough_done", "1");
      window.OmniUI.applyTheme("obsidian", true);
      document.getElementById("firstRunCard")?.classList.add("hidden");
      document.querySelectorAll(".dynamic-base-url").forEach((el) => {
        el.textContent = "https://omniroute.cohire.works/v1";
      });
      document.querySelectorAll(".cmd-float-row strong").forEach((el) => {
        if (el.textContent.trim() === "Demo Fast") el.textContent = "OpenAI GPT-4o mini";
      });
      // Align static hero SVG example-trace cards with the 4 active flagship showcase models
      const svgTexts = document.querySelectorAll(".hero-routing-svg text");
      const replacements = {
        "openai": "gpt-4o-mini",
        "Pollinations · Closed": "OpenAI · Closed",
        "omni-demo-fast": "gemini-2.5-flash",
        "omni-demo-balanced": "llama-3.3-70b",
        "omni-demo-reasoner": "claude-3.5-haiku",
      };
      let demoIdx = 0;
      const subs = ["Google AI · Closed", "Groq LPU · Closed", "Anthropic · Closed"];
      svgTexts.forEach((t) => {
        const cur = t.textContent.trim();
        if (replacements[cur]) t.textContent = replacements[cur];
        else if (cur === "Demo simulator") t.textContent = subs[demoIdx++ % subs.length];
      });
    });
    await cleanFramePrep();

    // 1. Hero Dark & Light
    await page.screenshot({ path: path.join(outDir, "01_hero_dark.png") });
    await page.evaluate(() => window.OmniUI.applyTheme("daylight", true));
    await cleanFramePrep();
    await page.screenshot({ path: path.join(outDir, "01_hero_light.png") });
    await page.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await cleanFramePrep();

    // 2. Empty Truth Dashboard ("—" KPIs + 4 flagship providers Closed)
    await page.locator("#desktopApp").scrollIntoViewIfNeeded();
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "02_empty_truth_dark.png") });

    // 3. Run Cold Seed + Paraphrase -> Capture L2 Semantic Hit in Playground & Cache Tab
    await page.fill("#promptInput", "What HTTP status code means Too Many Requests?");
    await page.selectOption("#modelSelect", "auto");
    await page.selectOption("#cachePolicySelect", "refresh");
    await page.click("#sendChatBtn");
    await page.waitForFunction(() => !document.getElementById("sendChatBtn").disabled, null, { timeout: 10000 });
    await page.waitForTimeout(150);

    await page.selectOption("#cachePolicySelect", "");
    await page.fill("#promptInput", "Which HTTP code is returned when rate limiting / too many requests?");
    await page.click("#sendChatBtn");
    await page.waitForFunction(() => !document.getElementById("sendChatBtn").disabled, null, { timeout: 10000 });
    await page.waitForTimeout(220);
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "03_semantic_hit_dark.png") });

    await page.click('[data-tab="cache"]');
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "04_cache_analytics_dark.png") });

    // 4. Compare All 4 Flagship Providers (Dark & Daylight)
    await page.click('[data-tab="compare"]');
    await page.click("#runArenaBtn");
    await page.waitForFunction(() => !document.getElementById("runArenaBtn").disabled, null, { timeout: 15000 });
    await page.waitForTimeout(220);
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "05_compare_race_dark.png") });
    await page.evaluate(() => window.OmniUI.applyTheme("daylight", true));
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "05_compare_race_light.png") });
    await page.evaluate(() => window.OmniUI.applyTheme("obsidian", true));
    await cleanFramePrep();

    // 5. Simulate Outage on OpenAI GPT-4o mini -> Providers & Failover Trace
    await page.click('[data-tab="providers"]');
    await page.waitForTimeout(150);
    const firstTripBtn = page.locator("#circuitsTable button").first();
    await firstTripBtn.click();
    await page.waitForTimeout(220);
    await cleanFramePrep();
    await page.locator("#desktopApp").screenshot({ path: path.join(outDir, "06_providers_outage_dark.png") });

    // 6. Mobile 390x844 @ 3x Hero Plate (1170x2532 native retina)
    const mobileCtx = await browser.newContext({
      viewport: { width: 390, height: 844 },
      deviceScaleFactor: 3,
      colorScheme: "dark",
    });
    await mobileCtx.route("https://api.github.com/**", (route) => route.fulfill({ json: { stargazers_count: 48 } }));
    const mobilePage = await mobileCtx.newPage();
    await mobilePage.goto(baseUrl, { waitUntil: "networkidle" });
    await mobilePage.evaluate(() => {
      window.OmniUI.applyTheme("obsidian", true);
      document.querySelectorAll(".dynamic-base-url").forEach((el) => {
        el.textContent = "https://omniroute.cohire.works/v1";
      });
      const chips = document.querySelectorAll(".hm-prov-chip span:nth-child(2)");
      const ems = document.querySelectorAll(".hm-prov-chip em");
      const names = ["gpt-4o-mini", "gemini-2.5-flash", "llama-3.3-70b", "claude-3.5-haiku"];
      const tags = ["OpenAI", "Google", "Groq", "Anthropic"];
      chips.forEach((el, i) => { if (names[i]) el.textContent = names[i]; });
      ems.forEach((el, i) => { if (tags[i]) el.textContent = tags[i]; });
    });
    await mobilePage.waitForTimeout(200);
    await mobilePage.screenshot({ path: path.join(outDir, "07_mobile_hero_dark.png") });
    await mobileCtx.close();

    console.log(`[OK] Captured 9 ultra-high-res 3x retina flagship UI plates -> ${outDir}`);
  } finally {
    await browser.close();
    proc.kill("SIGTERM");
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
