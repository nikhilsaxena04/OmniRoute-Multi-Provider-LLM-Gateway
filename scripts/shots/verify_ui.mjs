import { chromium } from "playwright";
import { spawn } from "node:child_process";
import { copyFileSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../..");
const binPath = path.join(repoRoot, "gateway", "omni-router");
const port = 18791;
const baseUrl = `http://127.0.0.1:${port}`;

async function waitForHealth(url, timeoutMs = 10000) {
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

function assert(cond, msg) {
  if (!cond) throw new Error(`ASSERTION FAILED: ${msg}`);
}

async function main() {
  // Keep the browser checks deterministic, even if the developer has live keys configured.
  let liveCalls = 0;
  const upstream = createServer((req, res) => {
    liveCalls++;
    req.resume();
    res.writeHead(429, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ error: { message: "Fixture upstream rate limited" } }));
  });
  await new Promise((resolve, reject) => upstream.once("error", reject).listen(0, "127.0.0.1", resolve));
  const dir = mkdtempSync(path.join(tmpdir(), "omniroute-ui-"));
  for (const file of ["routing.yaml", "pricing.yaml", "cache.yaml"]) {
    copyFileSync(path.join(repoRoot, "gateway", "config", file), path.join(dir, file));
  }
  writeFileSync(path.join(dir, "providers.yaml"), JSON.stringify({
    providers: {
      pollinations_live: {
        type: "openai", model: "fixture", auth_required: false,
        base_url: `http://127.0.0.1:${upstream.address().port}/openai`,
      },
      velocity_wafer_8b: { type: "demo", model: "omni-demo-fast", simulated_latency_ms: 12 },
      flash_lite_v2: { type: "demo", model: "omni-demo-balanced", simulated_latency_ms: 25 },
    },
  }));
  const proc = spawn(binPath, [], {
    cwd: dir,
    env: {
      DEMO_MODE: "true", GATEWAY_PORT: String(port), OMNIROUTE_CONFIG_DIR: dir,
      CACHE_EMBEDDING_PROVIDER: "local", CACHE_BACKEND: "memory", STATS_FILE: path.join(dir, "stats.json"),
    },
    stdio: ["ignore", "pipe", "pipe"],
  });

  let browser;
  try {
    await Promise.race([
      waitForHealth(baseUrl),
      new Promise((_, reject) => {
        proc.once("error", reject);
        proc.once("exit", (code) => reject(new Error(`Gateway exited before browser checks (code ${code})`)));
      }),
    ]);
    const executablePath = process.env.OMNIROUTE_CHROMIUM_EXECUTABLE;
    browser = await chromium.launch(executablePath ? { executablePath } : {});

    // --- Context A (Desktop 1440x900) ---
    const ctxA = await browser.newContext({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2 });
    await ctxA.route("https://api.github.com/**", (route) => route.fulfill({ json: {} }));
    const pageA = await ctxA.newPage();
    const errorsA = [];
    pageA.on("pageerror", (e) => errorsA.push(e.message));
    pageA.on("console", (msg) => {
      if (msg.type() === "error") errorsA.push(msg.text());
    });

    await pageA.goto(baseUrl, { waitUntil: "domcontentloaded" });

    // 1. No horizontal scroll on desktop
    const desktopOverflow = await pageA.evaluate(() => document.documentElement.scrollWidth > window.innerWidth);
    assert(!desktopOverflow, "Desktop 1440px has horizontal overflow");

    // 2. Nav does not overlap hero title or scrolled app titlebar
    const navOverlap = await pageA.evaluate(() => {
      const nav = document.querySelector(".top-nav-capsule")?.getBoundingClientRect();
      const title = document.querySelector(".hero-title")?.getBoundingClientRect();
      return nav && title ? nav.bottom > title.top + 2 : false;
    });
    assert(!navOverlap, "Floating nav overlaps hero headline");

    await pageA.locator("#console").scrollIntoViewIfNeeded();
    await pageA.waitForTimeout(250);
    const consoleNavOverlap = await pageA.evaluate(() => {
      const nav = document.querySelector(".top-nav-capsule")?.getBoundingClientRect();
      const appBar = document.querySelector(".app-titlebar")?.getBoundingClientRect();
      return nav && appBar ? nav.bottom > appBar.top + 2 : false;
    });
    assert(!consoleNavOverlap, "Floating nav overlaps desktop app titlebar when jumped to #console");

    // 3. Initial truth state ("—" before any requests)
    const proof = pageA.locator("#publicProofStrip");
    await proof.waitFor({ state: "visible" });
    assert((await proof.locator("strong").allTextContents()).every((value) => value.trim() === "—"),
      "Fresh public stats should show em dashes");
    const initHit = await pageA.textContent("#appHitRate");
    const initSaved = await pageA.textContent("#appSaved");
    assert(initHit.trim() === "—", `Expected initial hit rate '—', got ${initHit}`);
    assert(initSaved.trim() === "—", `Expected initial saved '—', got ${initSaved}`);

    // 4. Compare empty state has no chart visible
    await pageA.click('.snav-item[data-tab="compare"]');
    const sparkHidden = await pageA.locator("#sparklineBox").evaluate((el) => el.classList.contains("hidden"));
    assert(sparkHidden, "Compare sparkline must be hidden before first run");

    // 5. Compare the guided demo against the real request and response headers.
    const chats = [];
    pageA.on("response", (response) => {
      if (response.url() !== baseUrl + "/v1/chat/completions") return;
      const req = response.request();
      chats.push({
        messages: req.postDataJSON().messages,
        directive: req.headers()["x-omniroute-cache"],
        threshold: req.headers()["x-omniroute-cache-threshold"],
        outcome: response.headers()["x-omniroute-cache"],
      });
    });
    await pageA.click("#navOpenDemoBtn");
    await pageA.waitForSelector("#demoSummaryWrap:not(.hidden)", { timeout: 35000 });
    const summaryText = await pageA.textContent("#demoSummaryGrid");
    assert(!summaryText.includes("NaN") && summaryText.includes("ms"), `Unexpected summary: ${summaryText}`);

    assert(chats.length === 3 && chats.every(({ messages }) => messages.length === 1 && messages[0].role === "user"),
      "Guided chat must send a single user question for semantic eligibility");
    assert(chats[0].directive === "refresh" && chats[0].outcome === "BYPASS", "Seed must refresh the cache");
    assert(chats[1].outcome === "SEMANTIC_HIT" && chats[2].directive === "bypass", "Unexpected replay or circuit test");
    assert(summaryText.includes("Fresh answer · refresh") && summaryText.includes("L2 semantic hit") &&
      summaryText.includes("cos 0.91") && summaryText.includes("Failover →"), summaryText);

    assert(liveCalls === 0, "The guided demo should use the simulators only");
    await pageA.waitForFunction(() => Number(document.querySelector("#pubReqCount")?.textContent) > 0);

    // Dismiss demo into Playground & verify logs drawer + Cmd+K + Escape
    await pageA.click("#tryOwnPromptBtn");
    await pageA.click("#logsToggleBtn");
    const logsOpen = await pageA.locator("#logsDrawer").evaluate((el) => !el.classList.contains("is-closed"));
    assert(logsOpen, "Logs drawer should open on click");
    await pageA.keyboard.press("Escape");
    const logsClosed = await pageA.locator("#logsDrawer").evaluate((el) => el.classList.contains("is-closed"));
    assert(logsClosed, "Escape should close Logs drawer");

    await pageA.keyboard.press("Control+k");
    const cmdkVisible = await pageA.locator("#cmdkModal").evaluate((el) => !el.classList.contains("hidden"));
    assert(cmdkVisible, "Ctrl+K should open command palette");
    await pageA.keyboard.press("Escape");
    const cmdkClosed = await pageA.locator("#cmdkModal").evaluate((el) => el.classList.contains("hidden"));
    assert(cmdkClosed, "Escape should close command palette");

    const runPreset = async (button, expectedBadge) => {
      const posted = pageA.waitForResponse((response) => response.url() === baseUrl + "/v1/chat/completions");
      await pageA.click(button);
      await posted;
      await pageA.waitForFunction((text) => document.querySelector("#respCacheBadge").textContent.includes(text), expectedBadge);
    };
    await runPreset("#presetAskBtn", "L1 exact hit");
    await pageA.locator("#tauSlider").evaluate((slider) => {
      slider.value = "0.50";
      slider.dispatchEvent(new Event("input", { bubbles: true }));
    });
    assert((await pageA.textContent("#tauVal")).trim() === "0.50", "Slider should allow 0.50");
    await runPreset("#presetParaphraseBtn", "L2 semantic hit");
    assert(chats.at(-1).outcome === "SEMANTIC_HIT" && Number(chats.at(-1).threshold) === 0.50, "Low threshold must reach chat endpoint");
    await runPreset("#presetOutageBtn", "Failover (1)");
    await pageA.waitForFunction(() => !document.querySelector("#presetOutageBtn").disabled);
    assert(liveCalls === 0, "Playground presets should stay in the demo pool");

    await pageA.click('.snav-item[data-tab="compare"]');
    await pageA.check("#compareIncludeLive");
    const comparison = pageA.waitForResponse((response) => response.url() === baseUrl + "/v1/compare");
    await pageA.click("#runArenaBtn");
    const compareBody = await (await comparison).json();
    assert(compareBody.results.some((row) => row.provider === "pollinations_live" && row.error?.includes("429")),
      "Explicit live comparison must report the upstream error alongside successful simulators");
    await pageA.getByText("pollinations_live returned HTTP 429:", { exact: false }).waitFor({ state: "attached" });
    assert(liveCalls === 1, "Explicit comparison should call the live fixture once");
    await pageA.uncheck("#compareIncludeLive");

    // Explicit keyless live inference in Playground surfaces a real upstream failure cleanly.
    await pageA.click('.snav-item[data-tab="playground"]');
    await pageA.selectOption("#modelSelect", "omniroute/keyless");
    assert(await pageA.locator("#modelSelect").inputValue() === "omniroute/keyless",
      "Playground model selector must support the keyless live route");
    await pageA.fill("#promptInput", "Why is the sky blue?");
    const liveResponse = pageA.waitForResponse((response) => response.url() === baseUrl + "/v1/chat/completions");
    await pageA.click("#sendChatBtn");
    const liveBody = await (await liveResponse).text();
    assert(liveBody.includes("HTTP 429") && liveBody.includes("stream_error") &&
      !liveBody.includes("delta"), "Live chat should surface the upstream error without scripted text");
    await pageA.getByText("Live request failed", { exact: true }).first().waitFor();
    assert(liveCalls === 2, "Keyless chat must attempt the live fixture");


    // 6. Test Connect tab "Test connection"
    await pageA.click('.snav-item[data-tab="connect"]');
    await pageA.click("#testConnectionBtn");
    await pageA.waitForFunction(() => document.querySelector("#connectTestResult")?.textContent?.includes("Connected"), { timeout: 5000 });
    const connText = await pageA.textContent("#connectTestResult");
    assert(connText.includes("Connected"), `Expected Connected in test result, got ${connText}`);

    // 7. Two-session isolation: trip velocity_wafer_8b in A, verify B stays Closed
    await pageA.click('.snav-item[data-tab="providers"]');
    await pageA.click('button[data-op-prov="velocity_wafer_8b"][data-op-act="trip"]');
    await pageA.waitForFunction(() => {
      const btn = document.querySelector('button[data-op-prov="velocity_wafer_8b"]');
      return btn && btn.getAttribute("data-op-act") === "reset";
    });

    const ctxB = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    await ctxB.route("https://api.github.com/**", (route) => route.fulfill({ json: {} }));
    const pageB = await ctxB.newPage();
    await pageB.goto(baseUrl, { waitUntil: "domcontentloaded" });
    await pageB.click('.snav-item[data-tab="providers"]');
    const bAct = await pageB.getAttribute('button[data-op-prov="velocity_wafer_8b"]', "data-op-act");
    assert(bAct === "trip", `Expected session B velocity_wafer_8b to remain Closed (action=trip), got ${bAct}`);
    // A higher threshold must show a genuine miss without a score or savings.
    await pageB.evaluate(() => {
      const slider = document.querySelector("#tauSlider");
      slider.value = "0.98";
      slider.dispatchEvent(new Event("input", { bubbles: true }));
    });
    await pageB.click("#startGuidedDemoBtn");
    await pageB.waitForSelector("#demoSummaryWrap:not(.hidden)", { timeout: 35000 });
    const miss = await pageB.textContent("#demoSummaryGrid");
    assert(miss.includes("Upstream miss") && !/L2 semantic hit|cos [0-9]|estimated savings/.test(miss), miss);
    await ctxB.close();
    await pageA.click('button[data-op-prov="velocity_wafer_8b"][data-op-act="reset"]');
    await pageA.waitForSelector('button[data-op-prov="velocity_wafer_8b"][data-op-act="trip"]');

    // 8. Check theme switching (Obsidian <-> Daylight) & WCAG AA contrast
    const beforeTheme = await pageA.getAttribute("html", "data-theme");
    await pageA.click("#topThemeBtn");
    const toggledTheme = await pageA.getAttribute("html", "data-theme");
    assert(toggledTheme !== beforeTheme, `Expected theme to toggle from ${beforeTheme}, got ${toggledTheme}`);
    await pageA.click("#topThemeBtn");
    const restoredTheme = await pageA.getAttribute("html", "data-theme");
    assert(restoredTheme === beforeTheme, `Expected theme to toggle back to ${beforeTheme}, got ${restoredTheme}`);

    // Programmatic contrast & accessibility check in both obsidian and daylight
    for (const t of ["obsidian", "daylight"]) {
      await pageA.evaluate((theme) => window.OmniUI.applyTheme(theme, true), t);
      await pageA.waitForTimeout(380);
      const contrastReport = await pageA.evaluate(() => {
        function parseRgb(str) {
          const m = str.match(/rgba?\((\d+),\s*(\d+),\s*(\d+)/);
          return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : null;
        }
        function luminance([r, g, b]) {
          const a = [r, g, b].map((v) => {
            v /= 255;
            return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
          });
          return 0.2126 * a[0] + 0.7152 * a[1] + 0.0722 * a[2];
        }
        function ratio(c1, c2) {
          const l1 = luminance(c1);
          const l2 = luminance(c2);
          return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
        }
        const bodyBg = parseRgb(getComputedStyle(document.body).backgroundColor);
        const bodyFg = parseRgb(getComputedStyle(document.body).color);
        const mutedEl = document.querySelector(".hero-sub");
        const mutedFg = parseRgb(getComputedStyle(mutedEl).color);
        const primaryBtn = document.querySelector("#navOpenDemoBtn");
        const btnBg = parseRgb(getComputedStyle(primaryBtn).backgroundColor);
        const btnFg = parseRgb(getComputedStyle(primaryBtn).color);
        return {
          bodyRatio: ratio(bodyFg, bodyBg),
          mutedRatio: ratio(mutedFg, bodyBg),
          btnRatio: ratio(btnFg, btnBg),
        };
      });
      assert(contrastReport.bodyRatio >= 4.5, `${t} body contrast too low: ${contrastReport.bodyRatio}`);
      assert(contrastReport.mutedRatio >= 4.5, `${t} muted contrast too low: ${contrastReport.mutedRatio}`);
      assert(contrastReport.btnRatio >= 4.5, `${t} primary btn contrast too low: ${contrastReport.btnRatio}`);
    }

    assert(errorsA.length === 0, `Console/page errors detected: ${errorsA.join(" | ")}`);
    await ctxA.close();

    // --- Mobile Context (390x844) ---
    const ctxM = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, colorScheme: "dark" });
    await ctxM.route("https://api.github.com/**", (route) => route.fulfill({ json: {} }));
    const pageM = await ctxM.newPage();
    const errorsM = [];
    pageM.on("pageerror", (e) => errorsM.push(e.message));
    await pageM.goto(baseUrl, { waitUntil: "domcontentloaded" });

    const mobileOverflow = await pageM.evaluate(() => document.documentElement.scrollWidth > 390);
    assert(!mobileOverflow, "Mobile 390px has horizontal page overflow");

    await pageM.locator("#console").scrollIntoViewIfNeeded();
    await pageM.waitForTimeout(250);
    const bottomBarVisible = await pageM.locator(".mobile-bottom-bar").isVisible();
    assert(bottomBarVisible, "Mobile bottom tab bar must be visible at 390px inside console");

    await pageM.click('.mnav-btn[data-tab="cache"]');
    const cacheVisible = await pageM.locator("#view-cache").evaluate((el) => el.classList.contains("active"));
    assert(cacheVisible, "Mobile bottom bar should switch to Cache view");
    await pageM.evaluate(() => window.OmniUI.applyTheme("daylight", true));
    assert(await pageM.evaluate(() => document.documentElement.scrollWidth <= 390),
      "Mobile Daylight should have no horizontal overflow");

    assert(errorsM.length === 0, `Mobile page errors: ${errorsM.join(" | ")}`);
    await ctxM.close();

    console.log("ALL_UI_VERIFICATION_PASSED");
  } finally {
    if (browser) await browser.close();
    if (proc.exitCode === null && proc.signalCode === null) {
      await new Promise((resolve) => {
        proc.once("exit", resolve);
        proc.kill("SIGTERM");
      });
    }
    await new Promise((resolve) => upstream.close(resolve));
    rmSync(dir, { recursive: true, force: true });
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
