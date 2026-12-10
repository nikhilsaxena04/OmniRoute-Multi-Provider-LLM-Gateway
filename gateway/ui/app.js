(() => {
  const origin = window.location.origin;
  const v1Base = `${origin}/v1`;
  const isMac = /Mac|iPhone|iPad|iPod/i.test(navigator.platform || navigator.userAgent || "");
  const modLabel = isMac ? "⌘" : "Ctrl";
  document.querySelectorAll(".mod-key").forEach((el) => {
    el.textContent = modLabel;
  });

  // Populate dynamic URLs across diff, intro, SDK, and terminal
  document.querySelectorAll(".dynamic-base-url").forEach((el) => {
    el.textContent = v1Base;
  });
  const sdkBaseField = document.getElementById("sdkBaseUrlField");
  if (sdkBaseField) sdkBaseField.value = v1Base;
  const termBaseUrl = document.getElementById("termBaseUrl");
  if (termBaseUrl) termBaseUrl.textContent = `"${v1Base}"`;

  // State
  let activeTab = "switchboard";
  let activeLang = "python";
  let knownProviders = [];
  let lastRoutedProvider = "";
  const sessionTraceLog = [];
  const latencySamples = [92, 88, 44, 1.4, 96, 1.2, 41, 1.5]; // Seeded curve replaced as live requests run
  const cacheHitSamples = [0, 0, 20, 45, 40, 62, 58, 74];
  let liveSamplesStarted = false;

  const els = {
    navHealthyBadge: document.getElementById("navHealthyBadge"),
    topThemeBtn: document.getElementById("topThemeBtn"),
    topCmdKBtn: document.getElementById("topCmdKBtn"),
    heroCliCopy: document.getElementById("heroCliCopy"),
    heroCliStatus: document.getElementById("heroCliStatus"),
    heroCmdTrigger: document.getElementById("heroCmdTrigger"),
    bentoCmdK: document.getElementById("bentoCmdK"),
    appCmdKBtn: document.getElementById("appCmdKBtn"),
    sidebarCmdK: document.getElementById("sidebarCmdK"),
    activeBreadcrumb: document.getElementById("activeBreadcrumb"),
    appHealthy: document.getElementById("appHealthy"),
    appHitRate: document.getElementById("appHitRate"),
    appSaved: document.getElementById("appSaved"),
    sidebarCircuitCount: document.getElementById("sidebarCircuitCount"),
    graphCacheNode: document.getElementById("graphCacheNode"),
    graphCachePill: document.getElementById("graphCachePill"),
    graphCacheMeta: document.getElementById("graphCacheMeta"),
    liveProviderGraph: document.getElementById("liveProviderGraph"),
    sbSyncBtn: document.getElementById("sbSyncBtn"),
    sbHitRate: document.getElementById("sbHitRate"),
    sbHitSplit: document.getElementById("sbHitSplit"),
    sbSaved: document.getElementById("sbSaved"),
    chatForm: document.getElementById("chatForm"),
    promptInput: document.getElementById("promptInput"),
    modelSelect: document.getElementById("modelSelect"),
    cachePolicySelect: document.getElementById("cachePolicySelect"),
    streamToggle: document.getElementById("streamToggle"),
    sendChatBtn: document.getElementById("sendChatBtn"),
    respCacheBadge: document.getElementById("respCacheBadge"),
    chatOutput: document.getElementById("chatOutput"),
    respTelemetryFoot: document.getElementById("respTelemetryFoot"),
    arenaForm: document.getElementById("arenaForm"),
    arenaPromptInput: document.getElementById("arenaPromptInput"),
    arenaCountPill: document.getElementById("arenaCountPill"),
    arenaWallTime: document.getElementById("arenaWallTime"),
    runArenaBtn: document.getElementById("runArenaBtn"),
    arenaBars: document.getElementById("arenaBars"),
    arenaCards: document.getElementById("arenaCards"),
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
    circuitsTable: document.getElementById("circuitsTable"),
    resetAllCircuitsBtn: document.getElementById("resetAllCircuitsBtn"),
    skippedSummary: document.getElementById("skippedSummary"),
    skippedGrid: document.getElementById("skippedGrid"),
    codeTabs: document.getElementById("codeTabs"),
    codeBlock: document.getElementById("codeBlock"),
    copyCodeBtn: document.getElementById("copyCodeBtn"),
    apiKeyInput: document.getElementById("apiKeyInput"),
    terminalDrawer: document.getElementById("terminalDrawer"),
    termWirePane: document.getElementById("termWirePane"),
    termSdkPane: document.getElementById("termSdkPane"),
    termDoctorLine: document.getElementById("termDoctorLine"),
    termCollapseBtn: document.getElementById("termCollapseBtn"),
    cmdkModal: document.getElementById("cmdkModal"),
    cmdkInput: document.getElementById("cmdkInput"),
    cmdkList: document.getElementById("cmdkList"),
  };

  function escapeHTML(str) {
    const d = document.createElement("div");
    d.textContent = str ?? "";
    return d.innerHTML;
  }

  // --- AUTH HEADERS ---
  els.apiKeyInput.value = sessionStorage.getItem("omniroute_key") || "";
  els.apiKeyInput.addEventListener("input", () => {
    sessionStorage.setItem("omniroute_key", els.apiKeyInput.value.trim());
    renderSnippet(activeLang);
  });

  function authHeaders(extra = {}) {
    const h = { "Content-Type": "application/json", ...extra };
    const k = els.apiKeyInput.value.trim();
    if (k) h["Authorization"] = `Bearer ${k}`;
    return h;
  }

  // --- THEME SWITCHING (OBSIDIAN <-> ARCHIVAL DAYLIGHT) ---
  function setTheme(theme) {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("omniroute_theme_v2", theme);
    const metaTheme = document.getElementById("metaThemeColor");
    if (metaTheme) {
      metaTheme.setAttribute("content", theme === "daylight" ? "#f5f2ea" : "#07080a");
    }
    if (els.topThemeBtn) {
      const nextLabel = theme === "obsidian" ? "Switch to Archival Daylight" : "Switch to Obsidian Dark";
      els.topThemeBtn.setAttribute("title", nextLabel);
      els.topThemeBtn.setAttribute("aria-label", nextLabel);
      els.topThemeBtn.setAttribute("aria-pressed", theme === "daylight" ? "true" : "false");
    }
    document.querySelectorAll("[data-set-theme]").forEach((btn) => {
      btn.classList.toggle("active", btn.getAttribute("data-set-theme") === theme);
    });
  }

  setTheme(localStorage.getItem("omniroute_theme_v2") || "obsidian");

  els.topThemeBtn.addEventListener("click", () => {
    const cur = document.documentElement.getAttribute("data-theme");
    setTheme(cur === "obsidian" ? "daylight" : "obsidian");
  });
  document.querySelectorAll("[data-set-theme]").forEach((btn) => {
    btn.addEventListener("click", () => setTheme(btn.getAttribute("data-set-theme")));
  });

  // --- SCROLL-AWARE NAVBAR SCRIM & SLOW DAMPED COMPACT CAPSULE MORPH ---
  const topNavWrap = document.querySelector(".top-nav-wrap");
  if (topNavWrap) {
    let navP = 0;
    let navRaf = null;
    const getTargetNavP = () => Math.max(0, Math.min(1, window.scrollY / 320));
    const stepNavMorph = () => {
      const target = getTargetNavP();
      // ~60% slower damped inertia glide into compact floating pill
      navP += (target - navP) * 0.065;
      if (Math.abs(target - navP) < 0.002) {
        navP = target;
        navRaf = null;
      } else {
        navRaf = requestAnimationFrame(stepNavMorph);
      }
      topNavWrap.style.setProperty("--nav-p", navP.toFixed(4));
      topNavWrap.classList.toggle("is-scrolled", navP > 0.28);
    };
    const onNavScroll = () => {
      if (!navRaf) navRaf = requestAnimationFrame(stepNavMorph);
    };
    window.addEventListener("scroll", onNavScroll, { passive: true });
    navP = getTargetNavP();
    topNavWrap.style.setProperty("--nav-p", navP.toFixed(4));
    topNavWrap.classList.toggle("is-scrolled", navP > 0.28);
  }

  // --- SCROLL REVEAL OBSERVER ---
  const observer = new IntersectionObserver(
    (entries) => {
      entries.forEach((entry) => {
        if (entry.isIntersecting) {
          entry.target.classList.add("is-visible");
        }
      });
    },
    { threshold: 0.08 }
  );
  document.querySelectorAll(".reveal").forEach((el) => observer.observe(el));

  // Cross-context clipboard helper (works over both HTTPS/localhost and LAN HTTP on phones)
  async function copyTextSafely(text) {
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch {
        // fall through to textarea fallback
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

  // --- HERO CLI COPY ---
  els.heroCliCopy.addEventListener("click", async () => {
    const txt = els.heroCliCopy.getAttribute("data-copy");
    const ok = await copyTextSafely(txt);
    els.heroCliStatus.textContent = ok ? "Copied ✓" : "Select";
    setTimeout(() => {
      els.heroCliStatus.textContent = "Copy";
    }, 1500);
  });

  // --- TAB NAVIGATION ---
  const tabLabels = {
    switchboard: "switchboard",
    arena: "arena-race",
    cache: "semantic-cache",
    circuits: "circuits",
    sdk: "sdk-wire",
  };

  function switchTab(tab) {
    if (!tabLabels[tab]) return;
    activeTab = tab;
    els.activeBreadcrumb.textContent = tabLabels[tab];
    document.querySelectorAll(".snav-item").forEach((btn) => {
      const active = btn.getAttribute("data-tab") === tab;
      btn.classList.toggle("active", active);
      if (active && window.innerWidth <= 1040 && btn.scrollIntoView) {
        btn.scrollIntoView({ behavior: "smooth", inline: "center", block: "nearest" });
      }
    });
    document.querySelectorAll(".tab-view").forEach((view) => {
      view.classList.toggle("active", view.id === `view-${tab}`);
    });
    if (tab === "arena") renderSparkline();
  }

  document.querySelectorAll(".snav-item").forEach((btn) => {
    btn.addEventListener("click", () => switchTab(btn.getAttribute("data-tab")));
  });
  document.querySelectorAll("[data-jump-tab]").forEach((link) => {
    link.addEventListener("click", () => switchTab(link.getAttribute("data-jump-tab")));
  });

  // --- DOCKED WIRE TERMINAL ---
  function logTerminal(htmlLine) {
    const div = document.createElement("div");
    div.className = "term-line";
    div.innerHTML = htmlLine;
    els.termWirePane.appendChild(div);
    while (els.termWirePane.children.length > 40) {
      els.termWirePane.removeChild(els.termWirePane.firstChild);
    }
    els.termWirePane.scrollTop = els.termWirePane.scrollHeight;
  }

  document.querySelectorAll(".term-tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = btn.getAttribute("data-term");
      document.querySelectorAll(".term-tab").forEach((b) => b.classList.toggle("active", b === btn));
      els.termWirePane.classList.toggle("hidden", target !== "wire");
      els.termSdkPane.classList.toggle("hidden", target !== "sdk-mini");
    });
  });

  els.termCollapseBtn.addEventListener("click", () => {
    const collapsed = els.terminalDrawer.classList.toggle("collapsed");
    els.termCollapseBtn.textContent = collapsed ? "+" : "_";
  });

  // --- LIVE STATUS SYNC ---
  async function refreshStatus() {
    try {
      const res = await fetch("/v1/status", { headers: authHeaders() });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      const providers = data.providers || [];
      knownProviders = providers;

      const ratio = `${data.healthy_providers}/${providers.length}`;
      if (els.navHealthyBadge) els.navHealthyBadge.textContent = ratio;
      els.appHealthy.textContent = ratio;
      els.sidebarCircuitCount.textContent = ratio;
      els.arenaCountPill.textContent = `${providers.length} Active`;

      const c = data.cache || {};
      const hitPct = `${(c.hit_rate_pct || 0).toFixed(1)}%`;
      const savedStr = `$${(c.cost_saved_usd || 0).toFixed(6)}`;
      els.appHitRate.textContent = hitPct;
      els.appSaved.textContent = savedStr;
      els.sbHitRate.textContent = hitPct;
      els.sbHitSplit.textContent = `${c.exact_hits || 0} / ${c.semantic_hits || 0}`;
      els.sbSaved.textContent = savedStr;
      els.graphCacheMeta.textContent = `embedder: ${c.embedder || "local-384"} · tau=${els.tauSlider.value} · entries=${c.entries || 0}`;

      // Cache Lab Tab metrics
      els.cacheHitPct.textContent = hitPct;
      els.cacheEntriesCount.textContent = c.entries ?? 0;
      els.cacheSavedTotal.textContent = savedStr;
      const ex = c.exact_hits || 0;
      const sm = c.semantic_hits || 0;
      const ms = c.misses || 0;
      const tot = Math.max(1, ex + sm + ms);
      els.segL1.style.width = `${(ex / tot) * 100}%`;
      els.segL2.style.width = `${(sm / tot) * 100}%`;
      els.segUp.style.width = `${(ms / tot) * 100}%`;
      els.legL1.textContent = ex;
      els.legL2.textContent = sm;
      els.legMiss.textContent = ms;

      // Update terminal doctor line once cleanly
      if (els.termDoctorLine) {
        const names = providers.map((p) => p.name).join(" · ");
        els.termDoctorLine.innerHTML = `<span class="t-ok">[ACTIVE]</span> ${escapeHTML(names)} <span class="t-dim">| cache=${escapeHTML(c.backend || "memory")} (${escapeHTML(c.embedder || "local-384")})</span>`;
      }

      renderLiveProviderGraph(providers);
      renderCircuitsTable(providers, data.skipped_providers || {});
      syncModelDropdown(providers);
    } catch (err) {
      els.liveProviderGraph.innerHTML = `<div class="loading-row">Cannot reach /v1/status (${escapeHTML(err.message)}). Set API Key in SDK &amp; CLI if auth is enabled.</div>`;
    }
  }

  function renderLiveProviderGraph(providers) {
    if (!providers.length) {
      els.liveProviderGraph.innerHTML = `<div class="loading-row">No active providers.</div>`;
      return;
    }
    els.liveProviderGraph.innerHTML = providers
      .map((p) => {
        const isOpen = p.circuit_state === "OPEN";
        const isActive = lastRoutedProvider === p.name && !isOpen;
        const lat = p.ewma_latency_ms ? `${Math.round(p.ewma_latency_ms)}ms` : "--";
        const pillCls = isOpen ? "pill-open" : "pill-closed";
        const action = isOpen ? "reset" : "trip";
        const label = isOpen ? "Reset" : "Trip";
        return `
        <div class="prov-branch-row ${isOpen ? "is-open" : ""} ${isActive ? "is-active-route" : ""}">
          <div class="prov-branch-left">
            <span class="${isOpen ? "err-dot" : "ok-dot"}"></span>
            <span class="prov-slug" title="${escapeHTML(p.model)}">${escapeHTML(p.name)}</span>
            <span class="${pillCls}">${escapeHTML(p.circuit_state)}</span>
          </div>
          <div class="prov-branch-right">
            <span class="prov-lat">${lat}</span>
            <button type="button" class="trip-btn" data-circuit-prov="${escapeHTML(p.name)}" data-circuit-act="${action}">${label}</button>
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

  function renderCircuitsTable(providers, skipped) {
    els.circuitsTable.innerHTML = providers
      .map((p) => {
        const isOpen = p.circuit_state === "OPEN";
        const action = isOpen ? "reset" : "trip";
        const price = p.input_per_1m === 0 ? "FREE" : `$${p.input_per_1m.toFixed(3)}/1M`;
        return `
        <div class="circuit-op-row">
          <div>
            <strong>${escapeHTML(p.name)}</strong>
            <div style="font-size:10.5px;color:var(--ink-3)">${escapeHTML(p.model)} &middot; ${escapeHTML(p.tier || p.type)}</div>
          </div>
          <div><span class="${isOpen ? "pill-open" : "pill-closed"}">${escapeHTML(p.circuit_state)}</span></div>
          <div>${p.ewma_latency_ms ? Math.round(p.ewma_latency_ms) + "ms" : "--"}</div>
          <div>${price} &middot; ${p.total_calls} calls</div>
          <button type="button" class="trip-btn" data-op-prov="${escapeHTML(p.name)}" data-op-act="${action}">${isOpen ? "Reset Relay" : "Trip Circuit"}</button>
        </div>`;
      })
      .join("");

    els.circuitsTable.querySelectorAll("[data-op-prov]").forEach((btn) => {
      btn.addEventListener("click", () => {
        toggleCircuit(btn.getAttribute("data-op-prov"), btn.getAttribute("data-op-act"));
      });
    });

    const skipEntries = Object.entries(skipped);
    els.skippedSummary.textContent = `${skipEntries.length} ready for .env keys`;
    els.skippedGrid.innerHTML = skipEntries.length
      ? skipEntries.map(([k, v]) => `<span class="skip-tag">${escapeHTML(k)} (${escapeHTML(v)})</span>`).join("")
      : `<span class="skip-tag">All provider slots active!</span>`;
  }

  function syncModelDropdown(providers) {
    const cur = els.modelSelect.value;
    const opts = [
      `<option value="auto">auto (priority + failover)</option>`,
      `<option value="fastest">fastest (EWMA latency)</option>`,
      `<option value="cheapest">cheapest ($/1M tok)</option>`,
      `<optgroup label="Pin Specific Active Provider">`,
      ...providers.map((p) => `<option value="${escapeHTML(p.name)}">${escapeHTML(p.name)} (${escapeHTML(p.model)})</option>`),
      `</optgroup>`,
    ];
    els.modelSelect.innerHTML = opts.join("");
    if ([...els.modelSelect.options].some((o) => o.value === cur)) {
      els.modelSelect.value = cur;
    }
  }

  async function toggleCircuit(provider, action) {
    await fetch("/v1/admin/circuit", {
      method: "POST",
      headers: authHeaders(),
      body: JSON.stringify({ provider, action }),
    });
    logTerminal(
      `<span class="${action === "trip" ? "t-warn" : "t-ok"}">[CIRCUIT]</span> ${escapeHTML(provider)} &rarr; ${action === "trip" ? "OPEN (tripped for chaos failover test)" : "CLOSED (reset)"}`
    );
    await refreshStatus();
  }

  els.sbSyncBtn.addEventListener("click", refreshStatus);

  els.resetAllCircuitsBtn.addEventListener("click", async () => {
    for (const p of knownProviders) {
      if (p.circuit_state !== "CLOSED") {
        await toggleCircuit(p.name, "reset");
      }
    }
  });

  // --- THRESHOLD SLIDER & PURGE CACHE ---
  els.tauSlider.addEventListener("input", () => {
    els.tauVal.textContent = parseFloat(els.tauSlider.value).toFixed(2);
    els.graphCacheMeta.textContent = `tau=${els.tauVal.textContent} (applied live via X-OmniRoute-Cache-Threshold)`;
  });

  async function purgeCache() {
    await fetch("/v1/cache", { method: "DELETE", headers: authHeaders() });
    els.graphCachePill.textContent = "PURGED";
    logTerminal(`<span class="t-warn">[CACHE]</span> DELETE /v1/cache &rarr; L1 + L2 vector store cleared.`);
    await refreshStatus();
  }
  els.purgeCacheBtn.addEventListener("click", purgeCache);

  // --- PROMPT & STREAM EXECUTION ---
  document.querySelectorAll(".exp-pill[data-prompt]").forEach((btn) => {
    btn.addEventListener("click", () => {
      els.promptInput.value = btn.getAttribute("data-prompt");
      els.chatForm.requestSubmit();
    });
  });

  els.promptInput.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === "Enter") {
      e.preventDefault();
      els.chatForm.requestSubmit();
    }
  });

  async function dispatchChat(overridePrompt = null) {
    const prompt = (overridePrompt ?? els.promptInput.value).trim();
    if (!prompt) return;
    if (overridePrompt !== null) els.promptInput.value = prompt;

    const model = els.modelSelect.value;
    const stream = els.streamToggle.checked;
    const cacheDir = els.cachePolicySelect.value;
    const tenant = els.tenantInput.value.trim() || "demo-workspace";
    const tau = els.tauSlider.value;

    const extraHeaders = {
      "X-OmniRoute-Tenant": tenant,
      "X-OmniRoute-Cache-Threshold": tau,
    };
    if (cacheDir) extraHeaders["X-OmniRoute-Cache"] = cacheDir;

    els.sendChatBtn.disabled = true;
    els.respCacheBadge.className = "resp-badge";
    els.respCacheBadge.textContent = stream ? "STREAMING..." : "ROUTING...";
    els.chatOutput.textContent = "";

    const t0 = performance.now();
    try {
      const res = await fetch("/v1/chat/completions", {
        method: "POST",
        headers: authHeaders(extraHeaders),
        body: JSON.stringify({
          model,
          stream,
          messages: [
            { role: "system", content: "You are a sharp, concise systems engineering assistant." },
            { role: "user", content: prompt },
          ],
        }),
      });

      if (!res.ok) {
        throw new Error(`HTTP ${res.status}: ${await res.text()}`);
      }

      let meta = null;
      if (!stream) {
        const data = await res.json();
        els.chatOutput.textContent = data.choices?.[0]?.message?.content || "";
        meta = data.omniroute;
      } else {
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
              if (delta) els.chatOutput.textContent += delta;
              if (chunk.omniroute) meta = chunk.omniroute;
            } catch {
              // ignore heartbeat
            }
          }
        }
      }

      const clientMs = Math.max(1, Math.round(performance.now() - t0));
      recordDispatchTelemetry(prompt, meta, res.headers, clientMs);
    } catch (err) {
      els.chatOutput.textContent = err.message;
      els.respCacheBadge.className = "resp-badge warn";
      els.respCacheBadge.textContent = "ERROR";
      logTerminal(`<span class="t-err">[ERR]</span> POST /v1/chat/completions &rarr; ${escapeHTML(err.message)}`);
    } finally {
      els.sendChatBtn.disabled = false;
      await refreshStatus();
    }
  }

  function recordDispatchTelemetry(prompt, meta, headers, clientMs) {
    const cacheState = meta?.cache || headers.get("X-OmniRoute-Cache") || "MISS";
    const prov = meta?.provider || headers.get("X-OmniRoute-Provider") || "router";
    const mod = meta?.model || headers.get("X-OmniRoute-Model") || "";
    const sim = meta?.similarity || parseFloat(headers.get("X-OmniRoute-Cache-Similarity") || "0");
    const cost = meta?.cost_usd ?? parseFloat(headers.get("X-OmniRoute-Cost-USD") || "0");
    const saved = meta?.cost_saved_usd ?? parseFloat(headers.get("X-OmniRoute-Cost-Saved-USD") || "0");
    const failovers = meta?.failover_count ?? parseInt(headers.get("X-OmniRoute-Failover-Count") || "0", 10);
    const ms = meta?.latency_ms ?? clientMs;
    const isHit = cacheState === "EXACT_HIT" || cacheState === "SEMANTIC_HIT";

    lastRoutedProvider = prov;

    // Update badge & graph cache visual flash
    els.respCacheBadge.className = `resp-badge ${isHit ? "hit" : failovers > 0 ? "warn" : ""}`;
    els.respCacheBadge.textContent =
      cacheState === "SEMANTIC_HIT" && sim > 0 ? `SEMANTIC HIT · cos=${sim.toFixed(3)}` : cacheState;

    els.graphCacheNode.classList.toggle("flash-hit", isHit);
    els.graphCachePill.textContent =
      cacheState === "SEMANTIC_HIT" && sim > 0
        ? `L2 cos=${sim.toFixed(2)} HIT · ${ms}ms`
        : cacheState === "EXACT_HIT"
          ? `L1 EXACT HIT · ${ms}ms`
          : `MISS → ${prov}`;

    const parts = [
      `provider=${prov}${mod ? ` (${mod})` : ""}`,
      `latency=${ms}ms`,
      isHit ? `cost=$0.000000 (saved $${saved.toFixed(6)})` : `cost=$${cost.toFixed(6)}`,
    ];
    if (failovers > 0) parts.push(`failovers=${failovers} rerouted`);
    els.respTelemetryFoot.innerHTML = parts.map((p) => `<span>${escapeHTML(p)}</span>`).join("");

    // Log into live docked wire terminal
    logTerminal(
      `POST /v1/chat/completions <span class="t-ok">200 OK</span> (${ms}ms)  ` +
        `cache=<span class="${isHit ? "t-ok" : "t-dim"}">${escapeHTML(cacheState)}${sim > 0 ? `(cos=${sim.toFixed(2)})` : ""}</span>  ` +
        `provider=${escapeHTML(prov)}` +
        (failovers > 0 ? `  <span class="t-warn">failovers=${failovers}</span>` : "") +
        (isHit && saved > 0 ? `  <span class="t-ok">saved=$${saved.toFixed(6)}</span>` : `  cost=$${cost.toFixed(6)}`)
    );

    // Record in session hit table & sparkline
    sessionTraceLog.unshift({ prompt, cacheState, sim, ms, prov, saved, cost });
    if (sessionTraceLog.length > 15) sessionTraceLog.pop();
    renderCacheHitLog();

    if (!liveSamplesStarted) {
      liveSamplesStarted = true;
      latencySamples.length = 0;
      cacheHitSamples.length = 0;
    }
    latencySamples.push(Math.max(1, ms));
    const hitsSoFar = sessionTraceLog.filter((x) => x.cacheState === "EXACT_HIT" || x.cacheState === "SEMANTIC_HIT").length;
    cacheHitSamples.push(Math.round((hitsSoFar / sessionTraceLog.length) * 100));
    if (latencySamples.length > 20) {
      latencySamples.shift();
      cacheHitSamples.shift();
    }
    renderSparkline();

    const cachedLatencies = sessionTraceLog.filter((x) => x.cacheState.includes("HIT")).map((x) => x.ms);
    if (cachedLatencies.length) {
      const avg = cachedLatencies.reduce((a, b) => a + b, 0) / cachedLatencies.length;
      els.cacheAvgMs.textContent = `${avg.toFixed(1)} ms`;
    }
  }

  function renderCacheHitLog() {
    if (!sessionTraceLog.length) return;
    els.cacheHitLog.innerHTML = sessionTraceLog
      .map((item) => {
        const isHit = item.cacheState === "EXACT_HIT" || item.cacheState === "SEMANTIC_HIT";
        const shortP = item.prompt.length > 54 ? item.prompt.slice(0, 54) + "..." : item.prompt;
        return `
        <div class="hit-log-row">
          <span>${escapeHTML(shortP)}</span>
          <span class="${isHit ? "pill-closed" : "skip-tag"}">${escapeHTML(item.cacheState)}${item.sim > 0 ? " " + item.sim.toFixed(2) : ""}</span>
          <span>${item.ms}ms</span>
          <span class="${isHit ? "kpi-green" : ""}">${isHit ? "$0.0000" : "$" + item.cost.toFixed(6)}</span>
        </div>`;
      })
      .join("");
  }

  els.chatForm.addEventListener("submit", (e) => {
    e.preventDefault();
    dispatchChat();
  });

  // --- TAB 2: ARENA RACE (/v1/compare) ---
  async function runArena() {
    const prompt = els.arenaPromptInput.value.trim();
    if (!prompt) return;
    els.runArenaBtn.disabled = true;
    els.arenaBars.innerHTML = `<div class="empty-msg">Fanning out goroutines across all active providers...</div>`;
    els.arenaCards.innerHTML = "";

    try {
      const res = await fetch("/v1/compare", {
        method: "POST",
        headers: authHeaders(),
        body: JSON.stringify({ prompt }),
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      els.arenaWallTime.textContent = `Wall time: ${data.total_wall_ms}ms`;

      const results = (data.results || []).slice().sort((a, b) => {
        if (!!a.error !== !!b.error) return a.error ? 1 : -1;
        return (a.latency_ms || 0) - (b.latency_ms || 0);
      });

      const maxMs = Math.max(1, ...results.map((r) => r.latency_ms || 1));
      const winner = results.find((r) => !r.error);

      els.arenaBars.innerHTML = results
        .map((r, idx) => {
          const pct = Math.max(5, Math.min(100, ((r.latency_ms || 1) / maxMs) * 100));
          const isFastest = winner && winner.provider === r.provider;
          const barCls = r.error ? "err" : isFastest ? "fastest" : idx === results.length - 1 ? "slow" : "";
          const meta = r.error
            ? `ERR · ${Math.round(r.latency_ms)}ms`
            : `${Math.round(r.latency_ms)}ms · ${Math.round(r.tokens_per_sec || 0)} tok/s${isFastest ? " · FASTEST" : ""}`;
          return `
          <div>
            <div class="race-item-head">
              <strong>${escapeHTML(r.provider)}</strong>
              <span style="color:${isFastest ? "var(--green-text)" : r.error ? "var(--red)" : "var(--ink-2)"}">${escapeHTML(meta)}</span>
            </div>
            <div class="race-bar-track"><div class="race-bar-fill ${barCls}" style="width:${pct}%"></div></div>
          </div>`;
        })
        .join("");

      els.arenaCards.innerHTML = results
        .map((r) => {
          const isFastest = winner && winner.provider === r.provider;
          const body = r.error ? `[UPSTREAM ERROR]\n${r.error}` : r.response?.Text || "";
          const toks = (r.response?.InputTokens || 0) + (r.response?.OutputTokens || 0);
          return `
          <article class="arena-out-card">
            <div class="arena-out-head">
              <strong>${escapeHTML(r.provider)}</strong>
              <span class="${r.error ? "pill-open" : isFastest ? "pill-closed" : "skip-tag"}">${r.error ? "ERR" : isFastest ? "FASTEST · " + Math.round(r.latency_ms) + "ms" : Math.round(r.latency_ms) + "ms"}</span>
            </div>
            <div class="arena-out-body">${escapeHTML(body)}</div>
            <div class="arena-out-foot">${toks} tok &middot; $${(r.cost || 0).toFixed(6)} &middot; ${escapeHTML(r.model || "")}</div>
          </article>`;
        })
        .join("");

      if (winner) {
        logTerminal(
          `POST /v1/compare <span class="t-ok">200 OK</span> (wall=${data.total_wall_ms}ms)  winner=<span class="t-ok">${escapeHTML(winner.provider)}</span> (${Math.round(winner.latency_ms)}ms)`
        );
      }
      renderSparkline();
    } catch (err) {
      els.arenaBars.innerHTML = `<div class="empty-msg">Compare failed: ${escapeHTML(err.message)}</div>`;
    } finally {
      els.runArenaBtn.disabled = false;
      await refreshStatus();
    }
  }

  els.arenaForm.addEventListener("submit", (e) => {
    e.preventDefault();
    runArena();
  });

  // --- SVG DUAL-LINE SPARKLINE ---
  function renderSparkline() {
    const svg = els.telemetrySparkline;
    if (!svg) return;
    const w = 420;
    const h = 74;
    const pad = 6;
    const makePath = (vals, maxVal) => {
      if (!vals.length) return "";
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
    const latPath = makePath(latencySamples, maxLat);
    const hitPath = makePath(cacheHitSamples, 100);
    svg.innerHTML = `
      <line x1="0" y1="${h - pad}" x2="${w}" y2="${h - pad}" stroke="currentColor" stroke-opacity="0.1" stroke-width="1"/>
      <path d="${latPath}" fill="none" stroke="#E85325" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>
      <path d="${hitPath}" fill="none" stroke="#22C55E" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/>
    `;
  }

  // --- TAB 5: SDK SNIPPETS ---
  function buildSnippets() {
    const k = els.apiKeyInput.value.trim() || "omniroute-local";
    return {
      python: `from openai import OpenAI

client = OpenAI(
    base_url="${v1Base}",
    api_key="${k}",
)

resp = client.chat.completions.create(
    model="auto",  # "auto" | "fastest" | "cheapest" | provider name
    messages=[
        {"role": "system", "content": "Answer concisely."},
        {"role": "user", "content": "What HTTP status code means Too Many Requests?"},
    ],
    extra_headers={"X-OmniRoute-Tenant": "acme-prod"},
)

print(resp.choices[0].message.content)
print("Telemetry:", resp.omniroute)`,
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
      cursor: `OpenAI Base URL : ${v1Base}
API Key         : ${k}
Model ID        : auto      (priority + circuit failover)
                  fastest   (EWMA lowest latency)
                  cheapest  (lowest $/1M healthy provider)

# Discover active models:
GET ${v1Base}/models`,
      curl: `curl -i -X POST ${v1Base}/chat/completions \\
  -H "Content-Type: application/json" \\
  -H "Authorization: Bearer ${k}" \\
  -H "X-OmniRoute-Tenant: demo-workspace" \\
  -d '{
    "model": "auto",
    "messages": [{"role": "user", "content": "What HTTP status code means Too Many Requests?"}]
  }'`,
    };
  }

  function renderSnippet(lang) {
    activeLang = lang;
    els.codeBlock.textContent = buildSnippets()[lang];
    els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-lang") === lang);
    });
  }

  els.codeTabs.querySelectorAll(".sdk-tab").forEach((b) => {
    b.addEventListener("click", () => renderSnippet(b.getAttribute("data-lang")));
  });

  els.copyCodeBtn.addEventListener("click", async () => {
    const ok = await copyTextSafely(els.codeBlock.textContent);
    els.copyCodeBtn.textContent = ok ? "Copied ✓" : "Copy Wire";
    setTimeout(() => {
      els.copyCodeBtn.textContent = "Copy Wire";
    }, 1400);
  });

  // --- INTERACTIVE ROTATING DUAL-VIEW CACHE TILE (Pipeline <-> 2D Vector Projection) ---
  function initCachePipelineViz() {
    const card = document.getElementById("bentoCacheCard");
    const tabs = document.querySelectorAll(".tile-tab[data-cache-view]");
    const slidePipeline = document.getElementById("cacheSlidePipeline");
    const slideVector = document.getElementById("cacheSlideVector");
    const stages = document.querySelectorAll("#bentoCacheStages .c-stage");
    const rows = document.querySelectorAll("#bentoCacheRows .ctrace-row");
    if (!stages.length || !rows.length) return;

    let currentView = "pipeline";
    let paused = false;

    function setView(view) {
      currentView = view;
      tabs.forEach((t) => {
        const on = t.getAttribute("data-cache-view") === view;
        t.classList.toggle("active", on);
        t.setAttribute("aria-selected", on ? "true" : "false");
      });
      if (slidePipeline && slideVector) {
        slidePipeline.classList.toggle("active", view === "pipeline");
        slideVector.classList.toggle("active", view === "vector");
      }
    }

    tabs.forEach((t) => {
      t.addEventListener("click", () => setView(t.getAttribute("data-cache-view")));
    });

    if (card) {
      card.addEventListener("mouseenter", () => { paused = true; });
      card.addEventListener("mouseleave", () => { paused = false; });
    }

    // Gentle auto-rotation between Pipeline and Vector Space on its turn (pauses on hover)
    const stageOrder = ["l2", "l1", "miss"];
    let turnTick = 0;

    function highlightStage(mode) {
      rows.forEach((r) => r.classList.toggle("is-selected", r.getAttribute("data-stage-pick") === mode));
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
      if (paused) return;
      turnTick++;
      if (turnTick % 2 === 1) {
        setView("vector");
      } else {
        setView("pipeline");
        highlightStage(stageOrder[(turnTick / 2) % stageOrder.length]);
      }
    }, 4500);
  }

  // --- RAYCAST × LINEAR ⌘K COMMAND PALETTE ---
  let cmdIndex = 0;

  function buildCommands() {
    const base = [
      {
        group: "Quick Actions",
        icon: "⚡",
        label: "Run Seed → Paraphrase Semantic Cache Demo",
        sub: "Fires 1A then 1B to trigger a live <2ms L2 hit",
        hint: "1A→1B",
        run: async () => {
          scrollToConsole("switchboard");
          await dispatchChat("What HTTP status code means 'Too Many Requests'?");
          setTimeout(() => dispatchChat("Which HTTP code is returned when rate limiting / too many requests?"), 180);
        },
      },
      {
        group: "Quick Actions",
        icon: "⚑",
        label: "Race All Active Models",
        sub: "POST /v1/compare concurrent goroutine fan-out",
        hint: "R",
        run: () => {
          scrollToConsole("arena");
          runArena();
        },
      },
      {
        group: "Quick Actions",
        icon: "⧉",
        label: "Copy OpenAI Python SDK Wire",
        sub: `Pre-filled with ${v1Base}`,
        hint: "C",
        run: async () => {
          await copyTextSafely(buildSnippets().python);
          logTerminal(`<span class="t-ok">[COPIED]</span> OpenAI Python SDK snippet copied to clipboard.`);
        },
      },
      {
        group: "Quick Actions",
        icon: "✕",
        label: "Purge L1 / L2 Semantic Cache",
        sub: "DELETE /v1/cache · clears stored vectors",
        hint: "P",
        run: () => purgeCache(),
      },
      {
        group: "Workspace",
        icon: "⊞",
        label: "Switchboard & Live Routing Graph",
        sub: "Interactive topology + Prompt Studio",
        hint: "1",
        run: () => scrollToConsole("switchboard"),
      },
      {
        group: "Workspace",
        icon: "◈",
        label: "Semantic Cache Analytics",
        sub: "Hit distribution, cosine τ slider & trace log",
        hint: "3",
        run: () => scrollToConsole("cache"),
      },
      {
        group: "Workspace",
        icon: "⎇",
        label: "Circuits & Inactive Cloud Slots",
        sub: "Inspect rate buckets & .env auto-activation",
        hint: "4",
        run: () => scrollToConsole("circuits"),
      },
      {
        group: "Workspace",
        icon: "◐",
        label: "Toggle Theme: Obsidian / Archival Daylight",
        sub: "Switch dark console and daylight paper modes",
        hint: "D",
        run: () => {
          const cur = document.documentElement.getAttribute("data-theme");
          setTheme(cur === "obsidian" ? "daylight" : "obsidian");
        },
      },
    ];

    knownProviders.forEach((p) => {
      const isOpen = p.circuit_state === "OPEN";
      const lat = p.ewma_latency_ms ? `${Math.round(p.ewma_latency_ms)}ms` : "--";
      base.push({
        group: "Live Circuits",
        icon: isOpen ? "↺" : "⊘",
        label: `${isOpen ? "Reset" : "Trip"} Circuit: ${p.name}`,
        sub: `${p.circuit_state} · ${p.model} · ${lat}`,
        hint: isOpen ? "RESET" : "TRIP",
        run: () => {
          scrollToConsole("switchboard");
          toggleCircuit(p.name, isOpen ? "reset" : "trip");
        },
      });
    });

    return base;
  }

  function scrollToConsole(tab) {
    if (tab) switchTab(tab);
    document.getElementById("console").scrollIntoView({ behavior: "smooth" });
  }

  function openCmdK() {
    els.cmdkModal.classList.remove("hidden");
    els.cmdkInput.value = "";
    cmdIndex = 0;
    renderCmdK("");
    setTimeout(() => els.cmdkInput.focus(), 10);
  }

  function closeCmdK() {
    els.cmdkModal.classList.add("hidden");
  }

  let filteredCmds = [];
  function renderCmdK(q) {
    const needle = q.trim().toLowerCase();
    filteredCmds = buildCommands().filter(
      (c) =>
        c.label.toLowerCase().includes(needle) ||
        (c.sub || "").toLowerCase().includes(needle) ||
        (c.group || "").toLowerCase().includes(needle)
    );
    if (cmdIndex >= filteredCmds.length) cmdIndex = 0;

    const countEl = document.getElementById("cmdkCountLabel");
    if (countEl) {
      countEl.textContent = `${filteredCmds.length} command${filteredCmds.length === 1 ? "" : "s"}`;
    }

    if (!filteredCmds.length) {
      els.cmdkList.innerHTML = `<div class="empty-msg" style="padding:18px;text-align:center">No matching commands.</div>`;
      return;
    }

    let html = "";
    let lastGroup = "";
    filteredCmds.forEach((c, i) => {
      if (c.group !== lastGroup) {
        lastGroup = c.group;
        html += `<div class="cmdk-group-title">${escapeHTML(c.group)}</div>`;
      }
      html += `
        <button type="button" class="cmdk-item ${i === cmdIndex ? "selected" : ""}" data-cmd-idx="${i}">
          <div class="cmdk-item-left">
            <span class="cmdk-ico">${escapeHTML(c.icon || "›")}</span>
            <div class="cmdk-item-text">
              <span class="cmdk-item-title">${escapeHTML(c.label)}</span>
              <span class="cmdk-item-sub">${escapeHTML(c.sub || "")}</span>
            </div>
          </div>
          <kbd class="kbd-sculpt">${escapeHTML(c.hint)}</kbd>
        </button>`;
    });

    els.cmdkList.innerHTML = html;

    const activeItem = els.cmdkList.querySelector(".cmdk-item.selected");
    if (activeItem) activeItem.scrollIntoView({ block: "nearest" });

    els.cmdkList.querySelectorAll("[data-cmd-idx]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const idx = parseInt(btn.getAttribute("data-cmd-idx"), 10);
        closeCmdK();
        filteredCmds[idx]?.run();
      });
    });
  }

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

  els.cmdkModal.addEventListener("click", (e) => {
    if (e.target === els.cmdkModal) closeCmdK();
  });

  [els.topCmdKBtn, els.heroCmdTrigger, els.bentoCmdK, els.appCmdKBtn, els.sidebarCmdK].forEach((btn) => {
    if (btn) btn.addEventListener("click", openCmdK);
  });

  // Global keyboard shortcuts (Cmd+K / Ctrl+K + number tabs 1-5 when idle)
  window.addEventListener("keydown", (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
      e.preventDefault();
      if (els.cmdkModal.classList.contains("hidden")) openCmdK();
      else closeCmdK();
      return;
    }
    if (e.key === "Escape" && !els.cmdkModal.classList.contains("hidden")) {
      closeCmdK();
      return;
    }
    const tag = (document.activeElement?.tagName || "").toLowerCase();
    if (tag === "input" || tag === "textarea" || tag === "select") return;
    if (e.key === "1") switchTab("switchboard");
    if (e.key === "2") switchTab("arena");
    if (e.key === "3") switchTab("cache");
    if (e.key === "4") switchTab("circuits");
    if (e.key === "5") switchTab("sdk");
  });

  // --- BESPOKE ZERO-LAG MACHINED SVG POINTER ---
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
      if (target.closest("input[type='text'], input[type='password'], textarea")) {
        return setState("text");
      }
      if (target.closest("#heroCmdTrigger, #topCmdKBtn, #appCmdKBtn, #sidebarCmdK, #bentoCmdK")) {
        return setState("labeled", isMac ? "⌘K" : "CTRL K");
      }
      if (target.closest(".trip-btn")) {
        const txt = (target.closest(".trip-btn").textContent || "TRIP").trim().toUpperCase();
        return setState("labeled", txt.includes("RESET") ? "RESET" : "TRIP");
      }
      if (target.closest("#heroCliCopy, #copyCodeBtn")) {
        return setState("labeled", "COPY");
      }
      if (target.closest("#sendChatBtn, #runArenaBtn")) {
        return setState("labeled", "RUN");
      }
      if (target.closest("a, button, select, label, .exp-pill, .cmdk-item, .snav-item, .ctrace-row, input[type='range'], input[type='checkbox']")) {
        return setState("pointer");
      }
      if (target.closest(".tilted-glass-window, .vector-proj-stage, .term-body, .sdk-pre")) {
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

  // Boot
  renderSnippet("python");
  renderSparkline();
  initCachePipelineViz();
  initCustomCursor();
  refreshStatus();
})();
