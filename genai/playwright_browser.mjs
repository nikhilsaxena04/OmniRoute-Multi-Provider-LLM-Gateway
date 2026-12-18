/**
 * Zero-friction Playwright Chromium launcher for OmniRoute GenAI rendering.
 * Resolves Playwright from `scripts/shots/node_modules/playwright` and falls
 * back automatically to any cached `~/.cache/ms-playwright/chromium-*` or
 * system Chromium/Chrome/Brave binary so offline builds never stall.
 */

import { existsSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const repoRoot = path.resolve(__dirname, "..");
const requireFromShots = createRequire(path.join(repoRoot, "scripts", "shots", "package.json"));
export const { chromium } = requireFromShots("playwright");

export function resolveChromiumExecutable() {
  if (process.env.OMNIROUTE_CHROMIUM_EXECUTABLE && existsSync(process.env.OMNIROUTE_CHROMIUM_EXECUTABLE)) {
    return process.env.OMNIROUTE_CHROMIUM_EXECUTABLE;
  }
  const cacheRoot = path.join(os.homedir(), ".cache", "ms-playwright");
  if (existsSync(cacheRoot)) {
    const dirs = readdirSync(cacheRoot).sort().reverse();
    for (const d of dirs) {
      if (d.startsWith("chromium-")) {
        const p = path.join(cacheRoot, d, "chrome-linux64", "chrome");
        if (existsSync(p)) return p;
      }
      if (d.startsWith("chromium_headless_shell-")) {
        const p = path.join(cacheRoot, d, "chrome-headless-shell-linux64", "chrome-headless-shell");
        if (existsSync(p)) return p;
      }
    }
  }
  for (const sysBin of [
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/usr/bin/brave-browser",
  ]) {
    if (existsSync(sysBin)) return sysBin;
  }
  return undefined;
}

export async function launchChromium(extraOptions = {}) {
  try {
    return await chromium.launch(extraOptions);
  } catch {
    const executablePath = resolveChromiumExecutable();
    if (!executablePath) throw new Error("No Chromium/Chrome executable found. Run `npx playwright install chromium`.");
    return await chromium.launch({ ...extraOptions, executablePath });
  }
}

