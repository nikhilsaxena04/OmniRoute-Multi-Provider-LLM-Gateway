(() => {
  const THEME_STORAGE_KEY = "omniroute_theme";

  function escapeHTML(str) {
    const d = document.createElement("div");
    d.textContent = str == null ? "" : String(str);
    return d.innerHTML;
  }

  // --- Formatting Helpers (Truth Rule: empty/null -> "—") ---
  function formatMs(ms) {
    if (ms === null || ms === undefined || Number.isNaN(Number(ms))) return "—";
    const v = Number(ms);
    if (v < 0.1) return "< 0.1 ms";
    if (v < 10) return `${v.toFixed(1)} ms`;
    return `${Math.round(v)} ms`;
  }

  function formatPct(pct) {
    if (pct === null || pct === undefined || Number.isNaN(Number(pct))) return "—";
    return `${Number(pct).toFixed(1)}%`;
  }

  function formatUSD(usd, opts = {}) {
    if (usd === null || usd === undefined || Number.isNaN(Number(usd))) return "—";
    const v = Number(usd);
    if (opts.perRequest) {
      if (v === 0) return "$0.00 / req";
      if (v > 0 && v < 0.00001) return "<$0.00001 / req";
      return `$${v.toFixed(5)} / req`;
    }
    if (v > 0 && v < 0.01) return "<$0.01";
    return `$${v.toFixed(2)}`;
  }

  function formatCount(n) {
    if (n === null || n === undefined || Number.isNaN(Number(n))) return "—";
    const v = Number(n);
    if (v >= 1000) return `${(v / 1000).toFixed(1)}k`;
    return String(Math.round(v));
  }

  // --- Theme System (Obsidian dark <-> Archival Daylight) ---
  function getPreferredTheme() {
    const saved = localStorage.getItem(THEME_STORAGE_KEY);
    if (saved === "daylight" || saved === "light") return "daylight";
    if (saved === "obsidian" || saved === "dark") return "obsidian";
    if (window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches) {
      return "daylight";
    }
    return "obsidian";
  }

  function applyTheme(theme, persist = false) {
    const t = (theme === "light" || theme === "daylight") ? "daylight" : "obsidian";
    document.documentElement.setAttribute("data-theme", t);
    if (persist) localStorage.setItem(THEME_STORAGE_KEY, t);
    const metaTheme = document.getElementById("metaThemeColor");
    if (metaTheme) {
      metaTheme.setAttribute("content", t === "daylight" ? "#f5f2ea" : "#07080a");
    }
    document.querySelectorAll("[data-theme-toggle]").forEach((btn) => {
      const next = t === "obsidian" ? "Switch to Archival Daylight" : "Switch to Obsidian Dark";
      btn.setAttribute("aria-label", next);
      btn.setAttribute("title", next);
      btn.setAttribute("aria-pressed", t === "daylight" ? "true" : "false");
    });
    document.querySelectorAll("[data-set-theme]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-set-theme") === t);
    });
  }

  // --- Clipboard Helper ---
  async function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch {
        // fallback below
      }
    }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.top = "-9999px";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.focus();
    ta.select();
    let ok = false;
    try {
      ok = document.execCommand("copy");
    } catch {
      ok = false;
    }
    document.body.removeChild(ta);
    return ok;
  }

  // --- Toast Notifications ---
  function showToast(message, variant = "info") {
    let stack = document.getElementById("toastStack");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "toastStack";
      stack.className = "toast-stack";
      stack.setAttribute("aria-live", "polite");
      document.body.appendChild(stack);
    }
    const toast = document.createElement("div");
    toast.className = `toast toast-${variant}`;
    toast.innerHTML = `<span class="toast-msg">${escapeHTML(message)}</span>`;
    stack.appendChild(toast);
    setTimeout(() => {
      toast.classList.add("is-leaving");
      setTimeout(() => toast.remove(), 180);
    }, 2600);
  }

  // --- StatusBadge (Always icon + text, never color alone) ---
  const STATUS_ICONS = {
    closed: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.5"/><path d="M5.2 8.2L7.1 10.1L10.9 6.2" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`,
    open: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.5"/><path d="M5.8 5.8L10.2 10.2M10.2 5.8L5.8 10.2" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>`,
    half_open: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="6.5" stroke="currentColor" stroke-width="1.5"/><path d="M8 4.8V8.2L10.2 9.6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>`,
    hit: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M9 1.5L3.5 9H8L7 14.5L12.5 7H8L9 1.5Z" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"/></svg>`,
    miss: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="5.5" stroke="currentColor" stroke-width="1.5" stroke-dasharray="2.5 2.5"/></svg>`,
    warn: `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M8 2L14.5 13.5H1.5L8 2Z" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"/><path d="M8 6.5V9.5M8 11.3V11.6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>`,
  };

  function statusBadgeHTML(kind, label) {
    const k = String(kind || "").toLowerCase();
    let tone = "neutral";
    let icon = STATUS_ICONS.miss;
    if (k === "closed" || k === "healthy" || k === "ok") {
      tone = "success";
      icon = STATUS_ICONS.closed;
    } else if (k === "open" || k === "error" || k === "err") {
      tone = "danger";
      icon = STATUS_ICONS.open;
    } else if (k === "half_open" || k === "half-open" || k === "warn" || k === "failover") {
      tone = "warning";
      icon = k === "half_open" || k === "half-open" ? STATUS_ICONS.half_open : STATUS_ICONS.warn;
    } else if (k === "exact_hit" || k === "semantic_hit" || k === "hit") {
      tone = "success";
      icon = STATUS_ICONS.hit;
    }
    return `<span class="status-badge status-${tone}">${icon}<span>${escapeHTML(label)}</span></span>`;
  }

  function statCardHTML({ id = "", label, value = "—", hint = "", tone = "" }) {
    const valCls = tone === "success" ? "stat-value text-success" : "stat-value";
    return `
      <div class="stat-card">
        <div class="stat-label">${escapeHTML(label)}</div>
        <div class="${valCls} mono" ${id ? `id="${escapeHTML(id)}"` : ""}>${escapeHTML(value)}</div>
        ${hint ? `<div class="stat-hint">${escapeHTML(hint)}</div>` : ""}
      </div>
    `;
  }

  function skeletonRowsHTML(count = 3) {
    return Array.from({ length: count })
      .map(() => `<div class="skeleton-row"><div class="skeleton skeleton-line w-60"></div><div class="skeleton skeleton-line w-30"></div></div>`)
      .join("");
  }

  window.OmniUI = {
    escapeHTML,
    formatMs,
    formatPct,
    formatUSD,
    formatCount,
    getPreferredTheme,
    applyTheme,
    copyText,
    showToast,
    statusBadgeHTML,
    statCardHTML,
    skeletonRowsHTML,
  };

  // Initialize theme immediately
  applyTheme(getPreferredTheme(), false);
  if (window.matchMedia) {
    window.matchMedia("(prefers-color-scheme: light)").addEventListener("change", (e) => {
      if (!localStorage.getItem(THEME_STORAGE_KEY)) {
        applyTheme(e.matches ? "daylight" : "obsidian", false);
      }
    });
  }
})();

