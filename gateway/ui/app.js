(() => {
  const UI = window.OmniUI;
  const origin = window.location.origin;
  const v1Base = `${origin}/v1`;
  const isMac = /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent || "");
  const modLabel = isMac ? "⌘" : "Ctrl";
  document.querySelectorAll(".mod-key").forEach((el) => {
    el.textContent = modLabel;
  });

  document.querySelectorAll(".dynamic-base-url").forEach((el) => {
    el.textContent = v1Base;
  });
  const sdkBaseField = document.getElementById("sdkBaseUrlField");
  if (sdkBaseField) sdkBaseField.value = v1Base;

  // State
  let activeTab = "playground";
  let activeLang = "python";
  let knownProviders = [];
  let lastRoutedProvider = "";
  let serverHealthy = false;
  let hasCompareRun = false;
  let guidedDemoRunning = false;
  const latencySamples = [];
  const cacheHitSamples = [];
  let sessionEvents = [];

  const els = {
    topThemeBtn: document.getElementById("topThemeBtn"),
    heroRunDemoBtn: document.getElementById("heroRunDemoBtn"),
    heroCopyDiffBtn: document.getElementById("heroCopyDiffBtn"),
    navOpenDemoBtn: document.getElementById("navOpenDemoBtn"),
    replayDemoBtn: document.getElementById("replayDemoBtn"),
    sessionModeLabel: document.getElementById("sessionModeLabel"),
    activeBreadcrumb: document.getElementById("activeBreadcrumb"),
    appHealthy: document.getElementById("appHealthy"),
    appHitRate: document.getElementById("appHitRate"),
    appSaved: document.getElementById("appSaved"),
    appCmdKBtn: document.getElementById("appCmdKBtn"),
    sidebarCmdK: document.getElementById("sidebarCmdK"),
    sidebarHealthPill: document.getElementById("sidebarHealthPill"),

    firstRunCard: document.getElementById("firstRunCard"),
    firstRunSub: document.getElementById("firstRunSub"),
    startGuidedDemoBtn: document.getElementById("startGuidedDemoBtn"),
    skipGuidedDemoBtn: document.getElementById("skipGuidedDemoBtn"),
    demoStepper: document.getElementById("demoStepper"),
    demoSummaryWrap: document.getElementById("demoSummaryWrap"),
    demoSummaryGrid: document.getElementById("demoSummaryGrid"),
    tryOwnPromptBtn: document.getElementById("tryOwnPromptBtn"),

    playgroundGraphPane: document.getElementById("playgroundGraphPane"),
    playgroundStudioPane: document.getElementById("playgroundStudioPane"),
    graphCacheNode: document.getElementById("graphCacheNode"),
    graphCachePill: document.getElementById("graphCachePill"),
    graphCacheMeta: document.getElementById("graphCacheMeta"),
    liveProviderGraph: document.getElementById("liveProviderGraph"),
    sbSyncBtn: document.getElementById("sbSyncBtn"),
    sbHitRate: document.getElementById("sbHitRate"),
    sbHitSplit: document.getElementById("sbHitSplit"),
    sbSaved: document.getElementById("sbSaved"),

    presetAskBtn: document.getElementById("presetAskBtn"),
    presetParaphraseBtn: document.getElementById("presetParaphraseBtn"),
    presetOutageBtn: document.getElementById("presetOutageBtn"),
    chatForm: document.getElementById("chatForm"),
    promptInput: document.getElementById("promptInput"),
    promptCharCounter: document.getElementById("promptCharCounter"),
    modelSelect: document.getElementById("modelSelect"),
    cachePolicySelect: document.getElementById("cachePolicySelect"),
    streamToggle: document.getElementById("streamToggle"),
    sendChatBtn: document.getElementById("sendChatBtn"),
    respCacheBadge: document.getElementById("respCacheBadge"),
    chatOutput: document.getElementById("chatOutput"),
    respTelemetryFoot: document.getElementById("respTelemetryFoot"),

    arenaForm: document.getElementById("arenaForm"),
    arenaPromptInput: document.getElementById("arenaPromptInput"),
    runArenaBtn: document.getElementById("runArenaBtn"),
    emptyCompareBtn: document.getElementById("emptyCompareBtn"),
    compareEmptyState: document.getElementById("compareEmptyState"),
    compareResultsWrap: document.getElementById("compareResultsWrap"),
    arenaWallTime: document.getElementById("arenaWallTime"),
    compareTableBody: document.getElementById("compareTableBody"),
    arenaCards: document.getElementById("arenaCards"),
    sparklineBox: document.getElementById("sparklineBox"),
    telemetrySparkline: document.getElementById("telemetrySparkline"),
    sparkSummary: document.getElementById("sparkSummary"),

    cacheAvgMs: document.getElementById("cacheAvgMs"),
    cacheHitPct: document.getElementById("cacheHitPct"),
    cacheEntriesCount: document.getElementById("cacheEntriesCount"),
    cacheSavedTotal: document.getElementById("cacheSavedTotal"),
    segL1: document.getElementById("segL1"),
    segL2: document.getElementById("segL2"),
    segUp: document.getElementById("segUp"),
    legL1: document.getElementById("legL1"),
    legL2: document.getElementById("legL2"),
    legMiss: document.getElementById("legMiss"),
    tauSlider: document.getElementById("tauSlider"),
    tauVal: document.getElementById("tauVal"),
    tenantInput: document.getElementById("tenantInput"),
    purgeCacheBtn: document.getElementById("purgeCacheBtn"),
    cacheHitLog: document.getElementById("cacheHitLog"),
    cacheRunParaphraseBtn: document.getElementById("cacheRunParaphraseBtn"),

    circuitsTable: document.getElementById("circuitsTable"),
    resetAllCircuitsBtn: document.getElementById("resetAllCircuitsBtn"),
    skippedSummary: document.getElementById("skippedSummary"),
    skippedGrid: document.getElementById("skippedGrid"),

    codeTabs: document.getElementById("codeTabs"),
    codeBlock: document.getElementById("codeBlock"),
    copyCodeBtn: document.getElementById("copyCodeBtn"),
    copyBaseUrlBtn: document.getElementById("copyBaseUrlBtn"),
    testConnectionBtn: document.getElementById("testConnectionBtn"),
    connectTestResult: document.getElementById("connectTestResult"),
    apiKeyInput: document.getElementById("apiKeyInput"),

    logsDrawer: document.getElementById("logsDrawer"),
    logsToggleBtn: document.getElementById("logsToggleBtn"),
    logsToggleLabel: document.getElementById("logsToggleLabel"),
    logsCount: document.getElementById("logsCount"),
    logsEmptyMsg: document.getElementById("logsEmptyMsg"),
    logsRows: document.getElementById("logsRows"),

    cmdkModal: document.getElementById("cmdkModal"),
    cmdkInput: document.getElementById("cmdkInput"),
    cmdkList: document.getElementById("cmdkList"),
    cmdkCountLabel: document.getElementById("cmdkCountLabel"),
  };

  // Optional API Key persistence (not needed in zero-key demo)
  if (els.apiKeyInput) {
    els.apiKeyInput.value = sessionStorage.getItem("omniroute_key") || "";
    els.apiKeyInput.addEventListener("input", () => {
      sessionStorage.setItem("omniroute_key", els.apiKeyInput.value.trim());
      renderSnippet(activeLang);
    });
  }

  function authHeaders(extra = {}) {
    const h = { "Content-Type": "application/json", ...extra };
    const k = els.apiKeyInput ? els.apiKeyInput.value.trim() : "";
    if (k) h["Authorization"] = `Bearer ${k}`;
    return h;
  }

  // Theme toggle
  if (els.topThemeBtn) {
    els.topThemeBtn.addEventListener("click", () => {
      const cur = document.documentElement.getAttribute("data-theme");
      UI.applyTheme(cur === "light" ? "dark" : "light", true);
    });
  }

  // Landing base_url copy
  if (els.heroCopyDiffBtn) {
    els.heroCopyDiffBtn.addEventListener("click", async () => {
      const ok = await UI.copyText(v1Base);
      els.heroCopyDiffBtn.textContent = ok ? "Copied" : "Copy URL";
      UI.showToast(ok ? "Copied base URL" : "Unable to copy", ok ? "success" : "info");
      setTimeout(() => {
        els.heroCopyDiffBtn.textContent = "Copy URL";
      }, 1500);
    });
  }

  // Tab navigation (sidebar + mobile bottom bar + jump links)
  const tabTitles = {
    playground: "Playground",
    compare: "Compare",
    cache: "Cache",
    providers: "Providers",
    connect: "Connect",
  };

  function switchTab(tab) {
    if (!tabTitles[tab]) return;
    activeTab = tab;
    if (els.activeBreadcrumb) els.activeBreadcrumb.textContent = tabTitles[tab];
    document.querySelectorAll(".snav-item, .mnav-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-tab") === tab);
    });
    document.querySelectorAll(".tab-view").forEach((view) => {
      view.classList.toggle("active", view.id === `view-${tab}`);
    });
    if (tab === "compare" && hasCompareRun) renderSparkline();
  }

  document.querySelectorAll(".snav-item, .mnav-btn").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.getAttribute("data-tab")));
  });
  document.querySelectorAll("[data-jump-tab]").forEach((link) => {
    link.addEventListener("click", () => switchTab(link.getAttribute("data-jump-tab")));
  });

  // Logs drawer (closed by default)
  function setLogsDrawer(open) {
    if (!els.logsDrawer) return;
    els.logsDrawer.classList.toggle("is-closed", !open);
    els.logsToggleBtn.setAttribute("aria-expanded", open ? "true" : "false");
    els.logsToggleLabel.textContent = open ? "Close" : "Open";
  }

  if (els.logsToggleBtn) {
    els.logsToggleBtn.addEventListener("click", () => {
      const isClosed = els.logsDrawer.classList.contains("is-closed");
      setLogsDrawer(isClosed);
    });
  }

  function renderLogs() {
    if (!els.logsRows || !els.logsCount || !els.logsEmptyMsg) return;
    els.logsCount.textContent = `(${sessionEvents.length})`;
    if (!sessionEvents.length) {
      els.logsEmptyMsg.classList.remove("hidden");
      els.logsRows.innerHTML = "";
      return;
    }
    els.logsEmptyMsg.classList.add("hidden");
    els.logsRows.innerHTML = sessionEvents
      .slice(0, 40)
      .map((ev) => {
        const cacheTag = ev.cache || (ev.message ? "event" : "—");
        const statusCls = ev.status >= 400 ? "text-danger" : "text-success";
        return `
          <div class="log-row">
            <span>${UI.escapeHTML(ev.timestamp || "")}</span>
            <span class="log-col-hide-sm">${UI.escapeHTML(ev.route || "")}</span>
            <span>${UI.escapeHTML(ev.provider || "—")}</span>
            <span>${UI.escapeHTML(cacheTag)}${ev.similarity ? ` (${Number(ev.similarity).toFixed(2)})` : ""}</span>
            <span>${UI.formatMs(ev.latency_ms)}</span>
            <span class="${statusCls}">${ev.status || 200}</span>
          </div>`;
      })
      .join("");
  }

  function initEventStream() {
    if (typeof EventSource === "undefined") return;
    try {
      const es = new EventSource("/api/events");
      es.addEventListener("init", (e) => {
        try {
          const hist = JSON.parse(e.data || "[]");
          if (Array.isArray(hist)) {
            sessionEvents = hist;
            renderLogs();
            renderCacheHitLog();
          }
        } catch {}
      });
      es.addEventListener("log", (e) => {
        try {
          const ev = JSON.parse(e.data);
          sessionEvents = [ev, ...sessionEvents].slice(0, 60);
          renderLogs();
          renderCacheHitLog();
        } catch {}
      });
    } catch {
      // Fallback to /api/stats polling
    }
  }

  // Live status polling via /api/stats (session-aware, truthful)
  async function refreshStatus() {
    try {
      const res = await fetch("/api/stats", { headers: authHeaders(), cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      const providers = data.providers || [];
      knownProviders = providers;

      if (els.sessionModeLabel) {
        els.sessionModeLabel.textContent = data.demo_mode ? "Demo · your session" : "Local · session";
      }

      const healthyCount = providers.filter((p) => p.state !== "OPEN").length;
      const ratio = `${healthyCount}/${providers.length}`;
      if (els.appHealthy) els.appHealthy.textContent = ratio;
      if (els.sidebarHealthPill) {
        els.sidebarHealthPill.textContent = ratio;
        els.sidebarHealthPill.classList.toggle("is-degraded", healthyCount < providers.length);
      }

      const hasReqs = (data.requests || 0) > 0;
      const hitPct = UI.formatPct(data.hit_rate);
      const savedStr = hasReqs ? UI.formatUSD(data.usd_saved || 0) : "—";
      const avgCachedStr = UI.formatMs(data.avg_cached_ms);

      if (els.appHitRate) els.appHitRate.textContent = hitPct;
      if (els.appSaved) els.appSaved.textContent = savedStr;
      if (els.sbHitRate) els.sbHitRate.textContent = hitPct;
      if (els.sbHitSplit) els.sbHitSplit.textContent = hasReqs ? `${data.l1_hits || 0} / ${data.l2_hits || 0}` : "—";
      if (els.sbSaved) els.sbSaved.textContent = savedStr;
      if (els.graphCacheMeta) {
        els.graphCacheMeta.textContent = `embedder: ${data.embedder || "local-semantic-384"} · τ=${els.tauSlider.value} · entries=${data.cache_entries ?? 0}`;
      }

      if (els.cacheAvgMs) els.cacheAvgMs.textContent = avgCachedStr;
      if (els.cacheHitPct) els.cacheHitPct.textContent = hitPct;
      if (els.cacheEntriesCount) {
        els.cacheEntriesCount.textContent = hasReqs || (data.cache_entries || 0) > 0 ? UI.formatCount(data.cache_entries ?? 0) : "—";
      }
      if (els.cacheSavedTotal) els.cacheSavedTotal.textContent = savedStr;

      const ex = data.l1_hits || 0;
      const sm = data.l2_hits || 0;
      const ms = data.misses || 0;
      const tot = ex + sm + ms;
      if (els.segL1 && els.segL2 && els.segUp) {
        if (tot > 0) {
          els.segL1.style.width = `${(ex / tot) * 100}%`;
          els.segL2.style.width = `${(sm / tot) * 100}%`;
          els.segUp.style.width = `${(ms / tot) * 100}%`;
        } else {
          els.segL1.style.width = "0%";
          els.segL2.style.width = "0%";
          els.segUp.style.width = "0%";
        }
      }
      if (els.legL1) els.legL1.textContent = ex;
      if (els.legL2) els.legL2.textContent = sm;
      if (els.legMiss) els.legMiss.textContent = ms;

      if (Array.isArray(data.recent_events) && data.recent_events.length >= sessionEvents.length) {
        sessionEvents = data.recent_events;
        renderLogs();
        renderCacheHitLog();
      }

      renderLiveProviderGraph(providers);
      renderProvidersTable(providers, data.skipped_providers || []);
      syncModelDropdown(providers);
    } catch (err) {
      if (els.liveProviderGraph) {
        els.liveProviderGraph.innerHTML = `
          <div class="inline-error-card">
            <strong>Unable to reach gateway stats</strong>
            <p>${UI.escapeHTML(err.message)}</p>
            <div><button type="button" class="btn btn-secondary btn-sm" id="retryStatsBtn">Retry</button></div>
          </div>`;
        const retryBtn = document.getElementById("retryStatsBtn");
        if (retryBtn) retryBtn.addEventListener("click", refreshStatus);
      }
    }
  }

  function renderLiveProviderGraph(providers) {
    if (!els.liveProviderGraph) return;
    if (!providers.length) {
      els.liveProviderGraph.innerHTML = `<div class="text-muted">No active providers configured.</div>`;
      return;
    }
    els.liveProviderGraph.innerHTML = providers
      .map((p) => {
        const isOpen = p.state === "OPEN";
        const isHalf = p.state === "HALF_OPEN";
        const isActive = lastRoutedProvider === p.name && !isOpen;
        const badge = isOpen
          ? UI.statusBadgeHTML("open", "Open")
          : isHalf
            ? UI.statusBadgeHTML("half_open", "Half-open")
            : UI.statusBadgeHTML("closed", "Closed");
        const p50 = p.calls > 0 ? UI.formatMs(p.p50_ms) : "—";
        const action = isOpen ? "reset" : "trip";
        const btnLabel = isOpen ? "Reset" : "Trip";
        return `
          <div class="prov-row ${isOpen ? "is-open" : ""} ${isActive ? "is-active-route" : ""}">
            <div class="prov-meta">
              <div class="prov-name">${UI.escapeHTML(p.display_name || p.name)}</div>
              <div class="prov-model-id">${UI.escapeHTML(p.model_id)}</div>
            </div>
            <div class="prov-right">
              <span class="mono text-muted" style="font-size:12px;">${p50}</span>
              ${badge}
              <button type="button" class="btn ${isOpen ? "btn-secondary" : "btn-ghost"} btn-sm"
                data-circuit-prov="${UI.escapeHTML(p.name)}" data-circuit-act="${action}"
                title="${isOpen ? "Reset circuit" : "Simulate outage"}">${btnLabel}</button>
            </div>
          </div>`;
      })
      .join("");

    els.liveProviderGraph.querySelectorAll("[data-circuit-prov]").forEach((btn) => {
      btn.addEventListener("click", () => {
        toggleCircuit(btn.getAttribute("data-circuit-prov"), btn.getAttribute("data-circuit-act"));
      });
    });
  }

  function renderProvidersTable(providers, skipped) {
    if (!els.circuitsTable) return;
    els.circuitsTable.innerHTML = providers
      .map((p) => {
        const isOpen = p.state === "OPEN";
        const isHalf = p.state === "HALF_OPEN";
        const badge = isOpen
          ? UI.statusBadgeHTML("open", "Open")
          : isHalf
            ? UI.statusBadgeHTML("half_open", "Half-open")
            : UI.statusBadgeHTML("closed", "Closed");
        const p50 = p.calls > 0 ? UI.formatMs(p.p50_ms) : "—";
        const p95 = p.calls > 0 ? UI.formatMs(p.p95_ms) : "—";
        const latCell = p.calls > 0 ? `${p50} / ${p95}` : "—";
        const fmtRate = (v) => (v < 0.1 && v > 0 ? `$${v.toFixed(3)}` : `$${v.toFixed(2)}`);
        const price = p.input_per_1m === 0 && p.output_per_1m === 0 ? "Free" : `${fmtRate(p.input_per_1m)} / ${fmtRate(p.output_per_1m)}`;
        const action = isOpen ? "reset" : "trip";
        return `
          <tr>
            <td>
              <div class="prov-name">${UI.escapeHTML(p.display_name || p.name)}</div>
              <div class="prov-model-id">${UI.escapeHTML(p.model_id)} &middot; ${UI.escapeHTML(p.tier || p.type)}</div>
            </td>
            <td>${badge}</td>
            <td class="mono">${UI.formatCount(p.calls || 0)}</td>
            <td class="mono">${latCell}</td>
            <td class="mono">${price}</td>
            <td>
              <button type="button" class="btn ${isOpen ? "btn-secondary" : "btn-danger"} btn-sm"
                data-op-prov="${UI.escapeHTML(p.name)}" data-op-act="${action}">
                ${isOpen ? "Reset circuit" : "Simulate outage"}
              </button>
            </td>
          </tr>`;
      })
      .join("");

    els.circuitsTable.querySelectorAll("[data-op-prov]").forEach((btn) => {
      btn.addEventListener("click", () => {
        toggleCircuit(btn.getAttribute("data-op-prov"), btn.getAttribute("data-op-act"));
      });
    });

    const skipList = Array.isArray(skipped) ? skipped : Object.keys(skipped || {});
    if (els.skippedSummary) {
      els.skippedSummary.textContent = skipList.length
        ? `Bring your own key · ${skipList.length} more providers`
        : "All configured providers active";
    }
    if (els.skippedGrid) {
      els.skippedGrid.innerHTML = skipList.length
        ? skipList.map((name) => `<span class="byok-chip">${UI.escapeHTML(name)}</span>`).join("")
        : `<span class="byok-chip">All provider slots active</span>`;
    }
  }

  function syncModelDropdown(providers) {
    if (!els.modelSelect) return;
    const cur = els.modelSelect.value;
    const opts = [
      `<option value="auto">Auto (priority + failover)</option>`,
      `<option value="fastest">Fastest (lowest latency)</option>`,
      `<option value="cheapest">Cheapest ($/1M tokens)</option>`,
      `<optgroup label="Specific provider">`,
      ...providers.map((p) => `<option value="${UI.escapeHTML(p.name)}">${UI.escapeHTML(p.display_name || p.name)} (${UI.escapeHTML(p.model_id)})</option>`),
      `</optgroup>`,
    ];
    els.modelSelect.innerHTML = opts.join("");
    if ([...els.modelSelect.options].some((o) => o.value === cur)) {
      els.modelSelect.value = cur;
    }
  }

  async function toggleCircuit(provider, action) {
    const res = await fetch("/v1/admin/circuit", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify({ provider, action }),
    });
    if (res.ok) {
      UI.showToast(
        action === "trip" ? `Simulated outage on ${provider} (your session)` : `Reset circuit for ${provider}`,
        action === "trip" ? "info" : "success"
      );
    }
    await refreshStatus();
  }

  if (els.sbSyncBtn) els.sbSyncBtn.addEventListener("click", refreshStatus);
  if (els.resetAllCircuitsBtn) {
    els.resetAllCircuitsBtn.addEventListener("click", async () => {
      await fetch("/v1/admin/circuit", {
        method: "POST",
        headers: authHeaders(),
        body: JSON.stringify({ provider: "all", action: "reset_all" }),
      });
      UI.showToast("All session circuits reset", "success");
      await refreshStatus();
    });
  }

  // Cache threshold & purge
  if (els.tauSlider) {
    els.tauSlider.addEventListener("input", () => {
      const val = parseFloat(els.tauSlider.value).toFixed(2);
      if (els.tauVal) els.tauVal.textContent = val;
      if (els.graphCacheMeta) els.graphCacheMeta.textContent = `τ=${val} (live via X-OmniRoute-Cache-Threshold)`;
    });
  }

  async function purgeCache() {
    const res = await fetch("/v1/cache", { method: "DELETE", headers: authHeaders() });
    if (res.ok) {
      if (els.graphCachePill) els.graphCachePill.outerHTML = `<span class="status-badge" id="graphCachePill">Cleared</span>`;
      els.graphCachePill = document.getElementById("graphCachePill");
      UI.showToast("Cleared your session cache", "success");
    }
    await refreshStatus();
  }
  if (els.purgeCacheBtn) els.purgeCacheBtn.addEventListener("click", purgeCache);

  // Prompt char counter & Enter-to-send
  function updateCharCounter() {
    if (!els.promptInput || !els.promptCharCounter) return;
    const len = els.promptInput.value.length;
    els.promptCharCounter.textContent = `${len} / 2,000`;
  }
  if (els.promptInput) {
    updateCharCounter();
    els.promptInput.addEventListener("input", updateCharCounter);
    els.promptInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        els.chatForm.requestSubmit();
      }
    });
  }

  // Playground preset chips
  if (els.presetAskBtn) {
    els.presetAskBtn.addEventListener("click", () => {
      els.promptInput.value = "What HTTP status code means Too Many Requests?";
      updateCharCounter();
      els.cachePolicySelect.value = "";
      els.chatForm.requestSubmit();
    });
  }
  if (els.presetParaphraseBtn) {
    els.presetParaphraseBtn.addEventListener("click", () => {
      els.promptInput.value = "Which HTTP code is returned when rate limiting / too many requests?";
      updateCharCounter();
      els.cachePolicySelect.value = "";
      els.chatForm.requestSubmit();
    });
  }
  if (els.presetOutageBtn) {
    els.presetOutageBtn.addEventListener("click", async () => {
      const target = knownProviders.find((p) => p.state !== "OPEN")?.name || "pollinations_live";
      await toggleCircuit(target, "trip");
      els.promptInput.value = "Explain sliding-window circuit breakers in two sentences.";
      updateCharCounter();
      els.cachePolicySelect.value = "bypass";
      await dispatchChat();
      els.cachePolicySelect.value = "";
    });
  }

  // Dispatch Chat
  async function dispatchChat(opts = {}) {
    const prompt = (opts.prompt ?? els.promptInput.value).trim();
    if (!prompt) return null;
    if (opts.prompt !== undefined) {
      els.promptInput.value = prompt;
      updateCharCounter();
    }

    const model = opts.model ?? els.modelSelect.value;
    const stream = opts.stream !== undefined ? opts.stream : els.streamToggle.checked;
    const cacheDir = opts.cacheDir !== undefined ? opts.cacheDir : els.cachePolicySelect.value;
    const tenant = (els.tenantInput ? els.tenantInput.value.trim() : "") || "demo-workspace";
    const tau = els.tauSlider ? els.tauSlider.value : "0.78";

    const extraHeaders = {
      "X-OmniRoute-Tenant": tenant,
      "X-OmniRoute-Cache-Threshold": tau,
    };
    if (cacheDir) extraHeaders["X-OmniRoute-Cache"] = cacheDir;

    els.sendChatBtn.disabled = true;
    els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", stream ? "Streaming" : "Routing");
    els.chatOutput.innerHTML = UI.skeletonRowsHTML(3);
    els.respTelemetryFoot.innerHTML = `<span>Sending request...</span>`;

    const t0 = performance.now();
    try {
      const res = await fetch("/v1/chat/completions", {
        method: "POST",
        headers: authHeaders(extraHeaders),
        body: JSON.stringify({
          model,
          stream,
          messages: [
            { role: "system", content: "You are a concise systems engineering assistant." },
            { role: "user", content: prompt },
          ],
        }),
      });

      if (res.status === 429) {
        let errJson = {};
        try { errJson = await res.json(); } catch {}
        const msg = errJson?.error?.message || "Demo rate limit reached. Please wait a moment and try again.";
        els.respCacheBadge.innerHTML = UI.statusBadgeHTML("warn", "Rate limited (429)");
        els.chatOutput.innerHTML = `
          <div class="rate-limit-card">
            <strong>Rate limit reached (HTTP 429)</strong>
            <p>${UI.escapeHTML(msg)}</p>
          </div>`;
        els.respTelemetryFoot.innerHTML = `<span>HTTP 429 &middot; wait a moment and retry</span>`;
        return null;
      }

      if (!res.ok) {
        let errMsg = `HTTP ${res.status}`;
        try {
          const j = await res.json();
          errMsg = j?.error?.message || errMsg;
        } catch {}
        throw new Error(errMsg);
      }

      let meta = null;
      let text = "";
      if (!stream) {
        const data = await res.json();
        text = data.choices?.[0]?.message?.content || "";
        els.chatOutput.textContent = text;
        meta = data.omniroute;
      } else {
        els.chatOutput.textContent = "";
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = "";
        while (true) {
          const { value, done } = await reader.read();
          if (done) break;
          buf += dec.decode(value, { stream: true });
          const lines = buf.split("\n");
          buf = lines.pop() || "";
          for (const raw of lines) {
            const line = raw.trim();
            if (!line.startsWith("data:")) continue;
            const payload = line.slice(5).trim();
            if (payload === "[DONE]") continue;
            try {
              const chunk = JSON.parse(payload);
              const delta = chunk.choices?.[0]?.delta?.content;
              if (delta) {
                text += delta;
                els.chatOutput.textContent += delta;
              }
              if (chunk.omniroute) meta = chunk.omniroute;
            } catch {}
          }
        }
      }

      const clientMs = Math.max(0.4, performance.now() - t0);
      return recordDispatchTelemetry(prompt, meta, res.headers, clientMs);
    } catch (err) {
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("error", "Request failed");
      els.chatOutput.innerHTML = `
        <div class="inline-error-card">
          <strong>Request failed</strong>
          <p>${UI.escapeHTML(err.message)}</p>
          <div><button type="button" class="btn btn-secondary btn-sm" id="retryChatBtn">Retry</button></div>
        </div>`;
      const retry = document.getElementById("retryChatBtn");
      if (retry) retry.addEventListener("click", () => dispatchChat({ prompt, model, stream, cacheDir }));
      els.respTelemetryFoot.innerHTML = `<span>Error &middot; ${UI.escapeHTML(err.message)}</span>`;
      return null;
    } finally {
      els.sendChatBtn.disabled = false;
      await refreshStatus();
    }
  }

  function recordDispatchTelemetry(prompt, meta, headers, clientMs) {
    const cacheState = meta?.cache || headers.get("X-OmniRoute-Cache") || "MISS";
    const prov = meta?.provider || headers.get("X-OmniRoute-Provider") || "router";
    const mod = meta?.model || headers.get("X-OmniRoute-Model") || "";
    const sim = meta?.similarity ?? parseFloat(headers.get("X-OmniRoute-Cache-Similarity") || "0");
    const cost = meta?.cost_usd ?? parseFloat(headers.get("X-OmniRoute-Cost-USD") || "0");
    const saved = meta?.cost_saved_usd ?? parseFloat(headers.get("X-OmniRoute-Cost-Saved-USD") || "0");
    const failovers = meta?.failover_count ?? parseInt(headers.get("X-OmniRoute-Failover-Count") || "0", 10);
    const ms = meta?.latency_ms !== undefined ? meta.latency_ms : clientMs;
    const isHit = cacheState === "EXACT_HIT" || cacheState === "SEMANTIC_HIT";

    lastRoutedProvider = prov;

    if (cacheState === "SEMANTIC_HIT") {
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("hit", `L2 hit · cos ${Number(sim).toFixed(2)}`);
    } else if (cacheState === "EXACT_HIT") {
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("hit", "L1 exact hit");
    } else if (failovers > 0) {
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("failover", `Failover (${failovers})`);
    } else {
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", "Upstream miss");
    }

    if (els.graphCacheNode) els.graphCacheNode.classList.toggle("is-flash", isHit);
    if (els.graphCachePill) {
      const pillTone = isHit ? "hit" : "miss";
      const pillText = isHit
        ? `${cacheState === "SEMANTIC_HIT" ? `L2 cos ${Number(sim).toFixed(2)}` : "L1 exact"} · ${UI.formatMs(ms)}`
        : `Miss → ${prov}`;
      els.graphCachePill.outerHTML = `<span class="status-badge status-${pillTone === "hit" ? "success" : "neutral"}" id="graphCachePill">${UI.escapeHTML(pillText)}</span>`;
      els.graphCachePill = document.getElementById("graphCachePill");
    }

    const friendly = knownProviders.find((p) => p.name === prov)?.display_name || prov;
    const costPart = isHit
      ? `cost $0.00 (saved ${UI.formatUSD(saved, { perRequest: true })})`
      : `cost ${UI.formatUSD(cost, { perRequest: true })}`;
    const items = [
      `${cacheState}`,
      `${friendly}${mod ? ` (${mod})` : ""}`,
      UI.formatMs(ms),
      costPart,
    ];
    if (failovers > 0) items.push(`failovers: ${failovers}`);
    els.respTelemetryFoot.innerHTML = items.map((x) => `<span>${UI.escapeHTML(x)}</span>`).join("");

    latencySamples.push(Math.max(0.5, Number(ms)));
    const totalTracked = latencySamples.length;
    const hitsCount = sessionEvents.filter((e) => e.cache === "EXACT_HIT" || e.cache === "SEMANTIC_HIT").length + (isHit ? 1 : 0);
    cacheHitSamples.push(Math.round((hitsCount / Math.max(1, totalTracked)) * 100));
    if (latencySamples.length > 20) {
      latencySamples.shift();
      cacheHitSamples.shift();
    }

    return { cacheState, prov, friendly, mod, sim, cost, saved, failovers, ms };
  }

  if (els.chatForm) {
    els.chatForm.addEventListener("submit", (e) => {
      e.preventDefault();
      dispatchChat();
    });
  }

  // Cache Hit Log Table (from real session events)
  function renderCacheHitLog() {
    if (!els.cacheHitLog) return;
    const chatEvents = sessionEvents.filter((e) => e.route === "/v1/chat/completions" && e.status < 400);
    if (!chatEvents.length) {
      els.cacheHitLog.innerHTML = `
        <div class="empty-state-card">
          <h4>No cache requests recorded yet</h4>
          <p>Run a seed question followed by a paraphrase to see L2 cosine matching in action.</p>
          <button type="button" class="btn btn-primary btn-sm" id="cacheRunParaphraseBtn">Run paraphrase demo</button>
        </div>`;
      const btn = document.getElementById("cacheRunParaphraseBtn");
      if (btn) btn.addEventListener("click", runParaphraseDemoFromCache);
      return;
    }

    els.cacheHitLog.innerHTML = `
      <div class="data-table-wrap">
        <table class="data-table">
          <thead>
            <tr>
              <th>Prompt</th>
              <th>Matched prompt</th>
              <th>Similarity</th>
              <th>Latency</th>
              <th>Outcome</th>
            </tr>
          </thead>
          <tbody>
            ${chatEvents
              .slice(0, 20)
              .map((ev) => {
                const isHit = ev.cache === "EXACT_HIT" || ev.cache === "SEMANTIC_HIT";
                const simStr = ev.similarity ? Number(ev.similarity).toFixed(2) : "—";
                const matched = ev.matched_prompt ? ev.matched_prompt : "—";
                const badge = isHit
                  ? UI.statusBadgeHTML("hit", ev.cache === "EXACT_HIT" ? "L1 exact" : "L2 semantic")
                  : UI.statusBadgeHTML("miss", "Miss");
                return `
                  <tr>
                    <td>${UI.escapeHTML(ev.prompt || "—")}</td>
                    <td class="text-muted">${UI.escapeHTML(matched)}</td>
                    <td class="mono">${simStr}</td>
                    <td class="mono">${UI.formatMs(ev.latency_ms)}</td>
                    <td>${badge}</td>
                  </tr>`;
              })
              .join("")}
          </tbody>
        </table>
      </div>`;
  }

  async function runParaphraseDemoFromCache() {
    switchTab("playground");
    await dispatchChat({ prompt: "What HTTP status code means Too Many Requests?", stream: false, cacheDir: "refresh" });
    await new Promise((r) => setTimeout(r, 80));
    await dispatchChat({ prompt: "Which HTTP code is returned when rate limiting / too many requests?", stream: false, cacheDir: "" });
    switchTab("cache");
  }
  if (els.cacheRunParaphraseBtn) {
    els.cacheRunParaphraseBtn.addEventListener("click", runParaphraseDemoFromCache);
  }

  // Compare Tab
  async function runCompare(overridePrompt = null) {
    const prompt = (overridePrompt ?? els.arenaPromptInput.value).trim();
    if (!prompt) return null;
    if (overridePrompt !== null) els.arenaPromptInput.value = prompt;

    els.runArenaBtn.disabled = true;
    if (els.compareEmptyState) els.compareEmptyState.classList.add("hidden");
    if (els.compareResultsWrap) els.compareResultsWrap.classList.remove("hidden");
    els.compareTableBody.innerHTML = `<tr><td colspan="5">${UI.skeletonRowsHTML(3)}</td></tr>`;
    els.arenaCards.innerHTML = "";

    try {
      const res = await fetch("/v1/compare", {
        method: "POST",
        headers: authHeaders(),
        body: JSON.stringify({ prompt }),
      });

      if (res.status === 429) {
        let errJson = {};
        try { errJson = await res.json(); } catch {}
        els.compareTableBody.innerHTML = `<tr><td colspan="5"><div class="rate-limit-card"><strong>Rate limit reached (429)</strong><p>${UI.escapeHTML(errJson?.error?.message || "Please retry shortly.")}</p></div></td></tr>`;
        return null;
      }

      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      hasCompareRun = true;

      if (els.arenaWallTime) els.arenaWallTime.textContent = `Wall time ${UI.formatMs(data.total_wall_ms)}`;

      const results = (data.results || []).slice().sort((a, b) => {
        if (!!a.error !== !!b.error) return a.error ? 1 : -1;
        return (a.latency_ms || 0) - (b.latency_ms || 0);
      });
      const winner = results.find((r) => !r.error);

      els.compareTableBody.innerHTML = results
        .map((r) => {
          const friendly = knownProviders.find((p) => p.name === r.provider)?.display_name || r.provider;
          const isWinner = winner && winner.provider === r.provider;
          const toks = (r.response?.InputTokens || 0) + (r.response?.OutputTokens || 0);
          const status = r.error
            ? UI.statusBadgeHTML("error", "Error")
            : isWinner
              ? UI.statusBadgeHTML("closed", "Fastest")
              : UI.statusBadgeHTML("closed", "OK");
          return `
            <tr>
              <td>
                <div class="prov-name">${UI.escapeHTML(friendly)} ${status}</div>
                <div class="prov-model-id">${UI.escapeHTML(r.model || "")}</div>
              </td>
              <td class="mono">${r.error ? "—" : UI.formatMs(r.latency_ms)}</td>
              <td class="mono">${UI.formatMs(r.latency_ms)}</td>
              <td class="mono">${r.error ? "—" : `${toks} (${Math.round(r.tokens_per_sec || 0)}/s)`}</td>
              <td class="mono">${r.error ? "—" : UI.formatUSD(r.cost || 0, { perRequest: true })}</td>
            </tr>`;
        })
        .join("");

      els.arenaCards.innerHTML = results
        .map((r, idx) => {
          const friendly = knownProviders.find((p) => p.name === r.provider)?.display_name || r.provider;
          const body = r.error ? `Error: ${r.error}` : r.response?.Text || "";
          return `
            <details class="compare-output-card" ${idx < 2 ? "open" : ""}>
              <summary>
                <span>${UI.escapeHTML(friendly)} <span class="text-muted mono" style="font-weight:400;">${UI.escapeHTML(r.model || "")}</span></span>
                <span class="mono">${UI.formatMs(r.latency_ms)}</span>
              </summary>
              <div class="compare-output-body">${UI.escapeHTML(body)}</div>
            </details>`;
        })
        .join("");

      renderSparkline();
      return { data, winner, results };
    } catch (err) {
      els.compareTableBody.innerHTML = `
        <tr><td colspan="5">
          <div class="inline-error-card">
            <strong>Comparison failed</strong>
            <p>${UI.escapeHTML(err.message)}</p>
            <div><button type="button" class="btn btn-secondary btn-sm" id="retryCompareBtn">Retry</button></div>
          </div>
        </td></tr>`;
      const retry = document.getElementById("retryCompareBtn");
      if (retry) retry.addEventListener("click", () => runCompare(prompt));
      return null;
    } finally {
      els.runArenaBtn.disabled = false;
      await refreshStatus();
    }
  }

  if (els.arenaForm) {
    els.arenaForm.addEventListener("submit", (e) => {
      e.preventDefault();
      runCompare();
    });
  }
  if (els.emptyCompareBtn) {
    els.emptyCompareBtn.addEventListener("click", () => runCompare());
  }

  function renderSparkline() {
    if (!els.sparklineBox || !els.telemetrySparkline) return;
    if (!latencySamples.length) {
      els.sparklineBox.classList.add("hidden");
      return;
    }
    els.sparklineBox.classList.remove("hidden");
    const w = 420;
    const h = 80;
    const pad = 8;
    const makePath = (vals, maxVal) => {
      const step = vals.length > 1 ? (w - pad * 2) / (vals.length - 1) : 0;
      return vals
        .map((v, i) => {
          const x = pad + i * step;
          const y = h - pad - (Math.min(v, maxVal) / Math.max(1, maxVal)) * (h - pad * 2);
          return `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
        })
        .join(" ");
    };
    const maxLat = Math.max(100, ...latencySamples);
    els.telemetrySparkline.innerHTML = `
      <line x1="0" y1="${h - pad}" x2="${w}" y2="${h - pad}" stroke="currentColor" stroke-opacity="0.12" stroke-width="1"/>
      <path d="${makePath(latencySamples, maxLat)}" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
      <path d="${makePath(cacheHitSamples, 100)}" fill="none" stroke="var(--success)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>
    `;
  }

  // First-Run 30s Guided Demo
  function setDemoStepState(stepNum, state, descText) {
    const item = els.demoStepper?.querySelector(`[data-demo-step="${stepNum}"]`);
    if (item) {
      item.classList.remove("is-active", "is-done");
      if (state) item.classList.add(state);
    }
    const descEl = document.getElementById(`stepDesc${stepNum}`);
    if (descEl && descText) descEl.textContent = descText;
  }

  function clearHighlights() {
    document.querySelectorAll(".demo-highlight").forEach((el) => el.classList.remove("demo-highlight"));
  }

  function openGuidedDemoCard() {
    if (!els.firstRunCard) return;
    els.firstRunCard.classList.remove("hidden");
    els.demoSummaryWrap.classList.add("hidden");
    for (let i = 1; i <= 4; i++) setDemoStepState(i, "");
  }

  function dismissGuidedDemo() {
    localStorage.setItem("omniroute_demo_done", "1");
    clearHighlights();
    if (els.firstRunCard) els.firstRunCard.classList.add("hidden");
  }

  async function runGuidedDemo() {
    if (guidedDemoRunning) return;
    guidedDemoRunning = true;
    openGuidedDemoCard();
    els.startGuidedDemoBtn.disabled = true;
    els.startGuidedDemoBtn.textContent = "Running...";
    els.demoSummaryWrap.classList.add("hidden");

    try {
      // Step 1: Question -> upstream miss
      switchTab("playground");
      clearHighlights();
      els.playgroundStudioPane?.classList.add("demo-highlight");
      setDemoStepState(1, "is-active", "Sending question upstream...");
      const r1 = await dispatchChat({
        prompt: "What HTTP status code means Too Many Requests?",
        model: "auto",
        stream: false,
        cacheDir: "refresh",
      });
      if (!r1) throw new Error("Step 1 failed");
      setDemoStepState(1, "is-done", `${r1.friendly} · ${UI.formatMs(r1.ms)} · ${UI.formatUSD(r1.cost, { perRequest: true })}`);

      // Brief pause so async Cache.Store completes cleanly
      await new Promise((r) => setTimeout(r, 90));

      // Step 2: Paraphrase -> L2 semantic hit
      clearHighlights();
      els.graphCacheNode?.classList.add("demo-highlight");
      setDemoStepState(2, "is-active", "Testing paraphrased query...");
      const r2 = await dispatchChat({
        prompt: "Which HTTP code is returned when rate limiting / too many requests?",
        model: "auto",
        stream: false,
        cacheDir: "",
      });
      if (!r2) throw new Error("Step 2 failed");
      setDemoStepState(2, "is-done", `cos ${Number(r2.sim || 1).toFixed(2)} · ${UI.formatMs(r2.ms)} · saved ${UI.formatUSD(r2.saved, { perRequest: true })}`);

      // Step 3: Trip primary -> failover
      clearHighlights();
      els.playgroundGraphPane?.classList.add("demo-highlight");
      setDemoStepState(3, "is-active", `Tripping ${r1.friendly} & rerouting...`);
      await toggleCircuit(r1.prov, "trip");
      const r3 = await dispatchChat({
        prompt: "What is the time complexity of binary search?",
        model: "auto",
        stream: false,
        cacheDir: "bypass",
      });
      await toggleCircuit(r1.prov, "reset");
      if (!r3) throw new Error("Step 3 failed");
      setDemoStepState(3, "is-done", `Rerouted to ${r3.friendly} · ${UI.formatMs(r3.ms)}`);

      // Step 4: Compare all active providers
      switchTab("compare");
      clearHighlights();
      setDemoStepState(4, "is-active", "Racing all active providers...");
      const r4 = await runCompare("Explain sliding-window circuit breakers in two sentences.");
      if (!r4) throw new Error("Step 4 failed");
      const winName = r4.winner
        ? (knownProviders.find((p) => p.name === r4.winner.provider)?.display_name || r4.winner.provider)
        : "Complete";
      setDemoStepState(4, "is-done", `Fastest: ${winName} (${UI.formatMs(r4.winner?.latency_ms)})`);

      clearHighlights();
      els.demoSummaryGrid.innerHTML = [
        UI.statCardHTML({ label: "1. Upstream miss", value: UI.formatMs(r1.ms), hint: `${r1.friendly} · ${UI.formatUSD(r1.cost, { perRequest: true })}` }),
        UI.statCardHTML({ label: "2. L2 semantic hit", value: UI.formatMs(r2.ms), hint: `cos ${Number(r2.sim || 1).toFixed(2)} · $0.00`, tone: "success" }),
        UI.statCardHTML({ label: "3. Failover relay", value: UI.formatMs(r3.ms), hint: `Backup: ${r3.friendly}` }),
        UI.statCardHTML({ label: "4. Fastest compare", value: UI.formatMs(r4.winner?.latency_ms), hint: winName }),
      ].join("");
      els.demoSummaryWrap.classList.remove("hidden");
      els.firstRunSub.textContent = "All four steps ran live against your session sandbox.";
      localStorage.setItem("omniroute_demo_done", "1");
    } catch (err) {
      UI.showToast(`Demo paused: ${err.message}`, "danger");
    } finally {
      clearHighlights();
      guidedDemoRunning = false;
      els.startGuidedDemoBtn.disabled = false;
      els.startGuidedDemoBtn.textContent = "Run demo";
    }
  }

  if (els.startGuidedDemoBtn) els.startGuidedDemoBtn.addEventListener("click", runGuidedDemo);
  if (els.skipGuidedDemoBtn) els.skipGuidedDemoBtn.addEventListener("click", dismissGuidedDemo);
  if (els.tryOwnPromptBtn) {
    els.tryOwnPromptBtn.addEventListener("click", () => {
      dismissGuidedDemo();
      switchTab("playground");
      els.promptInput?.focus();
    });
  }
  if (els.replayDemoBtn) {
    els.replayDemoBtn.addEventListener("click", () => {
      openGuidedDemoCard();
      runGuidedDemo();
    });
  }
  if (els.heroRunDemoBtn) {
    els.heroRunDemoBtn.addEventListener("click", () => {
      openGuidedDemoCard();
      runGuidedDemo();
    });
  }

  if (localStorage.getItem("omniroute_demo_done") !== "1") {
    openGuidedDemoCard();
  }

  // Connect & Landing Snippets
  function buildSnippets() {
    const k = (els.apiKeyInput ? els.apiKeyInput.value.trim() : "") || "omniroute-local";
    return {
      python: `from openai import OpenAI

client = OpenAI(
    base_url="${v1Base}",
    api_key="${k}",
)

raw = client.chat.completions.with_raw_response.create(
    model="auto",  # "auto" | "fastest" | "cheapest"
    messages=[
        {"role": "system", "content": "Answer concisely."},
        {"role": "user", "content": "HTTP 429 meaning?"},
    ],
    extra_headers={"X-OmniRoute-Tenant": "acme-prod"},
)

resp = raw.parse()
print(resp.choices[0].message.content)
print("Provider:", raw.headers.get("X-OmniRoute-Provider"))
print("Cache:", raw.headers.get("X-OmniRoute-Cache"))`,
      node: `import OpenAI from "openai";

const client = new OpenAI({
  baseURL: "${v1Base}",
  apiKey: "${k}",
});

const stream = await client.chat.completions.create({
  model: "fastest",
  stream: true,
  messages: [{ role: "user", content: "Explain sliding-window circuit breakers." }],
});

for await (const chunk of stream) {
  process.stdout.write(chunk.choices[0]?.delta?.content ?? "");
}`,
      curl: `curl -i -X POST ${v1Base}/chat/completions \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer ${k}" \\
  -H "X-OmniRoute-Tenant: demo-workspace" \\
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "What HTTP status code means Too Many Requests?"}]
  }'`,
      cursor: `OpenAI Base URL : ${v1Base}
API Key         : ${k}
Model ID        : auto      (priority + circuit failover)
                  fastest   (lowest latency)
                  cheapest  (lowest $/1M tokens)

# Discover active models:
GET ${v1Base}/models`,
    };
  }

  function renderSnippet(lang) {
    activeLang = lang;
    const code = buildSnippets()[lang];
    if (els.codeBlock) els.codeBlock.textContent = code;
    if (els.codeTabs) {
      els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
        const on = b.getAttribute("data-lang") === lang;
        b.classList.toggle("active", on);
        b.setAttribute("aria-selected", on ? "true" : "false");
      });
    }
    const landingCodeBlock = document.getElementById("landingCodeBlock");
    if (landingCodeBlock) landingCodeBlock.textContent = code;
    const landingTabs = document.getElementById("landingCodeTabs");
    if (landingTabs) {
      landingTabs.querySelectorAll("[data-landing-lang]").forEach((b) => {
        const on = b.getAttribute("data-landing-lang") === lang;
        b.classList.toggle("active", on);
        b.setAttribute("aria-selected", on ? "true" : "false");
      });
    }
  }

  if (els.codeTabs) {
    els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
      b.addEventListener("click", () => renderSnippet(b.getAttribute("data-lang")));
    });
  }
  const landingTabsEl = document.getElementById("landingCodeTabs");
  if (landingTabsEl) {
    landingTabsEl.querySelectorAll("[data-landing-lang]").forEach((b) => {
      b.addEventListener("click", () => renderSnippet(b.getAttribute("data-landing-lang")));
    });
  }

  if (els.copyCodeBtn) {
    els.copyCodeBtn.addEventListener("click", async () => {
      const ok = await UI.copyText(els.codeBlock.textContent);
      els.copyCodeBtn.textContent = ok ? "Copied" : "Copy";
      setTimeout(() => { els.copyCodeBtn.textContent = "Copy"; }, 1400);
    });
  }
  const landingCopyCodeBtn = document.getElementById("landingCopyCodeBtn");
  if (landingCopyCodeBtn) {
    landingCopyCodeBtn.addEventListener("click", async () => {
      const text = document.getElementById("landingCodeBlock")?.textContent || "";
      const ok = await UI.copyText(text);
      landingCopyCodeBtn.textContent = ok ? "Copied" : "Copy";
      setTimeout(() => { landingCopyCodeBtn.textContent = "Copy"; }, 1400);
    });
  }
  if (els.copyBaseUrlBtn) {
    els.copyBaseUrlBtn.addEventListener("click", async () => {
      const ok = await UI.copyText(v1Base);
      els.copyBaseUrlBtn.textContent = ok ? "Copied" : "Copy";
      setTimeout(() => { els.copyBaseUrlBtn.textContent = "Copy"; }, 1400);
    });
  }

  if (els.testConnectionBtn) {
    els.testConnectionBtn.addEventListener("click", async () => {
      els.testConnectionBtn.disabled = true;
      els.connectTestResult.classList.remove("hidden");
      els.connectTestResult.innerHTML = `<div class="skeleton skeleton-line w-60"></div>`;
      const t0 = performance.now();
      try {
        const [hRes, mRes] = await Promise.all([
          fetch("/healthz", { cache: "no-store" }),
          fetch("/v1/models", { headers: authHeaders(), cache: "no-store" }),
        ]);
        const ms = performance.now() - t0;
        if (!hRes.ok || !mRes.ok) throw new Error(`/healthz ${hRes.status}, /v1/models ${mRes.status}`);
        const modelsData = await mRes.json();
        const count = (modelsData.data || []).length;
        els.connectTestResult.innerHTML = `
          <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;">
            ${UI.statusBadgeHTML("ok", "Connected")}
            <span class="mono">${UI.formatMs(ms)} &middot; ${count} models</span>
          </div>`;
      } catch (err) {
        els.connectTestResult.innerHTML = `
          <div class="inline-error-card">
            <strong>Connection check failed</strong>
            <p>${UI.escapeHTML(err.message)}</p>
          </div>`;
      } finally {
        els.testConnectionBtn.disabled = false;
      }
    });
  }

  // Command Palette (Ctrl/Cmd+K)
  let cmdIndex = 0;
  let filteredCmds = [];

  function buildCommands() {
    const cmds = [
      {
        group: "Demo",
        label: "Run 30-second interactive demo",
        sub: "4 real requests: miss, semantic hit, failover, compare",
        hint: "Demo",
        run: () => {
          document.getElementById("console")?.scrollIntoView({ behavior: "smooth" });
          runGuidedDemo();
        },
      },
      {
        group: "Demo",
        label: "Compare all active providers",
        sub: "POST /v1/compare concurrent fan-out",
        hint: "2",
        run: () => {
          switchTab("compare");
          runCompare();
        },
      },
      {
        group: "Demo",
        label: "Clear my session cache",
        sub: "DELETE /v1/cache (scoped to your session)",
        hint: "Clear",
        run: purgeCache,
      },
      {
        group: "Navigation",
        label: "Playground",
        sub: "Route graph and live prompt testing",
        hint: "1",
        run: () => switchTab("playground"),
      },
      {
        group: "Navigation",
        label: "Compare",
        sub: "Side-by-side provider race",
        hint: "2",
        run: () => switchTab("compare"),
      },
      {
        group: "Navigation",
        label: "Cache",
        sub: "L1/L2 hit rate, threshold, and log",
        hint: "3",
        run: () => switchTab("cache"),
      },
      {
        group: "Navigation",
        label: "Providers",
        sub: "Circuits, p50/p95 latencies, and outage simulation",
        hint: "4",
        run: () => switchTab("providers"),
      },
      {
        group: "Navigation",
        label: "Connect",
        sub: "SDK snippets and connection test",
        hint: "5",
        run: () => switchTab("connect"),
      },
      {
        group: "Appearance",
        label: "Toggle light / dark theme",
        sub: "Switch UI theme",
        hint: "Theme",
        run: () => {
          const cur = document.documentElement.getAttribute("data-theme");
          UI.applyTheme(cur === "light" ? "dark" : "light", true);
        },
      },
    ];

    knownProviders.forEach((p) => {
      const isOpen = p.state === "OPEN";
      cmds.push({
        group: "Session circuits",
        label: `${isOpen ? "Reset" : "Simulate outage"}: ${p.display_name || p.name}`,
        sub: `${p.model_id} · ${isOpen ? "Open" : "Closed"}`,
        hint: isOpen ? "Reset" : "Trip",
        run: () => toggleCircuit(p.name, isOpen ? "reset" : "trip"),
      });
    });
    return cmds;
  }

  function openCmdK() {
    if (!els.cmdkModal) return;
    els.cmdkModal.classList.remove("hidden");
    els.cmdkInput.value = "";
    cmdIndex = 0;
    renderCmdK("");
    setTimeout(() => els.cmdkInput.focus(), 10);
  }

  function closeCmdK() {
    if (els.cmdkModal) els.cmdkModal.classList.add("hidden");
  }

  function renderCmdK(q) {
    const needle = q.trim().toLowerCase();
    filteredCmds = buildCommands().filter(
      (c) =>
        c.label.toLowerCase().includes(needle) ||
        c.sub.toLowerCase().includes(needle) ||
        c.group.toLowerCase().includes(needle)
    );
    if (cmdIndex >= filteredCmds.length) cmdIndex = 0;
    if (els.cmdkCountLabel) els.cmdkCountLabel.textContent = `${filteredCmds.length} actions`;

    if (!filteredCmds.length) {
      els.cmdkList.innerHTML = `<div class="text-muted" style="padding:16px;text-align:center;">No matching actions.</div>`;
      return;
    }

    let html = "";
    let lastGroup = "";
    filteredCmds.forEach((c, i) => {
      if (c.group !== lastGroup) {
        lastGroup = c.group;
        html += `<div class="cmdk-group-title">${UI.escapeHTML(c.group)}</div>`;
      }
      html += `
        <button type="button" class="cmdk-item ${i === cmdIndex ? "selected" : ""}" data-cmd-idx="${i}">
          <div>
            <span class="cmdk-item-title">${UI.escapeHTML(c.label)}</span>
            <span class="cmdk-item-sub">${UI.escapeHTML(c.sub)}</span>
          </div>
          <kbd class="kbd">${UI.escapeHTML(c.hint)}</kbd>
        </button>`;
    });
    els.cmdkList.innerHTML = html;

    els.cmdkList.querySelectorAll("[data-cmd-idx]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = parseInt(btn.getAttribute("data-cmd-idx"), 10);
        closeCmdK();
        filteredCmds[idx]?.run();
      });
    });
  }

  if (els.cmdkInput) {
    els.cmdkInput.addEventListener("input", () => {
      cmdIndex = 0;
      renderCmdK(els.cmdkInput.value);
    });
    els.cmdkInput.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        cmdIndex = (cmdIndex + 1) % Math.max(1, filteredCmds.length);
        renderCmdK(els.cmdkInput.value);
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        cmdIndex = (cmdIndex - 1 + Math.max(1, filteredCmds.length)) % Math.max(1, filteredCmds.length);
        renderCmdK(els.cmdkInput.value);
      } else if (e.key === "Enter") {
        e.preventDefault();
        const target = filteredCmds[cmdIndex];
        closeCmdK();
        target?.run();
      } else if (e.key === "Escape") {
        closeCmdK();
      }
    });
  }
  if (els.cmdkModal) {
    els.cmdkModal.addEventListener("click", (e) => {
      if (e.target === els.cmdkModal) closeCmdK();
    });
  }
  [els.appCmdKBtn, els.sidebarCmdK].forEach((btn) => {
    if (btn) btn.addEventListener("click", openCmdK);
  });

  // Global keyboard shortcuts
  window.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (els.cmdkModal.classList.contains("hidden")) openCmdK();
      else closeCmdK();
      return;
    }
    if (e.key === "Escape") {
      if (els.cmdkModal && !els.cmdkModal.classList.contains("hidden")) {
        closeCmdK();
        return;
      }
      if (els.logsDrawer && !els.logsDrawer.classList.contains("is-closed")) {
        setLogsDrawer(false);
        return;
      }
    }
    const tag = (document.activeElement?.tagName || "").toLowerCase();
    if (tag === "input" || tag === "textarea" || tag === "select") return;
    if (e.key === "1") switchTab("playground");
    if (e.key === "2") switchTab("compare");
    if (e.key === "3") switchTab("cache");
    if (e.key === "4") switchTab("providers");
    if (e.key === "5") switchTab("connect");
  });

  // Cold-start ping & public stats
  async function checkHealthAndColdStart() {
    const banner = document.getElementById("coldStartBanner");
    const gates = [els.sendChatBtn, els.runArenaBtn, els.startGuidedDemoBtn, els.emptyCompareBtn].filter(Boolean);
    let settled = false;
    const slowTimer = setTimeout(() => {
      if (!settled && banner) {
        banner.classList.remove("hidden");
        gates.forEach((b) => { b.disabled = true; });
      }
    }, 1500);

    try {
      const res = await fetch("/healthz", { cache: "no-store" });
      settled = true;
      clearTimeout(slowTimer);
      serverHealthy = res.ok;
      if (banner) banner.classList.add("hidden");
      gates.forEach((b) => { b.disabled = false; });
    } catch {
      settled = true;
      clearTimeout(slowTimer);
      setTimeout(checkHealthAndColdStart, 3000);
    }
  }

  async function refreshPublicStats() {
    const strip = document.getElementById("publicProofStrip");
    if (!strip) return;
    try {
      const res = await fetch("/api/stats/public", { cache: "no-store" });
      if (!res.ok) { strip.classList.add("hidden"); return; }
      const d = await res.json();
      if (!d || !d.requests_served) {
        strip.classList.add("hidden");
        return;
      }
      document.getElementById("pubReqCount").textContent = UI.formatCount(d.requests_served);
      document.getElementById("pubCachedMs").textContent = UI.formatMs(d.avg_cached_ms);
      document.getElementById("pubFailovers").textContent = UI.formatCount(d.failovers_handled || 0);
      strip.classList.remove("hidden");
    } catch {
      strip.classList.add("hidden");
    }
  }

  async function fetchGitHubStars() {
    const badge = document.getElementById("githubStarBadge");
    if (!badge) return;
    try {
      const cached = localStorage.getItem("omniroute_gh_stars");
      if (cached) {
        const parsed = JSON.parse(cached);
        if (Date.now() - parsed.ts < 3600 * 1000 && typeof parsed.stars === "number") {
          badge.textContent = UI.formatCount(parsed.stars);
          badge.classList.remove("hidden");
          return;
        }
      }
      const res = await fetch("https://api.github.com/repos/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway");
      if (!res.ok) return;
      const data = await res.json();
      if (typeof data.stargazers_count === "number") {
        localStorage.setItem("omniroute_gh_stars", JSON.stringify({ stars: data.stargazers_count, ts: Date.now() }));
        badge.textContent = UI.formatCount(data.stargazers_count);
        badge.classList.remove("hidden");
      }
    } catch {}
  }

  // Boot
  renderSnippet("python");
  checkHealthAndColdStart();
  refreshPublicStats();
  fetchGitHubStars();
  initEventStream();
  refreshStatus();
  setInterval(refreshStatus, 2000);
})();
