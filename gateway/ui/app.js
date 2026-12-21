(() => {
  const UI = window.OmniUI;
  const mobile = window.OmniMobile;
  const phone = mobile.phone;
  const origin = window.location.origin;
  const v1Base = `${origin}/v1`;
  const isMac = /Mac|iPhone|iPad|iPod/i.test((navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || navigator.userAgent || "");
  const modLabel = isMac ? "⌘" : "Ctrl";
  document.querySelectorAll(".mod-key").forEach((el) => {
    el.textContent = modLabel;
  });

  document.querySelectorAll(".dynamic-base-url").forEach((el) => {
    el.textContent = v1Base;
  });
  const sdkBaseField = document.getElementById("sdkBaseUrlField");
  if (sdkBaseField) sdkBaseField.value = v1Base;
  const heroCliCopy = document.getElementById("heroCliCopy");
  if (heroCliCopy) heroCliCopy.setAttribute("data-copy", v1Base);

  // State
  let activeTab = "playground";
  let activeLang = "python";
  let knownProviders = [];
  let lastRoutedProvider = "";
  let hasCompareRun = false;
  let guidedDemoRunning = false;
  let guidedDemoToken = 0;
  let cmdkReturnFocusEl = null;
  const latencySamples = [];
  const cacheHitSamples = [];
  let sessionEvents = [];

  const els = {
    topThemeBtn: document.getElementById("topThemeBtn"),
    heroCliCopy,
    heroCliStatus: document.getElementById("heroCliStatus"),
    navOpenDemoBtn: document.getElementById("navOpenDemoBtn"),
    heroCmdTrigger: document.getElementById("heroCmdTrigger"),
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
    respHeadersToggle: document.getElementById("respHeadersToggle"),
    respHeadersDrawer: document.getElementById("respHeadersDrawer"),
    copyCurlBtn: document.getElementById("copyCurlBtn"),
    tauQuickBar: document.getElementById("tauQuickBar"),
    chatOutput: document.getElementById("chatOutput"),
    respTelemetryFoot: document.getElementById("respTelemetryFoot"),

    arenaForm: document.getElementById("arenaForm"),
    arenaPromptInput: document.getElementById("arenaPromptInput"),
    mobileComparePrompt: document.getElementById("mobileComparePrompt"),
    mobileCompareLabel: document.getElementById("mobileCompareLabel"),
    runArenaBtn: document.getElementById("runArenaBtn"),
    emptyCompareBtn: document.getElementById("emptyCompareBtn"),
    compareEmptyState: document.getElementById("compareEmptyState"),
    compareResultsWrap: document.getElementById("compareResultsWrap"),
    arenaWallTime: document.getElementById("arenaWallTime"),
    compareTableBody: document.getElementById("compareTableBody"),
    arenaCards: document.getElementById("arenaCards"),
    sparklineBox: document.getElementById("sparklineBox"),
    telemetrySparkline: document.getElementById("telemetrySparkline"),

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
    providersActionNote: document.getElementById("providersActionNote"),
    skippedSummary: document.getElementById("skippedSummary"),
    skippedGrid: document.getElementById("skippedGrid"),

    codeTabs: document.getElementById("codeTabs"),
    codeBlock: document.getElementById("codeBlock"),
    copyCodeBtn: document.getElementById("copyCodeBtn"),
    landingCodeTabs: document.getElementById("landingCodeTabs"),
    landingCodeBlock: document.getElementById("landingCodeBlock"),
    landingCopyCodeBtn: document.getElementById("landingCopyCodeBtn"),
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

  // Optional API Key persistence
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

  // Theme switching (obsidian <-> daylight)
  document.querySelectorAll("[data-theme-toggle]").forEach((button) => {
    button.addEventListener("click", () => {
      const cur = document.documentElement.getAttribute("data-theme");
      UI.applyTheme(cur === "daylight" ? "obsidian" : "daylight", true);
    });
  });
  document.querySelectorAll("[data-set-theme]").forEach((btn) => {
    btn.addEventListener("click", () => UI.applyTheme(btn.getAttribute("data-set-theme"), true));
  });

  // Scroll-driven nav morph and sticky console zoom
  const topNavWrap = document.querySelector(".top-nav-wrap");
  const consoleSection = document.getElementById("console");
  const consoleRunway = document.getElementById("consoleRunway");
  const desktopAppEl = document.getElementById("desktopApp");
  const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

  const clamp01 = (v) => (v < 0 ? 0 : v > 1 ? 1 : v);
  const smoothstep = (v) => {
    const t = clamp01(v);
    return t * t * (3 - 2 * t);
  };

  let navP = 0;
  let stageP = 0;
  let peekP = 0;
  let cursorNearTop = false;
  let cinemaRaf = null;
  let lastCinemaTs = 0;

  function getTargetNavP() {
    return clamp01(window.scrollY / 280);
  }

  function getTargetStageP() {
    if (phone.matches || reducedMotion.matches || !consoleRunway) return 0;
    const rect = consoleRunway.getBoundingClientRect();
    const vh = window.innerHeight || 900;
    const pinnedSpan = Math.max(400, rect.height - vh);
    const enterStart = Math.min(200, vh * 0.22);
    const enterEnd = -220;
    const exitStart = -(pinnedSpan - 240);
    const exitEnd = -(pinnedSpan + Math.min(220, vh * 0.25));
    const tIn = (enterStart - rect.top) / (enterStart - enterEnd);
    const tOut = (rect.top - exitEnd) / (exitStart - exitEnd);
    return Math.min(smoothstep(tIn), smoothstep(tOut));
  }

  function applyCinemaVars() {
    if (topNavWrap) {
      topNavWrap.style.setProperty("--nav-p", navP.toFixed(4));
      const rawVanish = smoothstep((stageP - 0.12) / 0.46);
      const vanish = rawVanish * (1 - peekP);
      topNavWrap.style.setProperty("--nav-vanish", vanish.toFixed(4));
      document.body.classList.toggle("nav-vanished", vanish > 0.65);
    }
    if (consoleSection) {
      consoleSection.style.setProperty("--stage-p", stageP.toFixed(4));
    }
    if (desktopAppEl) {
      desktopAppEl.classList.toggle("is-stage-full", stageP > 0.9985);
    }
  }

  function stepScrollCinema(now) {
    const dt = lastCinemaTs ? Math.min(3, Math.max(0.25, (now - lastCinemaTs) / 16.667)) : 1;
    lastCinemaTs = now;

    const targetNav = getTargetNavP();
    const targetStage = getTargetStageP();
    const targetPeek = cursorNearTop && targetStage > 0.55 ? 1 : 0;

    if (reducedMotion.matches) {
      navP = targetNav;
      stageP = 0;
      peekP = 0;
    } else {
      const aNav = 1 - Math.pow(1 - 0.088, dt);
      const aStage = 1 - Math.pow(1 - 0.105, dt);
      navP += (targetNav - navP) * aNav;
      stageP += (targetStage - stageP) * aStage;
      peekP += (targetPeek - peekP) * aStage;
    }

    const doneNav = Math.abs(targetNav - navP) < 0.0006;
    const doneStage = Math.abs(targetStage - stageP) < 0.0006;
    const donePeek = Math.abs(targetPeek - peekP) < 0.001;

    if (doneNav) navP = targetNav;
    if (doneStage) stageP = targetStage;
    if (donePeek) peekP = targetPeek;

    applyCinemaVars();

    if (doneNav && doneStage && donePeek) {
      cinemaRaf = null;
      lastCinemaTs = 0;
    } else {
      cinemaRaf = requestAnimationFrame(stepScrollCinema);
    }
  }

  function scheduleScrollCinema() {
    if (!cinemaRaf) {
      lastCinemaTs = 0;
      cinemaRaf = requestAnimationFrame(stepScrollCinema);
    }
  }

  window.addEventListener("scroll", scheduleScrollCinema, { passive: true });
  window.addEventListener("resize", scheduleScrollCinema, { passive: true });
  window.addEventListener("mousemove", (e) => {
    if (phone.matches) return;
    const near = e.clientY <= 18 || (cursorNearTop && e.clientY <= 68);
    if (near !== cursorNearTop) {
      cursorNearTop = near;
      scheduleScrollCinema();
    }
  }, { passive: true });

  navP = getTargetNavP();
  stageP = getTargetStageP();
  applyCinemaVars();

  // Scroll reveal
  const revealObserver = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (entry.isIntersecting) entry.target.classList.add("is-visible");
      });
    },
    { threshold: 0.08 }
  );
  document.querySelectorAll(".reveal").forEach((el) => revealObserver.observe(el));

  // Hero Base URL copy pill
  if (els.heroCliCopy) {
    els.heroCliCopy.addEventListener("click", async () => {
      const txt = els.heroCliCopy.getAttribute("data-copy") || v1Base;
      const ok = await UI.copyText(txt);
      if (els.heroCliStatus) els.heroCliStatus.textContent = ok ? "Copied ✓" : "Select";
      setTimeout(() => {
        if (els.heroCliStatus) els.heroCliStatus.textContent = "Copy";
      }, 1500);
    });
  }

  // Tab Navigation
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
      const active = btn.getAttribute("data-tab") === tab;
      btn.classList.toggle("active", active);
      if (active) btn.setAttribute("aria-current", "page");
      else btn.removeAttribute("aria-current");
      if (active && !phone.matches && window.innerWidth <= 1040 && btn.scrollIntoView) {
        btn.scrollIntoView({ behavior: "smooth", inline: "center", block: "nearest" });
      }
    });
    document.querySelectorAll(".tab-view").forEach((view) => {
      view.classList.toggle("active", view.id === `view-${tab}`);
    });
    if (tab === "compare" && hasCompareRun) renderSparkline();
    mobile.onTab(tab);
  }

  document.querySelectorAll(".snav-item").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.getAttribute("data-tab")));
  });
  document.querySelectorAll("[data-jump-tab]").forEach((link) => {
    link.addEventListener("click", (e) => {
      if (phone.matches) return;
      switchTab(link.getAttribute("data-jump-tab"));
      if (!reducedMotion.matches && consoleRunway) {
        e.preventDefault();
        const plateauY = window.scrollY + consoleRunway.getBoundingClientRect().top + 320;
        window.scrollTo({ top: Math.max(0, plateauY), behavior: "smooth" });
      }
    });
  });

  // Collapsible Logs Drawer (closed by default, streams real requests)
  function setLogsDrawer(open, restoreFocus = false) {
    if (!els.logsDrawer) return;
    els.logsDrawer.classList.toggle("is-closed", !open);
    els.logsToggleBtn.setAttribute("aria-expanded", open ? "true" : "false");
    els.logsToggleLabel.textContent = open ? "Close" : "Open";
    if (!open && restoreFocus && els.logsToggleBtn) {
      els.logsToggleBtn.focus();
    }
  }
  if (els.logsToggleBtn) {
    els.logsToggleBtn.addEventListener("click", () => {
      setLogsDrawer(els.logsDrawer.classList.contains("is-closed"));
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
    const maxMs = Math.max(20, ...sessionEvents.slice(0, 40).map((e) => Number(e.latency_ms) || 0));
    els.logsRows.innerHTML = sessionEvents
      .slice(0, 40)
      .map((ev) => {
        const cacheTag = ev.cache || (ev.message ? "event" : "—");
        const isHit = ev.cache === "EXACT_HIT" || ev.cache === "SEMANTIC_HIT";
        const similarity = ev.cache === "SEMANTIC_HIT" ? telemetryNumber(ev.similarity) : null;
        const statusCls = ev.status >= 400 ? "t-err" : "t-ok";
        const ms = Number(ev.latency_ms) || 0;
        const pct = Math.max(4, Math.min(100, Math.round((ms / maxMs) * 100)));
        const details = [
          ["Route", ev.route || "—"],
          ["Provider", ev.provider || "—"],
          ["Cache", cacheTag + (similarity == null ? "" : ` (cos ${similarity.toFixed(2)})`)],
          ["Latency", UI.formatMs(ms)],
          ["Status", String(ev.status || 200)],
        ];
        if (ev.failover_count > 0) details.push(["Failovers", String(ev.failover_count)]);
        if (ev.model) details.push(["Model", ev.model]);
        if (ev.message) details.push(["Note", ev.message]);
        return `
          <details class="log-entry">
            <summary class="log-row">
              <span>${UI.escapeHTML(ev.timestamp || "")}</span>
              <span class="log-col-hide-sm">${UI.escapeHTML(ev.route || "")}</span>
              <span>${UI.escapeHTML(ev.provider || "—")}</span>
              <span>${UI.escapeHTML(cacheTag)}${similarity == null ? "" : ` (${similarity.toFixed(2)})`}</span>
              <span>${UI.formatMs(ev.latency_ms)}</span>
              <span class="${statusCls}">${ev.status || 200}</span>
            </summary>
            <div class="log-detail">
              <div class="log-timing-bar${isHit ? " is-hit" : ""}" aria-hidden="true"><span style="width:${pct}%"></span></div>
              <div class="log-detail-chips">${details.map(([k, v]) => `<span>${UI.escapeHTML(k)}: <b>${UI.escapeHTML(v)}</b></span>`).join("")}</div>
            </div>
          </details>`;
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
    } catch {}
  }

  // Live Status Polling via /api/stats (session-aware, truthful)
  let publicDemoMode = false;
  const keylessModel = "omniroute/keyless";
  const simulatorModel = "omniroute/demo";
  const chatModeNote = document.getElementById("chatModeNote");
  const isSimulated = (p) => p.type === "demo" || p.type === "sandbox";
  const includeLive = document.getElementById("compareIncludeLive");

  async function refreshStatus() {
    try {
      const res = await fetch("/api/stats", { headers: authHeaders(), cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      const providers = data.providers || [];
      knownProviders = providers;
      publicDemoMode = data.demo_mode === true;

      if (els.sessionModeLabel) {
        els.sessionModeLabel.textContent = data.demo_mode ? "Demo · your session" : "Local · session";
        document.getElementById("workspaceSession").textContent = els.sessionModeLabel.textContent;
      }

      const healthyCount = providers.filter((p) => p.state !== "OPEN").length;
      const ratio = `${healthyCount}/${providers.length}`;
      if (els.appHealthy) els.appHealthy.textContent = ratio;
      if (els.sidebarHealthPill) els.sidebarHealthPill.textContent = ratio;
      const simulators = providers.filter(isSimulated);
      document.getElementById("comparePool").textContent = simulators.length === providers.length && providers.length
        ? "Simulators" : "All providers";
      if (includeLive) {
        includeLive.closest("label").classList.toggle("hidden",
          !publicDemoMode || !!els.apiKeyInput?.value.trim() || simulators.length === 0 || simulators.length === providers.length);
      }

      const hasReqs = (data.requests || 0) > 0;
      const totalHits = (data.l1_hits || 0) + (data.l2_hits || 0);
      const hitPct = UI.formatPct(data.hit_rate);
      const savedStr = hasReqs ? UI.formatUSD(data.usd_saved || 0) : "—";
      const savedTip = hasReqs
        ? `$${Number(data.usd_saved || 0).toFixed(5)} saved across ${totalHits} cache ${totalHits === 1 ? "hit" : "hits"}`
        : "No cache savings recorded yet";
      const avgCachedStr =
        totalHits > 0 && data.avg_cached_ms !== null && data.avg_cached_ms !== undefined
          ? UI.formatMs(data.avg_cached_ms)
          : "—";

      if (els.appHitRate) els.appHitRate.textContent = hitPct;
      if (els.appSaved) {
        els.appSaved.textContent = savedStr;
        els.appSaved.setAttribute("title", savedTip);
        els.appSaved.closest(".mini-kpi")?.setAttribute("title", savedTip);
      }
      if (els.sbHitRate) els.sbHitRate.textContent = hitPct;
      if (els.sbHitSplit) els.sbHitSplit.textContent = hasReqs ? `${data.l1_hits || 0} / ${data.l2_hits || 0}` : "—";
      if (els.sbSaved) {
        els.sbSaved.textContent = savedStr;
        els.sbSaved.setAttribute("title", savedTip);
      }
      // Redis only tracks a process-local estimate. It has no session count.
      const entries = data.cache_backend === "redis" && data.session_scoped ? null : data.cache_entries;
      if (els.graphCacheMeta) {
        els.graphCacheMeta.textContent = `embedder: ${data.embedder || "local-semantic-384"} · τ=${els.tauSlider.value} · entries=${entries ?? "—"}`;
      }

      if (els.cacheAvgMs) els.cacheAvgMs.textContent = avgCachedStr;
      if (els.cacheHitPct) els.cacheHitPct.textContent = hitPct;
      if (els.cacheEntriesCount) {
        els.cacheEntriesCount.textContent = entries != null && (hasReqs || entries > 0) ? UI.formatCount(entries) : "—";
      }
      if (els.cacheSavedTotal) {
        els.cacheSavedTotal.textContent = savedStr;
        els.cacheSavedTotal.setAttribute("title", savedTip);
      }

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
            <strong>Cannot reach /api/stats</strong>
            <p>${UI.escapeHTML(err.message)}</p>
            <div><button type="button" class="btn-subtle-xs" id="retryStatsBtn">Retry</button></div>
          </div>`;
        const retryBtn = document.getElementById("retryStatsBtn");
        if (retryBtn) retryBtn.addEventListener("click", refreshStatus);
      }
    }
  }

  // Curved Circuit Tree Branches (preserving commit 0bbf607 aesthetics + friendly names & real p50)
  let graphHTML = "";
  function renderLiveProviderGraph(providers) {
    if (!els.liveProviderGraph) return;
    if (!providers.length) {
      els.liveProviderGraph.innerHTML = `<div class="loading-row">No active providers.</div>`;
      return;
    }
    const html = providers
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
        const label = isOpen ? "Restore" : "Trip";
        return `
        <div class="prov-branch-row ${isOpen ? "is-open" : ""} ${isActive ? "is-active-route" : ""}">
          <div class="prov-branch-left" style="flex:1;min-width:0;">
            <div class="prov-meta-stack">
              <span class="prov-friendly">${UI.escapeHTML(p.display_name || p.name)}</span>
              <span class="prov-model-sub">${UI.escapeHTML(p.model_id)}</span>
            </div>
            ${badge}
          </div>
          <div class="prov-branch-right">
            <span class="prov-lat">${p50}</span>
            <button type="button" class="trip-btn" data-circuit-prov="${UI.escapeHTML(p.name)}" data-circuit-act="${action}" title="${isOpen ? "Restore circuit" : "Simulate outage"}">${label}</button>
          </div>
        </div>`;
      })
      .join("");

    if (html === graphHTML && els.liveProviderGraph.querySelector(".prov-branch-row")) return;
    graphHTML = html;
    els.liveProviderGraph.innerHTML = html;
    els.liveProviderGraph.querySelectorAll("[data-circuit-prov]").forEach((btn) => {
      btn.addEventListener("click", () => {
        toggleCircuit(btn.getAttribute("data-circuit-prov"), btn.getAttribute("data-circuit-act"));
      });
    });
  }

  let providersHTML = "";
  function renderProvidersTable(providers, skipped) {
    if (!els.circuitsTable) return;
    const html = providers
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
              <div class="prov-friendly">${UI.escapeHTML(p.display_name || p.name)}</div>
              <div class="prov-model-sub">${UI.escapeHTML(p.model_id)}<span class="desktop-only"> &middot; ${UI.escapeHTML(p.tier || p.type)}</span></div>
            </td>
            <td>${badge}</td>
            <td class="mono" data-label="Calls">${UI.formatCount(p.calls || 0)}</td>
            <td class="mono" data-label="p50 / p95">${latCell}</td>
            <td class="mono" data-label="$/1M tokens">${price}</td>
            <td>
              <button type="button" class="mobile-only provider-metrics" aria-expanded="false">Metrics</button>
              <button type="button" class="trip-btn" data-op-prov="${UI.escapeHTML(p.name)}" data-op-act="${action}">
                ${isOpen ? "Restore" : "Simulate outage"}
              </button>
            </td>
          </tr>`;
      })
      .join("");

    // Keep rows stable during polling, including an open metrics disclosure.
    if (html !== providersHTML) {
      const expanded = new Set([...els.circuitsTable.querySelectorAll('[aria-expanded="true"]')]
        .map((btn) => btn.nextElementSibling.dataset.opProv));
      providersHTML = html;
      els.circuitsTable.innerHTML = html;
      for (const btn of els.circuitsTable.querySelectorAll("[data-op-prov]")) {
        if (expanded.has(btn.dataset.opProv)) btn.previousElementSibling.setAttribute("aria-expanded", "true");
      }
    }

    const openProvs = providers.filter((p) => p.state !== "CLOSED");
    if (els.resetAllCircuitsBtn) {
      els.resetAllCircuitsBtn.disabled = openProvs.length === 0;
      els.resetAllCircuitsBtn.title = openProvs.length
        ? "Restore all tripped circuits in your session"
        : "All circuits are currently closed";
    }
    if (els.providersActionNote) {
      if (openProvs.length > 0) {
        const openNames = openProvs.map((p) => p.display_name || p.name).join(", ");
        els.providersActionNote.innerHTML = `<span class="ok-dot" style="background:var(--amber);"></span> <span><strong>${UI.escapeHTML(openNames)}</strong> Open in your session. The next Playground request will fail over automatically.</span>`;
        els.providersActionNote.classList.remove("hidden");
      } else {
        els.providersActionNote.classList.add("hidden");
        els.providersActionNote.textContent = "";
      }
    }

    const skipList = Array.isArray(skipped) ? skipped : Object.keys(skipped || {});
    if (els.skippedSummary) {
      els.skippedSummary.textContent = skipList.length
        ? `Bring your own key · ${skipList.length} more providers`
        : "All configured providers active";
    }
    if (els.skippedGrid) {
      els.skippedGrid.innerHTML = skipList.length
        ? skipList.map((name) => `<span class="skip-tag">${UI.escapeHTML(name)}</span>`).join("")
        : `<span class="skip-tag">All provider slots active</span>`;
    }
  }

  els.circuitsTable.addEventListener("click", (event) => {
    const button = event.target.closest("[data-op-prov]");
    if (button) toggleCircuit(button.dataset.opProv, button.dataset.opAct);
  });

  function updateChatModeNote() {
    if (!chatModeNote || !els.modelSelect) return;
    const model = els.modelSelect.value;
    const provider = knownProviders.find((p) => p.name === model);
    const shortName = provider?.display_name || els.modelSelect.selectedOptions[0]?.text.split(" (")[0] || model;
    document.getElementById("routingLabel").textContent = shortName;
    document.getElementById("routingToggle").setAttribute("aria-label", "Routing options, " + shortName);
    if (model === keylessModel) {
      chatModeNote.textContent = phone.matches
        ? "Avoid private information with anonymous providers."
        : "Sends your prompt to an anonymous live provider. Avoid sharing private information. Responses may queue. Web search is unavailable.";
    } else if (model === simulatorModel || (provider && isSimulated(provider))) {
      chatModeNote.textContent = "Uses scripted demo answers to show routing, cache reuse and failover.";
    } else if (provider) {
      chatModeNote.textContent = "Uses the selected upstream or a reported backup. Cache settings apply.";
    } else {
      chatModeNote.textContent = "Uses the selected routing strategy. The response labels its source.";
    }
    els.cachePolicySelect.classList.toggle("hidden", model === keylessModel);
  }

  function pickChatModel(model) {
    els.modelSelect.value = model;
    updateChatModeNote();
  }

  let lastModelOptions = "";
  function syncModelDropdown(providers) {
    if (!els.modelSelect) return;
    const cur = els.modelSelect.value;
    const opts = [
      `<option value="${keylessModel}">Live models (no API key)</option>`,
      `<option value="${simulatorModel}">Simulated demo</option>`,
      `<option value="auto">Auto (priority + failover)</option>`,
      `<option value="fastest">Fastest (lowest latency)</option>`,
      `<option value="cheapest">Cheapest ($/1M tokens)</option>`,
      `<optgroup label="Specific provider">`,
      ...providers.map((p) => `<option value="${UI.escapeHTML(p.name)}">${UI.escapeHTML(p.display_name || p.name)}${isSimulated(p) ? " · simulated" : ""} (${UI.escapeHTML(p.model_id)})</option>`),
      `</optgroup>`,
    ];
    // Don't interrupt an open native picker on each stats refresh.
    const html = opts.join("");
    if (lastModelOptions === html) return;
    lastModelOptions = html;
    els.modelSelect.innerHTML = html;
    if ([...els.modelSelect.options].some((o) => o.value === cur)) {
      els.modelSelect.value = cur;
    }
    updateChatModeNote();
  }

  els.modelSelect?.addEventListener("change", updateChatModeNote);
  phone.addEventListener("change", updateChatModeNote);
  updateChatModeNote();

  async function toggleCircuit(provider, action) {
    let res;
    try {
      res = await fetch("/v1/admin/circuit", {
        method: "POST",
        headers: authHeaders(),
        body: JSON.stringify({ provider, action }),
      });
    } catch (error) {
      UI.showToast(`Circuit ${action} failed: ${error.message}`, "danger");
      return false;
    }
    if (!res.ok) {
      UI.showToast(`Circuit ${action} failed (HTTP ${res.status})`, "danger");
      return false;
    }
    const friendly = knownProviders.find((p) => p.name === provider)?.display_name || provider;
    if (!phone.matches || (!guidedDemoRunning && !els.presetOutageBtn.disabled)) {
      UI.showToast(
        action === "trip" ? `Opened the circuit for ${friendly}` : `Reset the circuit for ${friendly}`,
        action === "trip" ? "info" : "success"
      );
    }
    await refreshStatus();
    return true;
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

  // Cache Threshold & Purge
  function syncTauUI(rawVal) {
    const val = parseFloat(rawVal).toFixed(2);
    if (els.tauSlider) els.tauSlider.value = val;
    if (els.tauVal) els.tauVal.textContent = val;
    if (els.graphCacheMeta) els.graphCacheMeta.textContent = `embedder: local-semantic-384 · τ=${val} (live header)`;
    if (els.tauQuickBar) {
      els.tauQuickBar.querySelectorAll(".tau-pill").forEach((b) => {
        b.classList.toggle("active", b.getAttribute("data-tau") === val);
      });
    }
  }
  if (els.tauSlider) {
    els.tauSlider.addEventListener("input", () => syncTauUI(els.tauSlider.value));
  }
  if (els.tauQuickBar) {
    els.tauQuickBar.querySelectorAll(".tau-pill").forEach((btn) => {
      btn.addEventListener("click", () => {
        const val = btn.getAttribute("data-tau");
        syncTauUI(val);
        UI.showToast(`Threshold τ set to ${val}. Rerun Demo paraphrase to test.`, "success");
      });
    });
  }

  async function purgeCache() {
    const res = await fetch("/v1/cache", { method: "DELETE", headers: authHeaders() });
    if (res.ok) {
      if (els.graphCachePill) els.graphCachePill.textContent = "Cleared";
      UI.showToast("Cleared your session cache", "success");
    }
    await refreshStatus();
  }
  if (els.purgeCacheBtn) els.purgeCacheBtn.addEventListener("click", purgeCache);

  // Prompt char counter & Enter-to-send
  function updateCharCounter() {
    if (!els.promptInput || !els.promptCharCounter) return;
    els.promptCharCounter.textContent = `${els.promptInput.value.length} / 2,000`;
    els.chatForm.classList.toggle("near-limit", els.promptInput.value.length > 1800);
  }
  if (els.promptInput) {
    updateCharCounter();
    els.promptInput.addEventListener("input", updateCharCounter);
    els.promptInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.shiftKey && !e.isComposing && (!phone.matches || e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        els.chatForm.requestSubmit();
      }
    });
  }

  // Playground preset chips
  const seedQuestion = "What HTTP status code means Too Many Requests?";
  const paraphrase = "Which HTTP code is returned when rate limiting / too many requests?";
  function chatBusy() {
    return guidedDemoRunning || els.sendChatBtn.disabled || els.presetOutageBtn.disabled;
  }
  for (const [button, prompt] of [[els.presetAskBtn, seedQuestion], [els.presetParaphraseBtn, paraphrase]]) {
    button.addEventListener("click", () => {
      if (chatBusy()) return;
      if (!phone.matches) {
        pickChatModel(simulatorModel);
        els.cachePolicySelect.value = "";
      }
      dispatchChat({ prompt, model: simulatorModel, cacheDir: "", preset: button });
    });
  }
  if (els.presetOutageBtn) {
    els.presetOutageBtn.addEventListener("click", async () => {
      if (chatBusy()) return;
      if (publicDemoMode && els.apiKeyInput?.value.trim()) {
        UI.showToast("Clear the API key to simulate an outage in your demo session.", "warn");
        return;
      }
      const available = knownProviders.filter((p) => p.state !== "OPEN");
      const target = available.find(isSimulated)?.name;
      if (!target) {
        UI.showToast("No simulated provider is available to trip.", "warn");
        return;
      }
      els.presetOutageBtn.disabled = true;
      const prompt = "Explain sliding-window circuit breakers in two sentences.";
      mobile.beginTrace(prompt, true, els.presetOutageBtn);
      if (phone.matches) els.chatOutput.textContent = "";
      try {
        if (await toggleCircuit(target, "trip")) {
          await refreshStatus();
          await dispatchChat({
            model: target,
            prompt,
            preset: els.presetOutageBtn,
            cacheDir: "bypass",
          });
          if (!phone.matches && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
            await new Promise((r) => setTimeout(r, 1100));
          }
        } else {
          mobile.failTrace("The circuit could not be opened.");
          els.chatOutput.textContent = "Could not open the simulator circuit. Try again.";
        }
      } finally {
        await toggleCircuit(target, "reset");
        await refreshStatus();
        els.presetOutageBtn.disabled = false;
      }
    });
  }

  // Dispatch Chat
  async function dispatchChat(opts = {}) {
    const prompt = (opts.prompt ?? els.promptInput.value).trim();
    if (!prompt) return null;
    if (opts.prompt !== undefined && !phone.matches) {
      els.promptInput.value = prompt;
      updateCharCounter();
    }

    const model = opts.model ?? els.modelSelect.value;
    const stream = opts.stream !== undefined ? opts.stream : els.streamToggle.checked;
    const cacheDir = model === keylessModel ? "bypass" : (opts.cacheDir ?? els.cachePolicySelect.value);
    const tenant = (els.tenantInput ? els.tenantInput.value.trim() : "") || "demo-workspace";
    const tau = els.tauSlider ? els.tauSlider.value : "0.78";
    const simulated = model === simulatorModel || knownProviders.some((p) => p.name === model && isSimulated(p));
    const trySimulated = simulated ? null : () => {
      if (!chatBusy()) dispatchChat({ prompt, model: simulatorModel, cacheDir: "" });
    };
    if (phone.matches && !guidedDemoRunning) els.promptInput.blur();
    mobile.beginTrace(prompt, simulated, opts.preset);

    const extraHeaders = {
      "X-OmniRoute-Tenant": tenant,
      "X-OmniRoute-Cache-Threshold": tau,
    };
    if (cacheDir) extraHeaders["X-OmniRoute-Cache"] = cacheDir;

    els.sendChatBtn.disabled = true;
    els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", stream ? "Connecting" : "Routing");
    els.chatOutput.innerHTML = `<div class="skeleton-row"><div class="skeleton w-60"></div><div class="skeleton w-30"></div></div>`;
    els.respTelemetryFoot.innerHTML = `<span>Awaiting first token...</span>`;

    const t0 = performance.now();
    let gotFirstToken = false;
    const waitTimer = setInterval(() => {
      if (gotFirstToken) return;
      const elapsed = Math.round(performance.now() - t0);
      const secLabel = `${(elapsed / 1000).toFixed(1)}s`;
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", `${stream ? "Connecting" : "Routing"} · ${secLabel}`);
      els.respTelemetryFoot.innerHTML = `<span>Awaiting first token &middot; ${elapsed} ms</span>`;
    }, 100);

    try {
      const res = await fetch("/v1/chat/completions", {
        method: "POST",
        headers: authHeaders(extraHeaders),
        signal: opts.signal,
        body: JSON.stringify({
          model,
          stream,
          messages: [{ role: "user", content: prompt }],
        }),
      });

      if (res.status === 429) {
        clearInterval(waitTimer);
        let errJson = {};
        try { errJson = await res.json(); } catch {}
        const retrySec = Number(errJson?.error?.retry_after_seconds || res.headers.get("Retry-After") || 0);
        const retryHint = retrySec > 0 ? `Retry in ~${retrySec}s.` : "Please wait a few seconds and retry.";
        mobile.failTrace(retryHint, null, "HTTP 429");
        els.respCacheBadge.innerHTML = UI.statusBadgeHTML("warn", "Rate limited (429)");
        els.chatOutput.innerHTML = `
          <div class="rate-limit-card">
            <strong>Rate limit reached (HTTP 429)</strong>
            <p>Public demo caps traffic at 20 requests/min (200/day). ${UI.escapeHTML(retryHint)}</p>
            <div><button type="button" class="btn-subtle-xs" id="retry429ChatBtn">Retry</button></div>
          </div>`;
        document.getElementById("retry429ChatBtn")?.addEventListener("click", () => dispatchChat({ prompt, model, stream, cacheDir }));
        els.respTelemetryFoot.innerHTML = `<span>HTTP 429 &middot; ${UI.escapeHTML(retryHint)}</span>`;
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
      let finishReason = "";
      const formatProseHTML = (raw) =>
        UI.escapeHTML(raw || "")
          .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
          .replace(/`([^`]+)`/g, '<code class="mono-inline">$1</code>');

      if (!stream) {
        gotFirstToken = true;
        clearInterval(waitTimer);
        const data = await res.json();
        els.chatOutput.innerHTML = formatProseHTML(data.choices?.[0]?.message?.content || "");
        meta = data.omniroute;
        finishReason = data.choices?.[0]?.finish_reason || "";
      } else {
        let streamedText = "";
        els.chatOutput.textContent = "";
        const reader = res.body.getReader();
        const dec = new TextDecoder();
        let buf = "";
        let streamError = null;
        let finished = false;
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
            if (payload === "[DONE]") {
              finished = true;
              continue;
            }
            const chunk = JSON.parse(payload);
            const delta = chunk.choices?.[0]?.delta?.content;
            if (delta) {
              if (!gotFirstToken) {
                gotFirstToken = true;
                clearInterval(waitTimer);
                const ttftMs = performance.now() - t0;
                els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", "Streaming");
                document.getElementById("mobileAnswerType").textContent = "Streaming…";
                els.respTelemetryFoot.innerHTML = `<span>First text in ${UI.formatMs(ttftMs)}</span>`;
              }
              streamedText += delta;
              els.chatOutput.innerHTML = formatProseHTML(streamedText);
            }
            if (chunk.error) streamError = chunk.error.message || "The upstream stream failed";
            if (chunk.omniroute) meta = chunk.omniroute;
            finishReason = chunk.choices?.[0]?.finish_reason || finishReason;
          }
        }
        if (streamError) throw new Error(streamError);
        if (!finished) throw new Error("The stream ended before completion.");
      }

      const clientMs = Math.max(0.1, performance.now() - t0);
      const result = recordDispatchTelemetry(prompt, meta, res.headers, clientMs, cacheDir, finishReason, { model, stream, tenant, tau });
      mobile.settleTrace(result, tau);
      if (phone.matches && opts.prompt === undefined && els.promptInput.value.trim() === prompt) {
        els.promptInput.value = "";
        updateCharCounter();
      }
      return result;
    } catch (err) {
      if (opts.signal?.aborted) {
        els.chatOutput.textContent = "Walkthrough stopped.";
        els.respCacheBadge.innerHTML = UI.statusBadgeHTML("miss", "Canceled");
        els.respTelemetryFoot.textContent = "";
        mobile.failTrace("Walkthrough stopped.", null, "Canceled");
        return null;
      }
      mobile.failTrace(err.message, trySimulated);
      const errorTitle = model === keylessModel ? "Live request failed" : "Request failed";
      els.respCacheBadge.innerHTML = UI.statusBadgeHTML("error", errorTitle);
      els.chatOutput.innerHTML = `
        <div class="inline-error-card">
          <strong>${errorTitle}</strong>
          <p>${UI.escapeHTML(err.message)}</p>
          <div class="inline-error-actions">
            <button type="button" class="btn-subtle-xs" id="retryChatBtn">Retry</button>
            ${trySimulated ? '<button type="button" class="btn-subtle-xs" id="desktopTrySimulatedBtn">Try simulated demo</button>' : ""}
          </div>
        </div>`;
      const retry = document.getElementById("retryChatBtn");
      if (retry) retry.addEventListener("click", () => dispatchChat({ prompt, model, stream, cacheDir }));
      const simBtn = document.getElementById("desktopTrySimulatedBtn");
      if (simBtn && trySimulated) simBtn.addEventListener("click", trySimulated);
      els.respTelemetryFoot.innerHTML = `<span>Error &middot; ${UI.escapeHTML(err.message)}</span>`;
      return null;
    } finally {
      clearInterval(waitTimer);
      els.sendChatBtn.disabled = false;
      await refreshStatus();
      refreshPublicStats();
    }
  }

  function cacheOutcomeLabel(state, directive) {
    switch (state) {
      case "MISS": return "Upstream miss";
      case "BYPASS": return directive === "refresh" ? "Fresh answer · refresh" : "Cache bypassed";
      case "BYPASS_ERROR": return "Cache unavailable · routed";
      case "EXACT_HIT": return "L1 exact hit";
      case "SEMANTIC_HIT": return "L2 semantic hit";
      default: return "Cache outcome unavailable";
    }
  }

  function telemetryNumber(value) {
    if (value == null || value === "") return null;
    const number = Number(value);
    return Number.isFinite(number) ? number : null;
  }

  function generationCostLabel(result) {
    const cost = result.cost == null ? "Generation cost unavailable" : UI.formatUSD(result.cost, { perRequest: true });
    return result.saved > 0 ? `${cost} · estimated savings ${UI.formatUSD(result.saved, { perRequest: true })}` : cost;
  }

  let lastPlaygroundCurl = "";
  if (els.respHeadersToggle && els.respHeadersDrawer) {
    els.respHeadersToggle.addEventListener("click", () => {
      const open = els.respHeadersDrawer.classList.toggle("hidden");
      els.respHeadersToggle.setAttribute("aria-expanded", String(!open));
    });
  }
  if (els.copyCurlBtn) {
    let curlReset;
    els.copyCurlBtn.addEventListener("click", async () => {
      if (!lastPlaygroundCurl) return;
      const ok = await UI.copyText(lastPlaygroundCurl);
      if (!ok) {
        UI.showToast("Could not copy cURL command.", "warn");
        return;
      }
      clearTimeout(curlReset);
      els.copyCurlBtn.classList.add("copied");
      els.copyCurlBtn.textContent = "Copied ✓";
      curlReset = setTimeout(() => {
        els.copyCurlBtn.classList.remove("copied");
        els.copyCurlBtn.textContent = "Copy cURL";
      }, 1400);
    });
  }

  function recordDispatchTelemetry(prompt, meta, headers, clientMs, directive, finishReason, reqMeta = {}) {
    const cacheState = meta?.cache || headers.get("X-OmniRoute-Cache");
    const prov = meta?.provider || headers.get("X-OmniRoute-Provider") || "router";
    const mod = meta?.model || headers.get("X-OmniRoute-Model") || "";
    const sim = telemetryNumber(meta?.similarity ?? headers.get("X-OmniRoute-Cache-Similarity"));
    const cost = telemetryNumber(meta?.cost_usd ?? headers.get("X-OmniRoute-Cost-USD"));
    const saved = telemetryNumber(meta?.cost_saved_usd ?? headers.get("X-OmniRoute-Cost-Saved-USD"));
    const failovers = meta?.failover_count ?? parseInt(headers.get("X-OmniRoute-Failover-Count") || "0", 10);
    const serverMs = telemetryNumber(meta?.latency_ms ?? headers.get("X-OmniRoute-Latency-Ms"));
    const ms = serverMs ?? clientMs;
    const isHit = cacheState === "EXACT_HIT" || cacheState === "SEMANTIC_HIT";

    lastRoutedProvider = prov;

    if (els.respHeadersDrawer && els.respHeadersToggle && els.copyCurlBtn) {
      const wireRows = [
        ["X-OmniRoute-Cache", cacheState || "—", isHit],
        ["X-OmniRoute-Provider", prov, false],
        ["X-OmniRoute-Model", mod || "—", false],
        ["X-OmniRoute-Latency-Ms", serverMs != null ? serverMs.toFixed(2) : ms.toFixed(1), isHit],
        ["X-OmniRoute-Failover-Count", String(failovers), false],
      ];
      if (sim != null) wireRows.push(["X-OmniRoute-Cache-Similarity", sim.toFixed(4), isHit]);
      if (cost != null) wireRows.push(["X-OmniRoute-Cost-USD", cost.toFixed(6), false]);
      if (saved > 0) wireRows.push(["X-OmniRoute-Cost-Saved-USD", saved.toFixed(6), true]);
      els.respHeadersDrawer.innerHTML = wireRows
        .map(([k, v, g]) => `<div class="resp-hdr-row"><span class="resp-hdr-k">${UI.escapeHTML(k)}:</span><span class="resp-hdr-v${g ? " is-green" : ""}">${UI.escapeHTML(v)}</span></div>`)
        .join("");
      els.respHeadersToggle.classList.remove("hidden");
      els.copyCurlBtn.classList.remove("hidden");

      const sq = (s) => String(s).replace(/'/g, "'\\''");
      const bodyJson = JSON.stringify({
        model: reqMeta.model || "auto",
        stream: reqMeta.stream !== false,
        messages: [{ role: "user", content: prompt }],
      });
      const hdrParts = [
        `-H 'Content-Type: application/json'`,
        `-H 'X-OmniRoute-Tenant: ${sq(reqMeta.tenant || "demo-workspace")}'`,
        `-H 'X-OmniRoute-Cache-Threshold: ${sq(reqMeta.tau || "0.78")}'`,
      ];
      if (directive) hdrParts.push(`-H 'X-OmniRoute-Cache: ${sq(directive)}'`);
      lastPlaygroundCurl = `curl -iN '${v1Base}/chat/completions' \\\n  ${hdrParts.join(" \\\n  ")} \\\n  -d '${sq(bodyJson)}'`;
    }

    if (els.graphCacheNode) {
      els.graphCacheNode.classList.remove("is-pulse-hit");
      if (isHit) {
        void els.graphCacheNode.offsetWidth;
        els.graphCacheNode.classList.add("is-pulse-hit");
      }
    }
    if (!isHit && els.liveProviderGraph) {
      requestAnimationFrame(() => {
        const activeRow = els.liveProviderGraph.querySelector(".prov-branch-row.is-active-route");
        if (activeRow) {
          activeRow.classList.remove("is-pulse-route");
          void activeRow.offsetWidth;
          activeRow.classList.add("is-pulse-route");
        }
      });
    }

    const label = cacheOutcomeLabel(cacheState, directive);
    const score = cacheState === "SEMANTIC_HIT" && sim != null ? `cos ${sim.toFixed(2)}` : "";
    const outcome = [label, score].filter(Boolean).join(" · ");
    const badge = isHit ? "hit" : failovers > 0 ? "failover" : cacheState === "BYPASS_ERROR" ? "warn" : "miss";
    els.respCacheBadge.innerHTML = UI.statusBadgeHTML(badge, failovers > 0 && !isHit ? `Failover (${failovers}) · ${label}` : outcome);

    const servingProvider = knownProviders.find((p) => p.name === prov);
    const friendly = servingProvider?.display_name || prov;
    const source = servingProvider
      ? isSimulated(servingProvider)
        ? (isHit ? "Cached simulated answer" : "Simulated answer")
        : (isHit ? "Cached model answer" : "Live model answer")
      : "";
    if (els.graphCacheNode) els.graphCacheNode.classList.toggle("flash-hit", isHit);
    if (els.graphCachePill) {
      els.graphCachePill.textContent = `${outcome} → ${friendly}`;
    }
    const costText = cost == null ? "—" : UI.formatUSD(cost, { perRequest: true });
    const chips = [
      ["Source", source || label, isHit],
      ["Provider", `${friendly}${mod ? ` · ${mod}` : ""}`, false],
      ["Latency", UI.formatMs(ms), isHit],
      ["Cost", saved > 0 ? `${costText} (saved ${UI.formatUSD(saved, { perRequest: true })})` : costText, saved > 0],
    ];
    if (failovers > 0) chips.push(["Failovers", String(failovers), false]);
    if (finishReason === "length") chips.push(["Status", "Output limit reached", false]);
    els.respTelemetryFoot.innerHTML = chips
      .map(([k, v, green]) => `<span class="tele-chip"><span class="tele-chip-k">${UI.escapeHTML(k)}</span><span class="tele-chip-v${green ? " is-green" : ""}">${UI.escapeHTML(v)}</span></span>`)
      .join("");

    latencySamples.push(Math.max(0.5, Number(ms)));
    // The SSE event may arrive before or after this response. Sample each completion once.
    cacheHitSamples.push(isHit ? 1 : 0);
    if (latencySamples.length > 20) {
      latencySamples.shift();
      cacheHitSamples.shift();
    }

    return { cacheState, label, score, outcome, isHit, prov, friendly, mod, sim, cost, saved, failovers, ms, serverMs, source, finishReason };
  }

  if (els.chatForm) {
    els.chatForm.addEventListener("submit", (e) => {
      e.preventDefault();
      if (!chatBusy()) dispatchChat();
    });
  }

  // Cache Hit Log Table
  let lastChatLog = "";
  function renderCacheHitLog() {
    if (!els.cacheHitLog) return;
    const chatEvents = sessionEvents.filter((e) => e.route === "/v1/chat/completions" && e.status < 400).slice(0, 20);
    const log = JSON.stringify(chatEvents);
    if (log === lastChatLog) return;
    lastChatLog = log;
    if (!chatEvents.length) {
      els.cacheHitLog.innerHTML = `
        <div class="compare-empty-card">
          <h4>No cache requests recorded yet</h4>
          <p>Run a seed question followed by a paraphrase to see L2 cosine matching in action.</p>
          <button type="button" class="btn-vermilion" id="cacheRunParaphraseBtn">Run paraphrase demo</button>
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
              .map((ev) => {
                const isHit = ev.cache === "EXACT_HIT" || ev.cache === "SEMANTIC_HIT";
                const similarity = ev.cache === "SEMANTIC_HIT" ? telemetryNumber(ev.similarity) : null;
                const simStr = similarity == null ? "—" : similarity.toFixed(2);
                const matched = ev.matched_prompt ? ev.matched_prompt : "—";
                const kind = isHit ? "hit" : ev.cache === "BYPASS_ERROR" ? "warn" : "miss";
                const badge = UI.statusBadgeHTML(kind, cacheOutcomeLabel(ev.cache));
                return `
                  <tr>
                    <td>${UI.escapeHTML(ev.prompt || "—")}${ev.matched_prompt ? '<button class="mobile-only cache-match" type="button" aria-expanded="false" aria-label="Show matched prompt"></button>' : ""}</td>
                    <td data-label="Matched" class="${ev.matched_prompt ? "" : "desktop-only"}" style="color:var(--ink-2);">${UI.escapeHTML(matched)}</td>
                    <td class="mono ${similarity == null ? "desktop-only" : ""}" data-label="Cosine">${simStr}</td>
                    <td class="mono" data-label="Latency">${UI.formatMs(ev.latency_ms)}</td>
                    <td>${badge}</td>
                  </tr>`;
              })
              .join("")}
          </tbody>
        </table>
      </div>`;
  }

  async function runParaphraseDemoFromCache() {
    if (chatBusy()) return;
    switchTab("playground");
    const seed = await dispatchChat({ model: simulatorModel, prompt: seedQuestion, stream: false, cacheDir: "refresh" });
    if (!seed || activeTab !== "playground" || chatBusy()) return;
    const match = await dispatchChat({ model: simulatorModel, prompt: paraphrase, stream: false, cacheDir: "" });
    if (match && activeTab === "playground") switchTab("cache");
  }
  if (els.cacheRunParaphraseBtn) {
    els.cacheRunParaphraseBtn.addEventListener("click", runParaphraseDemoFromCache);
  }

  // Compare Tab
  els.mobileComparePrompt.value = els.arenaPromptInput.value;
  els.mobileComparePrompt.addEventListener("input", () => { els.arenaPromptInput.value = els.mobileComparePrompt.value; });
  els.arenaPromptInput.addEventListener("input", () => { els.mobileComparePrompt.value = els.arenaPromptInput.value; });

  async function runCompare(overridePrompt = null, { guided = false, signal } = {}) {
    if (els.runArenaBtn.disabled || (guidedDemoRunning && !guided)) return null;
    const input = phone.matches ? els.mobileComparePrompt : els.arenaPromptInput;
    const prompt = (overridePrompt ?? input.value).trim();
    if (!prompt) return null;
    if (phone.matches) input.blur();
    if (overridePrompt !== null) els.arenaPromptInput.value = els.mobileComparePrompt.value = prompt;
    const body = { prompt };
    if (guided) {
      body.providers = knownProviders.filter(isSimulated).map((p) => p.name);
    } else if (includeLive?.checked && !includeLive.closest("label").classList.contains("hidden")) {
      body.providers = knownProviders.map((p) => p.name);
    }

    els.runArenaBtn.disabled = true;
    els.mobileCompareLabel.textContent = "Comparing…";
    els.arenaWallTime.textContent = "";
    if (els.compareEmptyState) els.compareEmptyState.classList.add("hidden");
    if (els.compareResultsWrap) els.compareResultsWrap.classList.remove("hidden");
    els.compareTableBody.innerHTML = `<tr><td colspan="4"><div class="skeleton-row"><div class="skeleton w-60"></div><div class="skeleton w-30"></div></div></td></tr>`;
    els.arenaCards.innerHTML = "";

    try {
      const res = await fetch("/v1/compare", {
        method: "POST",
        headers: authHeaders(),
        signal,
        body: JSON.stringify(body),
      });

      if (res.status === 429) {
        let errJson = {};
        try { errJson = await res.json(); } catch {}
        const retrySec = Number(errJson?.error?.retry_after_seconds || res.headers.get("Retry-After") || 0);
        const retryHint = retrySec > 0 ? `Retry in ~${retrySec}s.` : "Please wait a few seconds and retry.";
        els.compareTableBody.innerHTML = `<tr><td colspan="4"><div class="rate-limit-card"><strong>Rate limit reached (HTTP 429)</strong><p>Public demo caps traffic at 20 requests/min (200/day). ${UI.escapeHTML(retryHint)}</p><div><button type="button" class="btn-subtle-xs" id="retry429CompareBtn">Retry</button></div></div></td></tr>`;
        document.getElementById("retry429CompareBtn")?.addEventListener("click", () => runCompare(prompt));
        return null;
      }

      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      hasCompareRun = true;

      if (els.arenaWallTime) els.arenaWallTime.textContent = `Wall time ${UI.formatMs(data.total_wall_ms)}`;

      const results = (data.results || []).slice().sort((a, b) => {
        if (!!a.response !== !!b.response) return a.response ? -1 : 1;
        if (!!a.skipped !== !!b.skipped) return a.skipped ? 1 : -1;
        return (a.latency_ms ?? Infinity) - (b.latency_ms ?? Infinity);
      });
      const winner = results.find((r) => r.response);
      const slowestMs = Math.max(0, ...results.filter((r) => r.response).map((r) => r.latency_ms || 0));

      els.compareTableBody.innerHTML = results
        .map((r) => {
          const provider = knownProviders.find((p) => p.name === r.provider);
          const friendly = provider?.display_name || r.provider;
          const live = provider ? !isSimulated(provider) : false;
          const modeBadge = provider ? `<span class="mode-tag${live ? " is-live" : ""}">${live ? "Live" : "Simulated"}</span>` : "";
          const isWinner = winner && winner.provider === r.provider;
          const barWidth = r.response && slowestMs > 0 ? Math.max(8, Math.round((100 * r.latency_ms) / slowestMs)) : 0;
          const toks = (r.response?.InputTokens || 0) + (r.response?.OutputTokens || 0);
          const status = r.skipped
            ? UI.statusBadgeHTML("warn", "Skipped")
            : r.error
              ? UI.statusBadgeHTML("error", "Error")
              : UI.statusBadgeHTML("closed", isWinner ? "Fastest" : "OK");
          return `
            <tr>
              <td>
                <div class="prov-friendly">${UI.escapeHTML(friendly)} ${status}</div>
                <div class="prov-model-sub">${UI.escapeHTML(r.model || "")}${modeBadge}</div>
              </td>
              <td class="mono">
                <div class="desktop-race-cell">
                  <span>${r.skipped ? "—" : UI.formatMs(r.latency_ms)}</span>
                  ${barWidth > 0 ? `<span class="desktop-race-track${isWinner ? " is-fastest" : ""}" aria-hidden="true"><span style="width:${barWidth}%"></span></span>` : ""}
                </div>
              </td>
              <td class="mono">${r.response ? `${toks} (${r.tokens_per_sec == null ? "—" : `${Math.round(r.tokens_per_sec)}/s`})` : "—"}</td>
              <td class="mono">${r.response ? UI.formatUSD(r.cost, { perRequest: true }) : "—"}</td>
            </tr>`;
        })
        .join("");

      els.arenaCards.innerHTML = results
        .map((r, idx) => {
          const provider = knownProviders.find((p) => p.name === r.provider);
          const friendly = provider?.display_name || r.provider;
          const isFastest = winner && winner.provider === r.provider;
          const body = r.skipped || r.error || r.response?.Text || "—";
          const badge = r.skipped ? "Skipped" : r.error ? "Error" :
            `${isFastest ? "Fastest · " : ""}${UI.formatMs(r.latency_ms)}`;
          const time = r.response ? UI.formatMs(r.latency_ms) : badge;
          const barWidth = r.response && slowestMs > 0 ? 100 * r.latency_ms / slowestMs : 0;
          const mode = provider ? (isSimulated(provider) ? "Simulated" : "Live") : "";
          const metrics = r.response ? [
            (r.response.InputTokens + r.response.OutputTokens) + " tokens",
            r.tokens_per_sec == null ? "" : Math.round(r.tokens_per_sec) + " tokens/s",
            UI.formatUSD(r.cost, { perRequest: true }),
          ].filter(Boolean).join(" · ") : "";
          return `
          <details class="arena-out-card ${isFastest ? "winner" : ""}" ${idx < (phone.matches ? 1 : 2) ? "open" : ""}>
            <summary class="arena-out-head">
              <strong>${UI.escapeHTML(friendly)}${isFastest ? '<span class="mobile-only">Fastest</span>' : ""}</strong>
              <span class="desktop-only ${r.error ? "pill-open" : isFastest ? "pill-closed" : "skip-tag"}">${badge}</span>
              <span class="mobile-only race-time">${UI.escapeHTML(time)}</span>
              ${barWidth > 0 ? `<span class="mobile-only race-track" aria-hidden="true"><span style="width:${barWidth}%"></span></span>` : ""}
              <span class="mobile-only race-model">${UI.escapeHTML(r.model || "")}<span>${mode}</span></span>
            </summary>
            <div class="arena-out-body">${UI.escapeHTML(body)}</div>
            <div class="arena-out-foot desktop-only">
              <span>${UI.escapeHTML(r.model || "")}${mode ? `<span class="mode-tag${mode === "Live" ? " is-live" : ""}">${mode}</span>` : ""}</span>
              <span>${r.response ? UI.formatUSD(r.cost, { perRequest: true }) : "—"}</span>
            </div>
            ${metrics ? `<div class="mobile-only race-metrics">${UI.escapeHTML(metrics)}</div>` : ""}
          </details>`;
        })
        .join("");

      renderSparkline();
      return { data, winner, results };
    } catch (err) {
      els.compareTableBody.innerHTML = `
        <tr><td colspan="4">
          <div class="inline-error-card">
            <strong>Comparison failed</strong>
            <p>${UI.escapeHTML(err.message)}</p>
            <div><button type="button" class="btn-subtle-xs" id="retryCompareBtn">Retry</button></div>
          </div>
        </td></tr>`;
      const retry = document.getElementById("retryCompareBtn");
      if (retry) retry.addEventListener("click", () => runCompare(prompt));
      return null;
    } finally {
      els.runArenaBtn.disabled = false;
      els.mobileCompareLabel.textContent = hasCompareRun ? "Compare again" : "Compare";
      await refreshStatus();
      refreshPublicStats();
    }
  }

  if (els.arenaForm) {
    els.arenaForm.addEventListener("submit", (e) => {
      e.preventDefault();
      runCompare();
    });
  }
  if (els.emptyCompareBtn) els.emptyCompareBtn.addEventListener("click", () => runCompare());

  function renderSparkline() {
    if (!els.sparklineBox || !els.telemetrySparkline) return;
    if (!latencySamples.length) {
      els.sparklineBox.classList.add("hidden");
      return;
    }
    els.sparklineBox.classList.remove("hidden");
    const w = 420;
    const h = 74;
    const pad = 6;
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
    const maxLat = Math.max(120, ...latencySamples);
    let hits = 0;
    const hitRates = cacheHitSamples.map((sample, i) => {
      hits += sample;
      return (hits * 100) / (i + 1);
    });
    els.telemetrySparkline.innerHTML = `
      <line x1="0" y1="${h - pad}" x2="${w}" y2="${h - pad}" stroke="currentColor" stroke-opacity="0.1" stroke-width="1"/>
      <path d="${makePath(latencySamples, maxLat)}" fill="none" stroke="#E85325" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>
      <path d="${makePath(hitRates, 100)}" fill="none" stroke="#22C55E" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>
    `;
  }

  // First-Run 30s Guided Demo
  function setDemoStepState(stepNum, state, descText) {
    const item = els.demoStepper?.querySelector(`[data-demo-step="${stepNum}"]`);
    if (item) {
      if (state) els.demoStepper.querySelector(".is-current")?.classList.remove("is-current");
      item.classList.toggle("is-current", !!state);
      item.classList.remove("is-active", "is-done");
      if (state) item.classList.add(state);
      if (state === "is-active") item.setAttribute("aria-current", "step");
      else item.removeAttribute("aria-current");
    }
    const descEl = document.getElementById(`stepDesc${stepNum}`);
    if (descEl && descText) descEl.textContent = descText;
  }

  function clearHighlights() {
    document.querySelectorAll(".demo-highlight").forEach((el) => el.classList.remove("demo-highlight"));
  }

  function openGuidedDemoCard() {
    if (!els.firstRunCard) return;
    els.firstRunCard.classList.remove("hidden", "tour-summary");
    els.firstRunSub.textContent = phone.matches ? "4 steps with simulated replies" : "Watch the gateway cache and route scripted answers across four steps.";
    els.demoSummaryWrap.classList.add("hidden");
    for (let i = 1; i <= 4; i++) setDemoStepState(i, "");
  }

  let guidedDemoController;

  function dismissGuidedDemo() {
    guidedDemoToken++;
    guidedDemoController?.abort();
    localStorage.setItem("omniroute_demo_done", "1");
    clearHighlights();
    els.firstRunCard.classList.add("hidden");
    els.firstRunCard.classList.remove("tour-running", "tour-summary");
    els.demoSummaryWrap.classList.add("hidden");
  }

  async function runGuidedDemo(fromHero = false) {
    if (chatBusy() || els.runArenaBtn.disabled) return;
    if (!knownProviders.length) await refreshStatus();
    if (guidedDemoRunning) return;
    if (!knownProviders.some(isSimulated)) {
      UI.showToast("No simulated provider is available for the walkthrough.", "warn");
      return;
    }
    if (publicDemoMode && els.apiKeyInput?.value.trim()) {
      UI.showToast("Clear the API key to run the public demo in your session.", "warn");
      return;
    }
    guidedDemoRunning = true;
    const runToken = ++guidedDemoToken;
    guidedDemoController = new AbortController();
    const { signal } = guidedDemoController;
    let trippedProv = "";
    const reduced = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    // Give the highlights and measured outcomes time to register between requests.
    const beat = (ms) => new Promise((resolve) => setTimeout(resolve, reduced ? Math.min(ms, 60) : ms));

    openGuidedDemoCard();
    els.firstRunCard.classList.add("tour-running");
    els.startGuidedDemoBtn.disabled = true;
    els.startGuidedDemoBtn.querySelector(".desktop-only").textContent = "Running demo...";
    els.demoSummaryWrap.classList.add("hidden");

    try {
      if (fromHero && !phone.matches) {
        await beat(300);
        if (runToken !== guidedDemoToken) return;
      }

      switchTab("playground");
      clearHighlights();
      els.playgroundStudioPane?.classList.add("demo-highlight");
      setDemoStepState(1, "is-active", "Streaming initial question...");
      await beat(220);
      if (runToken !== guidedDemoToken) return;

      const r1 = await dispatchChat({
        prompt: "What HTTP status code means Too Many Requests?",
        model: simulatorModel,
        stream: true,
        signal,
        cacheDir: "refresh",
      });
      if (runToken !== guidedDemoToken) return;
      if (!r1 || !r1.prov || r1.prov === "router") throw new Error("The seed request did not report a provider");
      setDemoStepState(1, "is-done", `${r1.label} · ${r1.friendly} · ${UI.formatMs(r1.ms)}`);
      await beat(650);
      if (runToken !== guidedDemoToken) return;

      clearHighlights();
      els.graphCacheNode?.classList.add("demo-highlight");
      setDemoStepState(2, "is-active", "Checking the paraphrase against the cache...");
      await beat(220);
      if (runToken !== guidedDemoToken) return;

      const r2 = await dispatchChat({
        prompt: "Which HTTP code is returned when rate limiting / too many requests?",
        model: simulatorModel,
        stream: true,
        signal,
        cacheDir: "",
      });
      if (runToken !== guidedDemoToken) return;
      if (!r2) throw new Error("Step 2 failed");
      setDemoStepState(2, "is-done", `${r2.outcome} · ${UI.formatMs(r2.ms)} · ${generationCostLabel(r2)}`);
      await beat(650);
      if (runToken !== guidedDemoToken) return;

      clearHighlights();
      els.playgroundGraphPane?.classList.add("demo-highlight");
      setDemoStepState(3, "is-active", `Opening circuit on ${r1.friendly}...`);
      trippedProv = r1.prov;
      if (!await toggleCircuit(r1.prov, "trip")) {
        throw new Error("Could not open the primary circuit.");
      }
      if (runToken !== guidedDemoToken) return;
      await beat(500);
      if (runToken !== guidedDemoToken) return;

      setDemoStepState(3, "is-active", "Bypassing the cache and routing around the open circuit...");
      const r3 = await dispatchChat({
        prompt: "What HTTP status code means Too Many Requests?",
        model: simulatorModel,
        stream: true,
        signal,
        cacheDir: "bypass",
      });
      if (runToken !== guidedDemoToken) return;
      if (!r3) throw new Error("Step 3 failed");
      const relay = r3.failovers > 0 ? `Failover → ${r3.friendly}` : "No failover reported";
      setDemoStepState(3, "is-done", `${relay} · ${UI.formatMs(r3.ms)}`);
      await beat(650);
      if (runToken !== guidedDemoToken) return;

      if (!await toggleCircuit(r1.prov, "reset")) throw new Error("Could not reset the primary circuit.");
      trippedProv = "";
      if (runToken !== guidedDemoToken) return;
      await beat(300);
      if (runToken !== guidedDemoToken) return;

      switchTab("compare");
      clearHighlights();
      setDemoStepState(4, "is-active", "Comparing available providers...");
      await beat(260);
      if (runToken !== guidedDemoToken) return;

      const r4 = await runCompare("Explain sliding-window circuit breakers in two sentences.", { guided: true, signal });
      if (runToken !== guidedDemoToken) return;
      if (!r4?.winner) throw new Error("No provider completed the comparison.");
      const winName = knownProviders.find((p) => p.name === r4.winner.provider)?.display_name || r4.winner.provider;
      setDemoStepState(4, "is-done", `Fastest: ${winName} (${UI.formatMs(r4.winner?.latency_ms)})`);
      await beat(430);
      if (runToken !== guidedDemoToken) return;

      clearHighlights();
      els.demoSummaryGrid.innerHTML = [
        UI.statCardHTML({ label: r1.label, value: UI.formatMs(r1.ms), hint: `${r1.friendly} · ${generationCostLabel(r1)}` }),
        UI.statCardHTML({ label: r2.label, value: UI.formatMs(r2.ms), hint: [r2.score, generationCostLabel(r2)].filter(Boolean).join(" · "), tone: r2.isHit ? "success" : "" }),
        UI.statCardHTML({ label: "Circuit test", value: UI.formatMs(r3.ms), hint: relay }),
        UI.statCardHTML({ label: "Fastest provider", value: UI.formatMs(r4.winner?.latency_ms), hint: winName }),
      ].join("");
      els.demoSummaryWrap.classList.remove("hidden");
      els.firstRunCard.classList.add("tour-summary");
      els.firstRunSub.textContent = phone.matches ? "All 4 steps complete · Simulated replies" :
        "Walkthrough complete. Gateway telemetry comes from the four requests with simulated answers.";
      localStorage.setItem("omniroute_demo_done", "1");
    } catch (err) {
      if (runToken === guidedDemoToken) {
        UI.showToast(`Demo paused: ${err.message}`, "danger");
      }
    } finally {
      if (trippedProv) {
        await toggleCircuit(trippedProv, "reset").catch(() => {});
      }
      clearHighlights();
      guidedDemoController = null;
      guidedDemoRunning = false;
      els.startGuidedDemoBtn.disabled = false;
      els.firstRunCard.classList.remove("tour-running");
      els.startGuidedDemoBtn.querySelector(".desktop-only").textContent = "Start walkthrough";
    }
  }

  if (els.startGuidedDemoBtn) els.startGuidedDemoBtn.addEventListener("click", () => runGuidedDemo(false));
  if (els.skipGuidedDemoBtn) els.skipGuidedDemoBtn.addEventListener("click", dismissGuidedDemo);
  function openLivePlayground() {
    dismissGuidedDemo();
    switchTab("playground");
    pickChatModel(keylessModel);
    if (!phone.matches && (els.promptInput.value === seedQuestion || els.promptInput.value === paraphrase)) {
      els.promptInput.value = "";
      updateCharCounter();
    }
    els.promptInput?.focus({ preventScroll: true });
  }
  els.tryOwnPromptBtn?.addEventListener("click", openLivePlayground);
  if (els.replayDemoBtn) {
    els.replayDemoBtn.addEventListener("click", () => {
      openGuidedDemoCard();
      runGuidedDemo(false);
    });
  }
  if (els.navOpenDemoBtn) {
    els.navOpenDemoBtn.addEventListener("click", () => {
      openGuidedDemoCard();
      runGuidedDemo(true);
    });
  }
  if (els.chatOutput) {
    els.chatOutput.addEventListener("click", (e) => {
      if (e.target && e.target.closest("#emptyStateRunDemoBtn")) {
        openGuidedDemoCard();
        runGuidedDemo(false);
      }
    });
  }

  if (localStorage.getItem("omniroute_demo_done") !== "1") {
    openGuidedDemoCard();
  }
  phone.addEventListener("change", () => {
    if (!guidedDemoRunning && !els.firstRunCard.classList.contains("hidden") && els.demoSummaryWrap.classList.contains("hidden")) {
      openGuidedDemoCard();
    }
  });

  // Dual-view cache bento tile (Pipeline <-> Angular-Wedge Vector Space, from origin/main)
  function initCachePipelineViz() {
    const card = document.getElementById("bentoCacheCard");
    const tabs = document.querySelectorAll(".tile-tab[data-cache-view]");
    const slidePipeline = document.getElementById("cacheSlidePipeline");
    const slideVector = document.getElementById("cacheSlideVector");
    const stages = document.querySelectorAll("#bentoCacheStages .c-stage");
    const rows = document.querySelectorAll("#bentoCacheRows .ctrace-row");
    if (!stages.length || !rows.length) return;

    let paused = false;
    function setView(view, moveFocus = false) {
      document.getElementById("pipelineIntro").textContent = view === "pipeline"
        ? "Try a prompt below to see where a saved answer can replace a provider call."
        : "Questions close enough in meaning can reuse a saved answer.";
      tabs.forEach((t) => {
        const on = t.getAttribute("data-cache-view") === view;
        t.classList.toggle("active", on);
        t.setAttribute("aria-selected", on ? "true" : "false");
        t.setAttribute("tabindex", on ? "0" : "-1");
        if (on && moveFocus) t.focus();
      });
      if (slidePipeline && slideVector) {
        slidePipeline.classList.toggle("active", view === "pipeline");
        slideVector.classList.toggle("active", view === "vector");
      }
    }

    const tabArr = Array.from(tabs);
    tabs.forEach((t, idx) => {
      t.addEventListener("click", () => setView(t.getAttribute("data-cache-view")));
      t.addEventListener("keydown", (e) => {
        if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
          e.preventDefault();
          const nextIdx = (idx + (e.key === "ArrowRight" ? 1 : -1) + tabArr.length) % tabArr.length;
          setView(tabArr[nextIdx].getAttribute("data-cache-view"), true);
        } else if (e.key === "Home") {
          e.preventDefault();
          setView(tabArr[0].getAttribute("data-cache-view"), true);
        } else if (e.key === "End") {
          e.preventDefault();
          setView(tabArr[tabArr.length - 1].getAttribute("data-cache-view"), true);
        }
      });
    });
    if (card) {
      card.addEventListener("mouseenter", () => { paused = true; });
      card.addEventListener("mouseleave", () => { paused = false; });
      card.addEventListener("focusin", () => { paused = true; });
      card.addEventListener("focusout", () => { paused = false; });
    }

    const stageOrder = ["l2", "l1", "miss"];
    let turnTick = 0;

    function highlightStage(mode) {
      rows.forEach((r) => {
        const selected = r.dataset.stagePick === mode;
        r.classList.toggle("is-selected", selected);
        r.setAttribute("aria-pressed", String(selected));
      });
      stages.forEach((s) => {
        const key = s.getAttribute("data-stage");
        s.classList.remove("is-hit", "is-miss", "is-skipped");
        if (mode === "l1") {
          if (key === "l1") s.classList.add("is-hit");
          else s.classList.add("is-skipped");
        } else if (mode === "l2") {
          if (key === "l2") s.classList.add("is-hit");
          else if (key === "miss") s.classList.add("is-skipped");
        } else {
          if (key === "miss") s.classList.add("is-miss");
        }
      });
    }

    rows.forEach((row) => {
      row.addEventListener("click", () => highlightStage(row.getAttribute("data-stage-pick")));
      row.addEventListener("mouseenter", () => highlightStage(row.getAttribute("data-stage-pick")));
    });
    highlightStage("l2");

    setInterval(() => {
      if (paused || phone.matches) return;
      turnTick++;
      if (turnTick % 2 === 1) {
        setView("vector");
      } else {
        setView("pipeline");
        highlightStage(stageOrder[(turnTick / 2) % stageOrder.length]);
      }
    }, 4500);
  }

  // Connect Snippets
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
    "messages": [{"role": "user", "content": "HTTP 429 meaning?"}]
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
    if (els.landingCodeBlock) els.landingCodeBlock.textContent = code;
    if (els.codeTabs) {
      els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
        const isActive = b.getAttribute("data-lang") === lang;
        b.classList.toggle("active", isActive);
        b.setAttribute("aria-selected", isActive ? "true" : "false");
      });
    }
    if (els.landingCodeTabs) {
      els.landingCodeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
        const isActive = b.getAttribute("data-landing-lang") === lang;
        b.classList.toggle("active", isActive);
        b.setAttribute("aria-selected", isActive ? "true" : "false");
      });
    }
  }
  function bindCopyButton(btn, getText) {
    if (!btn) return;
    const label = btn.getAttribute("aria-label");
    const text = btn.querySelector("span");
    let reset;
    btn.addEventListener("click", async () => {
      const ok = await UI.copyText(getText());
      if (!ok) {
        UI.showToast("Could not copy. Select the text to copy it manually.", "warn");
        return;
      }
      clearTimeout(reset);
      btn.classList.add("copied");
      btn.setAttribute("aria-label", "Copied");
      text.textContent = "Copied ✓";
      reset = setTimeout(() => {
        btn.classList.remove("copied");
        btn.setAttribute("aria-label", label);
        text.textContent = "Copy";
      }, 1400);
    });
  }
  if (els.codeTabs) {
    els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
      b.addEventListener("click", () => renderSnippet(b.getAttribute("data-lang")));
    });
  }
  if (els.landingCodeTabs) {
    els.landingCodeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
      b.addEventListener("click", () => renderSnippet(b.getAttribute("data-landing-lang")));
    });
  }
  bindCopyButton(els.copyCodeBtn, () => (els.codeBlock ? els.codeBlock.textContent : ""));
  bindCopyButton(els.landingCopyCodeBtn, () => (els.landingCodeBlock ? els.landingCodeBlock.textContent : ""));
  bindCopyButton(els.copyBaseUrlBtn, () => v1Base);
  if (els.testConnectionBtn) {
    els.testConnectionBtn.addEventListener("click", async () => {
      els.testConnectionBtn.disabled = true;
      els.connectTestResult.classList.remove("hidden");
      els.connectTestResult.innerHTML = `<div class="skeleton w-60"></div>`;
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
        icon: "⚡",
        label: "Run 30-second interactive demo",
        sub: "Fresh answer, paraphrase, circuit test, and comparison",
        hint: "Demo",
        run: () => {
          document.getElementById("console")?.scrollIntoView({ behavior: "smooth" });
          runGuidedDemo();
        },
      },
      {
        group: "Demo",
        icon: "⇄",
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
        icon: "✕",
        label: "Clear my session cache",
        sub: "DELETE /v1/cache (isolated to your session)",
        hint: "Clear",
        run: purgeCache,
      },
      {
        group: "Workspace",
        icon: "⊞",
        label: "Playground",
        sub: "Live routing graph and prompt studio",
        hint: "1",
        run: () => switchTab("playground"),
      },
      {
        group: "Workspace",
        icon: "◈",
        label: "Cache analytics",
        sub: "Hit rate, cosine threshold, and intercept log",
        hint: "3",
        run: () => switchTab("cache"),
      },
      {
        group: "Workspace",
        icon: "⎇",
        label: "Providers & circuits",
        sub: "p50/p95 latencies, $/1M tokens, and BYOK slots",
        hint: "4",
        run: () => switchTab("providers"),
      },
      {
        group: "Workspace",
        icon: "◐",
        label: "Toggle theme: Obsidian / Archival Daylight",
        sub: "Switch dark console and warm archival paper modes",
        hint: "Theme",
        run: () => {
          const cur = document.documentElement.getAttribute("data-theme");
          UI.applyTheme(cur === "daylight" ? "obsidian" : "daylight", true);
        },
      },
    ];

    knownProviders.forEach((p) => {
      const isOpen = p.state === "OPEN";
      cmds.push({
        group: "Session circuits",
        icon: isOpen ? "↺" : "⊘",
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
    cmdkReturnFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    els.cmdkModal.classList.remove("hidden");
    els.cmdkInput.value = "";
    cmdIndex = 0;
    renderCmdK("");
    setTimeout(() => els.cmdkInput.focus(), 10);
  }
  function closeCmdK(restoreFocus = true) {
    if (els.cmdkModal) els.cmdkModal.classList.add("hidden");
    if (restoreFocus && cmdkReturnFocusEl && document.contains(cmdkReturnFocusEl)) {
      cmdkReturnFocusEl.focus();
    }
    cmdkReturnFocusEl = null;
  }

  function renderCmdK(q) {
    const needle = q.trim().toLowerCase();
    filteredCmds = buildCommands().filter(
      (c) =>
        c.label.toLowerCase().includes(needle) ||
        (c.sub || "").toLowerCase().includes(needle) ||
        (c.group || "").toLowerCase().includes(needle)
    );
    if (cmdIndex >= filteredCmds.length) cmdIndex = 0;
    if (els.cmdkCountLabel) els.cmdkCountLabel.textContent = `${filteredCmds.length} actions`;

    if (!filteredCmds.length) {
      els.cmdkList.innerHTML = `<div class="empty-msg" style="padding:18px;text-align:center">No matching commands.</div>`;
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
          <div class="cmdk-item-left">
            <span class="cmdk-ico">${UI.escapeHTML(c.icon || "›")}</span>
            <div class="cmdk-item-text">
              <span class="cmdk-item-title">${UI.escapeHTML(c.label)}</span>
              <span class="cmdk-item-sub">${UI.escapeHTML(c.sub || "")}</span>
            </div>
          </div>
          <kbd class="kbd-sculpt">${UI.escapeHTML(c.hint)}</kbd>
        </button>`;
    });
    els.cmdkList.innerHTML = html;
    const activeItem = els.cmdkList.querySelector(".cmdk-item.selected");
    if (activeItem) activeItem.scrollIntoView({ block: "nearest" });

    els.cmdkList.querySelectorAll("[data-cmd-idx]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = parseInt(btn.getAttribute("data-cmd-idx"), 10);
        closeCmdK(false);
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
        closeCmdK(false);
        target?.run();
      } else if (e.key === "Escape") {
        closeCmdK(true);
      }
    });
  }
  if (els.cmdkModal) {
    els.cmdkModal.addEventListener("click", (e) => {
      if (e.target === els.cmdkModal) closeCmdK();
    });
  }
  [els.heroCmdTrigger, els.appCmdKBtn, els.sidebarCmdK].forEach((btn) => {
    if (btn) btn.addEventListener("click", openCmdK);
  });

  window.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (els.cmdkModal.classList.contains("hidden")) openCmdK();
      else closeCmdK();
      return;
    }
    if (e.key === "Escape") {
      if (els.cmdkModal && !els.cmdkModal.classList.contains("hidden")) {
        closeCmdK(true);
        return;
      }
      if (els.logsDrawer && !els.logsDrawer.classList.contains("is-closed")) {
        setLogsDrawer(false, true);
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

  // Bespoke Machined SVG Pointer (Desktop Fine-Pointer Only, from origin/main)
  function initCustomCursor() {
    const finePointer = window.matchMedia("(pointer: fine)").matches;
    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const ptr = document.getElementById("omniPointer");
    const hud = document.getElementById("omniPointerHud");
    if (!finePointer || reducedMotion || !ptr) return;

    document.body.classList.add("has-custom-cursor");

    function setState(mode, text = "") {
      ptr.classList.remove("state-pointer", "state-labeled", "state-crosshair", "state-text");
      if (mode) ptr.classList.add(`state-${mode}`);
      if (hud) hud.textContent = text;
    }

    function detectContext(target) {
      if (!target || !target.closest) return setState("");
      if (target.closest("input[type='text'], input[type='password'], textarea")) return setState("text");
      if (target.closest("#heroCmdTrigger, #appCmdKBtn, #sidebarCmdK")) return setState("labeled", isMac ? "⌘K" : "CTRL K");
      if (target.closest(".trip-btn")) {
        const txt = (target.closest(".trip-btn").textContent || "TRIP").trim().toUpperCase();
        return setState("labeled", txt.includes("RESET") ? "RESET" : "TRIP");
      }
      if (target.closest("#heroCliCopy, #copyCodeBtn, #landingCopyCodeBtn, #copyBaseUrlBtn")) return setState("labeled", "COPY");
      if (target.closest("#sendChatBtn, #runArenaBtn, #startGuidedDemoBtn")) return setState("labeled", "RUN");
      if (target.closest("a, button, select, label, .exp-pill, .cmdk-item, .snav-item, .ctrace-row, input[type='range'], input[type='checkbox']")) {
        return setState("pointer");
      }
      if (target.closest(".tilted-glass-window, .vector-proj-stage, .logs-drawer-body, .sdk-pre")) {
        return setState("crosshair");
      }
      setState("");
    }

    window.addEventListener(
      "pointermove",
      (e) => {
        ptr.style.transform = `translate3d(${e.clientX}px, ${e.clientY}px, 0)`;
        ptr.classList.add("is-visible");
        detectContext(e.target);
      },
      { passive: true }
    );
    window.addEventListener("pointerdown", () => ptr.classList.add("is-pressed"));
    window.addEventListener("pointerup", () => ptr.classList.remove("is-pressed"));
    document.addEventListener("mouseleave", () => ptr.classList.remove("is-visible"));
  }

  // Cold-start health check & public proof strip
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
      if (banner) banner.classList.add("hidden");
      gates.forEach((b) => { b.disabled = false; });
    } catch {
      settled = true;
      clearTimeout(slowTimer);
      setTimeout(checkHealthAndColdStart, 3000);
    }
  }

  function applyGitHubStars(stars, persist = true) {
    const badge = document.getElementById("githubStarBadge");
    if (!badge || typeof stars !== "number" || stars <= 0) return;
    badge.textContent = `★ ${UI.formatCount(stars)}`;
    badge.classList.remove("hidden");
    if (!persist) return;
    try {
      localStorage.setItem("omniroute_gh_stars", JSON.stringify({ stars, ts: Date.now() }));
    } catch {}
  }

  async function refreshPublicStats() {
    const strip = document.getElementById("publicProofStrip");
    try {
      const res = await fetch("/api/stats/public", { cache: "no-store" });
      if (!res.ok) return;
      const d = await res.json();
      if (d && typeof d.github_stars === "number" && d.github_stars > 0) {
        applyGitHubStars(d.github_stars);
      }
      if (!strip || !d) return;
      const hasTraffic = typeof d.requests_served === "number" && d.requests_served > 0;
      document.getElementById("pubReqCount").textContent = hasTraffic ? UI.formatCount(d.requests_served) : "—";
      document.getElementById("pubCachedMs").textContent =
        hasTraffic && d.avg_cached_ms !== null && d.avg_cached_ms !== undefined ? UI.formatMs(d.avg_cached_ms) : "—";
      document.getElementById("pubFailovers").textContent = hasTraffic ? UI.formatCount(d.failovers_handled || 0) : "—";
      strip.classList.remove("hidden");
    } catch {}
  }

  async function fetchGitHubStars() {
    try {
      const cached = JSON.parse(localStorage.getItem("omniroute_gh_stars") || "null");
      if (cached && typeof cached.stars === "number" && cached.stars > 0) {
        applyGitHubStars(cached.stars, false);
        if (Date.now() - cached.ts < 30 * 60 * 1000) return;
      }
    } catch {}
    try {
      const res = await fetch("https://api.github.com/repos/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway");
      const data = res.ok ? await res.json() : null;
      if (data && typeof data.stargazers_count === "number" && data.stargazers_count > 0) {
        applyGitHubStars(data.stargazers_count);
      }
    } catch {}
  }

  // Demo video theater lightbox (zero video bytes fetched until opened)
  const DEFAULT_DEMO_VIDEO_URL =
    "https://github.com/nikhilsaxena04/OmniRoute-Multi-Provider-LLM-Gateway/releases/download/demo-media-v2/omniroute-demo-web.mp4";
  const filmModal = document.getElementById("filmModal");
  const filmModalStage = document.getElementById("filmModalStage");
  const closeFilmModalBtn = document.getElementById("closeFilmModalBtn");
  let filmReturnFocusEl = null;

  function resolveDemoVideoURL() {
    const meta = document.querySelector('meta[name="omniroute-demo-video-url"]');
    const val = meta ? (meta.getAttribute("content") || "").trim() : "";
    if (val && val !== "__OMNIROUTE_DEMO_VIDEO_URL__") return val;
    return DEFAULT_DEMO_VIDEO_URL;
  }

  function closeFilmModal() {
    if (!filmModal || filmModal.classList.contains("hidden")) return;
    if (filmModalStage) {
      const vid = filmModalStage.querySelector("video");
      if (vid) {
        try { vid.pause(); } catch {}
        vid.removeAttribute("src");
        try { vid.load(); } catch {}
      }
      filmModalStage.innerHTML = "";
    }
    filmModal.classList.add("hidden");
    document.body.style.overflow = "";
    if (filmReturnFocusEl && typeof filmReturnFocusEl.focus === "function") {
      filmReturnFocusEl.focus();
    }
    filmReturnFocusEl = null;
  }

  function openFilmModal(triggerEl) {
    if (!filmModal || !filmModalStage) return;
    filmReturnFocusEl = triggerEl || document.activeElement;
    filmModalStage.innerHTML = "";

    const videoURL = resolveDemoVideoURL();
    const statusPill = document.createElement("div");
    statusPill.className = "film-modal-status";
    statusPill.textContent = "Loading video…";

    const video = document.createElement("video");
    video.className = "film-modal-video";
    video.controls = true;
    video.playsInline = true;
    video.preload = "auto";
    video.setAttribute("playsinline", "");
    video.poster = "/omniroute-poster.webp";

    const source = document.createElement("source");
    source.src = videoURL;
    source.type = "video/mp4";
    video.appendChild(source);

    const hideStatus = () => {
      if (statusPill.parentNode) statusPill.remove();
    };
    video.addEventListener("canplay", hideStatus, { once: true });
    video.addEventListener("playing", hideStatus, { once: true });
    video.addEventListener("error", () => {
      statusPill.innerHTML = `Unable to stream inline. <a href="${UI.escapeHTML(videoURL)}" target="_blank" rel="noopener">Open MP4 directly &#8599;</a>`;
    }, { once: true });

    filmModalStage.appendChild(video);
    filmModalStage.appendChild(statusPill);

    filmModal.classList.remove("hidden");
    document.body.style.overflow = "hidden";
    if (closeFilmModalBtn) closeFilmModalBtn.focus();

    const playPromise = video.play();
    if (playPromise && typeof playPromise.catch === "function") {
      playPromise.catch(() => {});
    }
  }

  function initLaunchFilmModal() {
    document.querySelectorAll("[data-open-film]").forEach((trigger) => {
      trigger.addEventListener("click", (e) => {
        e.preventDefault();
        openFilmModal(trigger);
      });
    });
    if (closeFilmModalBtn) {
      closeFilmModalBtn.addEventListener("click", closeFilmModal);
    }
    if (filmModal) {
      filmModal.addEventListener("click", (e) => {
        if (e.target === filmModal) closeFilmModal();
      });
    }
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape" && filmModal && !filmModal.classList.contains("hidden")) {
        e.preventDefault();
        closeFilmModal();
      }
    });
  }

  function initDesktopHeroTrace() {
    const scene = document.getElementById("tiltScene");
    const btn = document.getElementById("desktopHeroOutageBtn");
    if (!scene || !btn) return;
    const badge = document.getElementById("desktopHeroStatusBadge");
    const label = document.getElementById("desktopHeroOutageLabel");
    const primarySub = document.getElementById("heroPrimarySub");
    const backupSub = document.getElementById("heroBackupSub");
    btn.addEventListener("click", () => {
      const outage = scene.classList.toggle("is-hero-outage");
      btn.setAttribute("aria-checked", String(outage));
      if (label) label.textContent = outage ? "Restore primary" : "Simulate outage";
      if (badge) badge.textContent = outage ? "Failover · Backup active" : "Primary active";
      if (primarySub) primarySub.textContent = outage ? "Open · 429 rate limited" : "Closed · active route";
      if (backupSub) backupSub.textContent = outage ? "Rerouted · 200 OK" : "Standby · failover target";
    });
  }

  // Boot
  mobile.init({
    switchTab,
    runTour: () => runGuidedDemo(true),
    stopTour: () => {
      if (guidedDemoRunning || !els.demoSummaryWrap.classList.contains("hidden")) dismissGuidedDemo();
    },
    commands: openCmdK,
    closeCommands: () => closeCmdK(true),
    closeFilm: closeFilmModal,
  });
  renderSnippet("python");
  initDesktopHeroTrace();
  initLaunchFilmModal();
  initCachePipelineViz();
  initCustomCursor();
  checkHealthAndColdStart();
  refreshPublicStats();
  fetchGitHubStars();
  initEventStream();
  refreshStatus();
  setInterval(refreshStatus, 2000);
  setInterval(refreshPublicStats, 10000);
})();
