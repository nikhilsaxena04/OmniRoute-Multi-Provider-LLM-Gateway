// Mobile UI controller for the shared console.
window.OmniMobile = (() => {
  const UI = window.OmniUI;
  const phone = matchMedia("(max-width: 768px)");
  const byId = (id) => document.getElementById(id);
  const body = document.body;
  const workspace = byId("console");
  const studio = byId("playgroundStudioPane");
  const trace = byId("requestTrace");
  const landing = document.querySelectorAll("body > :is(header, section:not(#console), footer)");
  const setText = (id, value) => { byId(id).textContent = value; };
  let sheet = null;
  let sheetTrigger = null;
  let entry = null;
  let savedScroll = null;
  let activeTab = "playground";
  let app;

  // Promote shared panels to the top layer via Popover API without moving DOM nodes.
  function closeSheet(restoreFocus = true) {
    if (!sheet) return;
    sheet.hidePopover?.();
    sheet.classList.remove("mobile-sheet");
    for (const name of ["popover", "role", "aria-modal"]) sheet.removeAttribute(name);
    body.classList.remove("mobile-sheet-open");
    sheet = null;
    if (restoreFocus) sheetTrigger?.focus({ preventScroll: true });
    sheetTrigger = null;
  }

  function showSheet(id, trigger) {
    const opener = sheetTrigger || trigger;
    closeSheet(false);
    if (id === "playgroundGraphPane" && activeTab !== "playground") app.switchTab("playground");
    sheet = byId(id);
    sheetTrigger = opener;
    body.classList.add("mobile-sheet-open");
    sheet.classList.add("mobile-sheet");
    sheet.setAttribute("role", "dialog");
    sheet.setAttribute("aria-modal", "true");
    if (sheet.showPopover) {
      sheet.setAttribute("popover", "manual");
      sheet.showPopover();
    }
    sheet.scrollTop = 0;
    sheet.querySelector("[data-close-sheet]")?.focus({ preventScroll: true });
  }

  function onSheetKey(event) {
    if (!sheet) return;
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      closeSheet();
    } else if (event.key === "Tab") {
      const targets = [...sheet.querySelectorAll("a[href], button, select, input, textarea, summary")]
        .filter((el) => !el.disabled && el.getClientRects().length);
      const first = targets[0];
      const last = targets.at(-1);
      if (document.activeElement === (event.shiftKey ? first : last)) {
        event.preventDefault();
        (event.shiftKey ? last : first)?.focus();
      }
    }
  }

  function onMobileClick(event) {
    if (!phone.matches) return;
    const target = event.target;
    if (sheet) {
      const rect = sheet.getBoundingClientRect();
      const outside = event.detail && (event.clientY < rect.top || event.clientX < rect.left || event.clientX > rect.right);
      if (!sheet.contains(target) || outside) {
        event.stopPropagation();
        event.preventDefault();
        closeSheet();
        return;
      }
    }
    const control = target.closest("button, a");
    if (!control) return;
    if (control.dataset.sheet) {
      showSheet(control.dataset.sheet, control);
      return;
    }
    if (control.matches(".provider-metrics, .cache-match, #showEndpoints, #expandSample")) {
      const open = control.getAttribute("aria-expanded") === "true";
      control.setAttribute("aria-expanded", String(!open));
      if (control.matches(".cache-match")) control.setAttribute("aria-label", open ? "Show matched prompt" : "Hide matched prompt");
      if (control.id === "expandSample") {
        control.textContent = open ? "Show full code" : "Show less";
        if (open) byId("sdkSample").scrollIntoView({ block: "nearest" });
      }
      return;
    }
    if (control.closest(".mobile-menu") || control.hasAttribute("data-close-sheet")) closeSheet();
    if (control.dataset.jumpTab || control.hasAttribute("data-tour")) {
      event.preventDefault();
      const tour = control.hasAttribute("data-tour");
      openWorkspace(control.dataset.jumpTab || "playground", control);
      if (tour) app.runTour();
    }
  }

  // Track visualViewport under software keyboards without affecting pinch-to-zoom.
  function syncViewport() {
    const editing = phone.matches && workspace.contains(document.activeElement)
      && document.activeElement.matches("textarea, input[type=text]:not([readonly]), input[type=password]");
    body.classList.toggle("mobile-kbd-open", editing);
    const vp = window.visualViewport;
    if (editing && vp && vp.scale === 1) {
      body.style.setProperty("--keyboard-height", vp.height + "px");
      body.style.setProperty("--keyboard-top", vp.offsetTop + "px");
    } else {
      body.style.removeProperty("--keyboard-height");
      body.style.removeProperty("--keyboard-top");
    }
  }

  function onTab(tab) {
    activeTab = tab;
    if (!phone.matches) return;
    workspace.dataset.view = tab;
    if (sheet && !sheet.getClientRects().length) closeSheet(false);
    if (savedScroll !== null && history.state?.omniWorkspace && history.state.tab !== tab) {
      history.replaceState({ ...history.state, tab }, "");
    }
  }

  function enter(tab, top) {
    savedScroll = top;
    body.classList.add("mobile-workspace-open");
    landing.forEach((section) => { section.inert = true; });
    app.switchTab(tab);
    syncViewport();
  }

  function openWorkspace(tab, trigger) {
    if (savedScroll === null) {
      entry = trigger?.closest(".mobile-menu") ? byId("mobileMenuBtn") : trigger;
      history.pushState({ omniWorkspace: true, tab, homeY: window.scrollY }, "", "#console");
      enter(tab, window.scrollY);
    } else {
      app.switchTab(tab);
    }
    if (!workspace.contains(document.activeElement)) byId("workspaceBack").focus({ preventScroll: true });
  }

  function leave() {
    if (savedScroll === null) return;
    const top = savedScroll;
    savedScroll = null;
    closeSheet(false);
    if (workspace.contains(document.activeElement)) document.activeElement.blur();
    app.stopTour();
    app.closeCommands();
    app.closeFilm();
    body.classList.remove("mobile-workspace-open");
    landing.forEach((section) => { section.inert = false; });
    syncViewport();
    entry?.focus({ preventScroll: true });
    entry = null;
    window.scrollTo({ top, behavior: "instant" });
  }

  function syncHistory() {
    closeSheet(false);
    if (phone.matches && history.state?.omniWorkspace) {
      enter(history.state.tab, history.state.homeY);
    } else {
      leave();
    }
  }

  function renderTrace(kind, request, cache, outcome, provider, route) {
    studio.dataset.trace = kind;
    byId("requestDetails").dataset.trace = kind;
    setText("traceRequest", request);
    setText("traceCache", cache);
    setText("traceOutcome", outcome);
    setText("traceProvider", provider);
    setText("traceRoute", route);
    setText("detailRequest", "Request " + request.toLowerCase());
  }

  function beginTrace(prompt, simulated, preset) {
    studio.classList.add("has-request");
    studio.querySelector(".response-card").scrollTop = 0;
    studio.querySelectorAll(".exp-pill").forEach((btn) => btn.classList.toggle("is-selected", btn === preset));
    byId("trySimulated").hidden = true;
    renderTrace("pending", "Sending", "Cache", "Checking", "Provider", "Routing…");
    setText("mobileRequestType", simulated ? "Simulated request" : "Your request");
    setText("mobileQuestion", prompt);
    setText("mobileAnswerType", "Waiting for response…");
    setText("traceSource", simulated ? "Simulated request" : "Waiting for the gateway");
    setText("detailCache", "Checking cache");
    setText("detailProvider", "Routing…");
    for (const id of ["detailMatch", "detailRoute", "traceMetrics", "mobileTelemetry", "mobileProvider"]) setText(id, "");
  }

  function settleTrace(result, threshold) {
    const { cacheState, label, isHit, failovers, friendly, mod, sim, serverMs, saved, cost, source, finishReason } = result;
    const semantic = cacheState === "SEMANTIC_HIT";
    const rerouted = !isHit && failovers > 0;
    const state = isHit ? "hit" : rerouted ? "failover" : "served";
    const cache = isHit ? (semantic ? "L2 hit" : "L1 hit") : "Cache";
    const outcome = isHit ? "Matched" : ({
      MISS: "Miss", BYPASS: "Bypassed", BYPASS_ERROR: "Unavailable",
    })[cacheState] || "—";
    renderTrace(state, "Received", cache, outcome, rerouted ? "Failover" : "Provider",
      isHit ? "Skipped" : rerouted ? "Rerouted" : "Answered");
    setText("mobileProvider", friendly);
    const answer = isHit ? "Cached answer" : source || "Answer";
    setText("mobileAnswerType", finishReason === "length" ? answer + " · Output limit reached" : answer);
    setText("traceSource", source || "Gateway response");
    setText("detailCache", label);
    const similarity = semantic && sim != null ? sim.toFixed(2) : "";
    setText("detailMatch", similarity ? "Similarity " + similarity + " · Threshold " + threshold : "");
    setText("detailProvider", isHit ? "Provider skipped" : rerouted ? "Failover" : "Provider answered");
    setText("detailRoute", (isHit ? "Saved reply from " : "") + friendly);
    const latency = UI.formatMs(serverMs);
    const costText = UI.formatUSD(cost);
    const metrics = [
      [isHit ? "Original model" : "Model", mod || "—"], ["Latency", latency],
      ["Generation cost", UI.formatUSD(cost, { perRequest: true })],
    ];
    if (rerouted) metrics.push(["Failovers", String(failovers)]);
    if (saved > 0) metrics.push(["Est. savings", UI.formatUSD(saved, { perRequest: true })]);
    byId("traceMetrics").innerHTML = metrics.map(([name, value]) =>
      "<dt>" + name + "</dt><dd>" + UI.escapeHTML(value) + "</dd>").join("");
    const first = similarity ? ["Similarity", similarity] :
      rerouted ? ["Failovers", String(failovers)] : ["Cache", isHit ? cache : outcome];
    byId("mobileTelemetry").innerHTML = [first, ["Latency", latency], ["Cost", costText]]
      .map(([name, value]) => "<div>" + name + "<strong>" + UI.escapeHTML(value) + "</strong></div>").join("");
  }

  function failTrace(message, retry, status = "") {
    renderTrace("error", "Failed", "Cache", "—", "Provider", status || "Error");
    setText("traceSource", message);
    setText("detailCache", "No cache result");
    setText("detailProvider", status || "Request failed");
    setText("mobileAnswerType", status || "Request failed");
    const fallback = byId("trySimulated");
    fallback.hidden = !retry;
    fallback.onclick = retry || null;
  }

  function init(callbacks) {
    app = callbacks;
    // Fade the edge only while there is more code to the right.
    for (const sample of document.querySelectorAll(".sdk-pre")) {
      const update = () => sample.classList.toggle("scrollable", sample.scrollWidth - sample.clientWidth > sample.scrollLeft + 1);
      sample.addEventListener("scroll", update, { passive: true });
      new ResizeObserver(update).observe(sample);
      new MutationObserver(update).observe(sample.firstElementChild, { childList: true });
    }
    const preview = byId("routePreview");
    const toggle = byId("mobileRerouteBtn");
    toggle.addEventListener("click", () => {
      const outage = preview.classList.toggle("is-rerouted");
      toggle.setAttribute("aria-checked", String(outage));
      setText("routeResult", outage ? "Backup active" : "Primary active");
      // Retrigger the single pass on rapid taps as well as the first interaction.
      preview.classList.remove("is-signaling");
      void preview.offsetWidth;
      preview.classList.add("is-signaling");
    });
    document.addEventListener("click", onMobileClick, true);
    document.addEventListener("keydown", onSheetKey, true);
    byId("workspaceBack").addEventListener("click", () => history.back());
    byId("workspaceExpand").addEventListener("click", (e) => openWorkspace(activeTab, e.currentTarget));
    byId("mobileCommands").addEventListener("click", app.commands);
    byId("closeCmdK").addEventListener("click", app.closeCommands);
    document.querySelectorAll(".mnav-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        app.stopTour();
        app.switchTab(btn.dataset.tab);
        if (savedScroll === null) workspace.scrollIntoView({ behavior: "instant", block: "start" });
      });
    });
    for (const event of ["scroll", "resize"]) window.visualViewport?.addEventListener(event, syncViewport);
    workspace.addEventListener("focusin", (event) => {
      if (!phone.matches) return;
      syncViewport();
      if (savedScroll === null && body.classList.contains("mobile-kbd-open")) {
        openWorkspace(activeTab, byId("workspaceExpand"));
      }
    });
    workspace.addEventListener("focusout", () => requestAnimationFrame(syncViewport));
    window.addEventListener("popstate", syncHistory);
    phone.addEventListener("change", () => {
      syncHistory();
      onTab(activeTab);
      syncViewport();
    });
    onTab(activeTab);
    syncHistory();
  }

  return { phone, init, onTab, openWorkspace, closeSheet, beginTrace, settleTrace, failTrace };
})();
