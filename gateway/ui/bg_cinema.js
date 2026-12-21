/**
 * OmniRoute Full-Site Live Highway Cinema Engine (WebGL GLSL)
 * Dedicated Night Aerial Multi-Lane Highway Reroute backdrop that flows seamlessly
 * from the hero across the entire page with scroll-reactive altitude parallax and
 * quiet obsidian atmospheric dimming below the fold.
 */
(() => {
  const VERT_SRC = `
    attribute vec2 aPos;
    varying vec2 vUv;
    void main() {
      vUv = aPos * 0.5 + 0.5;
      gl_Position = vec4(aPos, 0.0, 1.0);
    }
  `;

  const FRAG_SRC = `
    precision highp float;
    varying vec2 vUv;
    uniform vec2 uRes;
    uniform float uTime;
    uniform float uScroll; // 0.0 at hero -> 1.0 smoothly scrolled into lower sections
    uniform float uTheme;  // 0.0 = obsidian, 1.0 = daylight

    float hash21(vec2 p) {
      p = fract(p * vec2(234.34, 435.345));
      p += dot(p, p + 34.23);
      return fract(p.x * p.y);
    }

    float noise(vec2 p) {
      vec2 i = floor(p);
      vec2 f = fract(p);
      f = f * f * (3.0 - 2.0 * f);
      return mix(
        mix(hash21(i), hash21(i + vec2(1.0, 0.0)), f.x),
        mix(hash21(i + vec2(0.0, 1.0)), hash21(i + vec2(1.0, 1.0)), f.x),
        f.y
      );
    }

    float fbm(vec2 p) {
      float v = 0.0;
      float a = 0.5;
      for (int i = 0; i < 3; i++) {
        v += a * noise(p);
        p = p * 2.07 + vec2(17.1, 31.7);
        a *= 0.5;
      }
      return v;
    }

    // Night aerial multi-lane highway reroute shader backdrop
    vec3 renderHighway(vec2 uv, float t, float scrollFrac) {
      vec2 p = (uv - 0.5) * vec2(uRes.x / uRes.y, 1.0);

      // Stabilized cinema drone gimbal sway + subtle scroll altitude elevation
      float roll = sin(t * 0.24) * 0.018 + cos(t * 0.13) * 0.007 - scrollFrac * 0.012;
      float cr = cos(roll);
      float sr = sin(roll);
      p = mat2(cr, -sr, sr, cr) * p;
      p.x += sin(t * 0.19) * 0.040 - scrollFrac * 0.06;
      p.y += cos(t * 0.27) * 0.013 + scrollFrac * 0.045;

      vec3 col = vec3(0.014, 0.016, 0.022);

      float horizonY = 0.185 + scrollFrac * 0.055;
      // Layered metropolitan night mist + warm sodium horizon haze
      float hGlow = exp(-abs(p.y - horizonY) * 13.0);
      float mistBand = exp(-pow((p.y - horizonY + 0.01) * 28.0, 2.0));
      col += vec3(0.062, 0.026, 0.015) * hGlow;
      col += vec3(0.028, 0.036, 0.052) * mistBand * 0.55;

      if (p.y < horizonY + 0.018) {
        float depth = 1.0 / max(horizonY + 0.058 - p.y, 0.020);
        float z = depth * 1.18 + scrollFrac * 2.4;
        float x = p.x * depth * 0.72;

        // Graceful sweeping multi-lane elevated expressway + right-side emerald failover viaduct
        float curveMain = sin(z * 0.105 - 0.42) * 1.22 - 0.16;
        float splitT = smoothstep(3.4, 12.2, z);
        float curveRamp = curveMain + 1.48 + splitT * 2.25;

        float dMain = x - curveMain;
        float dRamp = x - curveRamp;

        float distFade = smoothstep(28.0, 2.2, z) * smoothstep(0.50, 1.85, z);
        float nearClamp = smoothstep(0.62, 2.45, z);
        float roadMain = smoothstep(1.94, 1.82, abs(dMain));
        float rampGate = smoothstep(3.0, 4.5, z);
        float roadRamp = smoothstep(0.84, 0.74, abs(dRamp)) * rampGate;
        float onRoad = max(roadMain, roadRamp);

        // Rain-slick obsidian asphalt + organic wet puddle gloss map
        float microGrain = noise(vec2(x * 16.0, z * 4.2 - t * 4.8));
        float puddle = smoothstep(0.30, 0.76, fbm(vec2(x * 1.9, z * 0.72 - t * 0.55)));
        float asphaltShade = 0.78 + 0.22 * microGrain;
        vec3 roadBase = vec3(0.022, 0.025, 0.033) * asphaltShade;
        roadBase += vec3(0.016, 0.022, 0.032) * puddle * (0.4 + 0.6 * smoothstep(16.0, 2.5, z));
        col = mix(col, roadBase, onRoad * distFade);

        // Rhythmic overhead expressway sodium-amber lamp pools on wet asphalt
        float lampCycle = fract(z * 0.24 - t * 0.58);
        float lampPool = exp(-pow((lampCycle - 0.5) * 4.8, 2.0));
        float outerRailLight = (exp(-abs(dMain + 1.62) * 2.4) + exp(-abs(dMain - 1.62) * 2.4) * 0.75) * roadMain;
        float rampRailLight = exp(-abs(dRamp - 0.58) * 2.8) * roadRamp;
        col += vec3(0.28, 0.13, 0.055) * lampPool * (outerRailLight + rampRailLight) * (0.35 + 0.85 * puddle) * distFade * 0.42;

        // Brushed steel guardrail edges catching amber & emerald reflections
        float leftEdge = exp(-abs(dMain + 1.86) * 44.0);
        float rightMainEdge = exp(-abs(dMain - 1.86) * 44.0) * (1.0 - smoothstep(3.0, 4.1, z) * 0.78);
        float rightRampEdge = exp(-abs(dRamp - 0.78) * 44.0) * rampGate;
        col += vec3(0.38, 0.17, 0.08) * (leftEdge + rightMainEdge) * (0.55 + 0.45 * lampPool) * distFade * 0.58;
        col += vec3(0.10, 0.52, 0.30) * rightRampEdge * (0.55 + 0.45 * lampPool) * distFade * 0.62;

        // Smooth antialiased lane dividers (5 main lanes + warm double center median + ramp dash)
        float dash = smoothstep(-0.18, 0.62, sin(z * 3.3 - t * 8.2));
        float mainDashes = (
          exp(-abs(dMain + 1.08) * 70.0) +
          exp(-abs(dMain - 0.38) * 70.0) +
          exp(-abs(dMain - 1.12) * 70.0)
        ) * dash * roadMain;
        float median = (exp(-abs(dMain + 0.34) * 84.0) + exp(-abs(dMain + 0.24) * 84.0)) * roadMain;
        float rampDash = exp(-abs(dRamp) * 74.0) * dash * roadRamp;
        col += vec3(0.26, 0.29, 0.36) * (mainDashes + rampDash) * distFade * 0.38;
        col += vec3(0.42, 0.24, 0.11) * median * distFade * 0.32;

        // Rich 8-stream traffic with twin lamps, shutter light trails, and elongated wet-asphalt reflections
        vec3 lights = vec3(0.0);
        vec3 wetReflect = vec3(0.0);
        for (int i = 0; i < 8; i++) {
          float fi = float(i);
          float isRamp = step(5.5, fi);
          float laneX = 0.0;
          if (i == 0) laneX = -1.46;
          else if (i == 1) laneX = -0.74;
          else if (i == 2) laneX = 0.02;
          else if (i == 3) laneX = 0.74;
          else if (i == 4) laneX = 1.46;
          else if (i == 5) laneX = 0.38;
          else if (i == 6) laneX = -0.26;
          else laneX = 0.30;

          float dLane = (isRamp < 0.5) ? (dMain - laneX) : (dRamp - laneX);
          float dir = (i < 2) ? -1.0 : 1.0;
          float spd = (1.85 + hash21(vec2(fi, 5.2)) * 1.85) * dir;
          float spacing = 0.30 + hash21(vec2(fi, 2.4)) * 0.16;
          float flow = z * spacing - t * spd + fi * 1.97;
          float cell = floor(flow);
          float fz = fract(flow);
          float active = step(0.32, hash21(vec2(cell, fi + 9.4)));

          float trail = exp(-pow((fz - 0.50) * 5.6, 2.0)) * active;
          float head = exp(-pow((fz - 0.50) * 26.0, 2.0)) * active;
          float beamOff = (dir > 0.0) ? (fz - 0.57) : (fz - 0.43);
          float beamCone = exp(-pow(beamOff * 7.5, 2.0)) * exp(-abs(dLane) * 6.5) * active;

          float twin = exp(-abs(abs(dLane) - 0.082) * 46.0);
          float ribbon = exp(-abs(dLane) * 15.0);
          float softHalo = exp(-abs(dLane) * 4.8);

          vec3 cCol;
          if (isRamp > 0.5) {
            cCol = mix(vec3(0.10, 0.88, 0.46), vec3(0.22, 0.96, 0.62), hash21(vec2(cell, fi)));
          } else if (dir < 0.0) {
            cCol = mix(vec3(0.76, 0.86, 1.00), vec3(0.92, 0.95, 1.00), hash21(vec2(cell, fi)));
          } else {
            cCol = mix(vec3(1.00, 0.26, 0.07), vec3(1.00, 0.54, 0.14), hash21(vec2(cell, fi)));
          }

          float fade = distFade * (isRamp > 0.5 ? rampGate : 1.0) * nearClamp;
          lights += cCol * (head * twin * 1.50 + trail * ribbon * 0.54 + trail * softHalo * 0.13) * fade;

          float streak = exp(-pow((fz - 0.50) * 3.1, 2.0)) * exp(-abs(dLane) * 11.5) * active;
          wetReflect += cCol * (streak * (0.28 + 0.72 * puddle) * 0.42 + beamCone * (0.25 + 0.75 * puddle) * 0.24) * fade * onRoad;
        }
        col += lights + wetReflect;
      }

      // Two-layer shallow-DOF circular metropolitan skyline bokeh orbs
      for (int layer = 0; layer < 2; layer++) {
        float fl = float(layer);
        float cellScale = (layer == 0) ? 24.0 : 38.0;
        float bx = (p.x + fl * 0.17) * cellScale;
        float bid = floor(bx);
        float bActive = step(0.52 + fl * 0.10, hash21(vec2(bid, 3.1 + fl * 4.3)));
        float yJit = (hash21(vec2(bid, 5.7 + fl * 2.1)) - 0.35) * (0.040 - fl * 0.012);
        float bRad = (0.14 + hash21(vec2(bid, 9.2 + fl * 3.7)) * 0.15) * (1.0 - fl * 0.25);
        vec2 bOff = vec2(fract(bx) - 0.5, (p.y - (horizonY + 0.016 + yJit)) * cellScale);
        float bDist = length(bOff);
        float bokehDisc = smoothstep(bRad + 0.09, bRad * 0.35, bDist) * 0.65 + exp(-bDist * bDist * 24.0) * 0.50;
        vec3 cHue = mix(vec3(1.0, 0.44, 0.15), vec3(0.64, 0.82, 0.99), hash21(vec2(bid, 8.7 + fl * 5.0)));
        if (hash21(vec2(bid, 13.4 + fl)) > 0.88) cHue = vec3(0.18, 0.88, 0.52);
        col += cHue * bokehDisc * bActive * (0.42 - fl * 0.14) * (0.74 + 0.26 * sin(t * (1.0 + fl * 0.5) + bid));
      }

      return col;
    }

    void main() {
      vec2 uv = vUv;
      float s = clamp(uScroll, 0.0, 1.0);
      vec3 scene = renderHighway(uv, uTime, s);

      // Subtle 35mm cinema grain
      scene += (hash21(uv * uRes + fract(uTime * 13.7)) - 0.5) * 0.014;

      // ACES filmic tonemapping
      scene = (scene * (2.51 * scene + 0.03)) / (scene * (2.43 * scene + 0.59) + 0.14);

      // Editorial readability framing: crisp in hero, gently yields to focus scrim when workspace arrives
      float leftVeil = mix(smoothstep(0.03, 0.54, uv.x), 0.72, s);
      float scrollCalm = mix(1.0, 0.12, smoothstep(0.08, 0.85, s));
      vec3 obsidianFloor = vec3(0.027, 0.031, 0.039);
      scene = mix(obsidianFloor, scene * mix(0.32, 0.96, leftVeil), scrollCalm);

      if (uTheme > 0.5) {
        float lum = dot(scene, vec3(0.299, 0.587, 0.114));
        vec3 warmPaper = vec3(0.961, 0.949, 0.918);
        vec3 tinted = mix(warmPaper, vec3(0.85, 0.31, 0.12), clamp(lum * 0.34, 0.0, 0.18));
        scene = mix(warmPaper, tinted, mix(0.62, 0.08, s));
      }

      gl_FragColor = vec4(clamp(scene, 0.0, 1.0), 1.0);
    }
  `;

  function createShader(gl, type, src) {
    const sh = gl.createShader(type);
    gl.shaderSource(sh, src);
    gl.compileShader(sh);
    if (!gl.getShaderParameter(sh, gl.COMPILE_STATUS)) {
      gl.deleteShader(sh);
      return null;
    }
    return sh;
  }

  function initSiteCinema() {
    const canvas = document.getElementById("heroCinemaCanvas");
    if (!canvas) return;

    const gl = canvas.getContext("webgl", { alpha: false, antialias: false, powerPreference: "low-power" });
    if (!gl) {
      canvas.style.display = "none";
      return;
    }

    const vs = createShader(gl, gl.VERTEX_SHADER, VERT_SRC);
    const fs = createShader(gl, gl.FRAGMENT_SHADER, FRAG_SRC);
    if (!vs || !fs) {
      canvas.style.display = "none";
      return;
    }

    const prog = gl.createProgram();
    gl.attachShader(prog, vs);
    gl.attachShader(prog, fs);
    gl.linkProgram(prog);
    if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) {
      canvas.style.display = "none";
      return;
    }
    gl.useProgram(prog);

    const buf = gl.createBuffer();
    gl.bindBuffer(gl.ARRAY_BUFFER, buf);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 1, -1, -1, 1, 1, 1]), gl.STATIC_DRAW);
    const aPos = gl.getAttribLocation(prog, "aPos");
    gl.enableVertexAttribArray(aPos);
    gl.vertexAttribPointer(aPos, 2, gl.FLOAT, false, 0, 0);

    const uRes = gl.getUniformLocation(prog, "uRes");
    const uTime = gl.getUniformLocation(prog, "uTime");
    const uScroll = gl.getUniformLocation(prog, "uScroll");
    const uTheme = gl.getUniformLocation(prog, "uTheme");

    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const scrimEl = document.getElementById("siteScrollScrim");
    const consoleEl = document.getElementById("console");
    let rafId = null;
    let startTs = performance.now();
    let smoothScroll = 0;
    let smoothScrim = 0;
    let smoothTheme = (document.documentElement.getAttribute("data-theme") === "daylight" || document.documentElement.getAttribute("data-theme") === "light") ? 1 : 0;

    function getTargetScroll() {
      // Fade proportionally as the landing showcase scrolls toward Live Switchboard,
      // pause at full focus inside the workspace, then let a soft horizon glow return
      // for the lower Connect & Architecture sections and footer.
      const maxScroll = Math.max(document.documentElement.scrollHeight - window.innerHeight, 1);
      const consoleTop = consoleEl ? consoleEl.offsetTop : Math.max(window.innerHeight * 1.4, 1100);
      const consoleHeight = consoleEl ? consoleEl.offsetHeight : 820;
      const y = window.scrollY;

      const fadeStart = Math.max(window.innerHeight * 0.14, 96);
      const fadeConsoleIn = Math.max(consoleTop - window.innerHeight * 0.28, fadeStart + 360);

      if (y <= fadeConsoleIn) {
        return Math.max(0, Math.min(1, (y - fadeStart) / Math.max(fadeConsoleIn - fadeStart, 280)));
      }

      const lowerStart = consoleTop + consoleHeight - window.innerHeight * 0.42;
      if (y <= lowerStart || maxScroll <= lowerStart + 80) {
        return 1;
      }

      const lowerSpan = Math.max(maxScroll - lowerStart, 240);
      const lowerProgress = Math.max(0, Math.min(1, (y - lowerStart) / lowerSpan));
      return 1 - lowerProgress * 0.16;
    }

    const coarsePointer = window.matchMedia("(pointer: coarse)").matches;

    function resize() {
      // Adaptive pixel budget: 60fps silky-smooth & battery-friendly on mobile phones
      const mobile = window.innerWidth < 768 || coarsePointer;
      const dprCap = mobile ? 0.82 : 1.4;
      const dpr = Math.min(window.devicePixelRatio || 1, dprCap);
      const w = Math.max(320, Math.floor(window.innerWidth * dpr));
      const h = Math.max(240, Math.floor(window.innerHeight * dpr));
      const heightJump = Math.abs(canvas.height - h);
      if (canvas.width !== w || (!mobile && canvas.height !== h) || heightJump > 90) {
        canvas.width = w;
        canvas.height = h;
        gl.viewport(0, 0, w, h);
      }
    }

    function paused() {
      return document.hidden || document.body.classList.contains("mobile-workspace-open");
    }

    function wakeLoop() {
      if (paused()) {
        if (rafId !== null) cancelAnimationFrame(rafId);
        rafId = null;
      } else if (rafId === null) {
        rafId = requestAnimationFrame(render);
      }
    }

    function render(now) {
      if (paused()) {
        rafId = null;
        return;
      }
      const targetS = getTargetScroll();
      smoothScroll += (targetS - smoothScroll) * 0.09;

      // Ease scrim opacity smoothly from 0 (hero) -> 0.55 (bento) -> 0.985 (workspace & footer)
      const targetScrim = targetS * targetS * (3 - 2 * targetS) * 0.985;
      smoothScrim += (targetScrim - smoothScrim) * 0.10;
      if (scrimEl) {
        scrimEl.style.opacity = smoothScrim.toFixed(3);
      }

      // Pause WebGL drawing completely once the workspace focus scrim has settled (0% GPU & zero distraction)
      if (targetS >= 0.99 && smoothScrim >= 0.975) {
        rafId = null;
        return;
      }

      const curTheme = document.documentElement.getAttribute("data-theme");
      const targetTheme = (curTheme === "daylight" || curTheme === "light") ? 1 : 0;
      smoothTheme += (targetTheme - smoothTheme) * 0.12;

      const elapsed = reducedMotion ? 1.8 : (now - startTs) * 0.001;

      gl.uniform2f(uRes, canvas.width, canvas.height);
      gl.uniform1f(uTime, elapsed);
      gl.uniform1f(uScroll, smoothScroll);
      gl.uniform1f(uTheme, smoothTheme);
      gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4);

      rafId = requestAnimationFrame(render);
    }

    // Opening the phone workspace can leave scrollY at zero, with the hero fully covered.
    const workspaceObserver = new MutationObserver(wakeLoop);
    workspaceObserver.observe(document.body, { attributes: true, attributeFilter: ["class"] });
    document.addEventListener("visibilitychange", wakeLoop);
    window.addEventListener("scroll", wakeLoop, { passive: true });
    window.addEventListener("resize", () => {
      resize();
      wakeLoop();
    }, { passive: true });
    resize();
    smoothScroll = getTargetScroll();
    smoothScrim = smoothScroll * smoothScroll * (3 - 2 * smoothScroll) * 0.985;
    if (scrimEl) scrimEl.style.opacity = smoothScrim.toFixed(3);
    wakeLoop();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initSiteCinema);
  } else {
    initSiteCinema();
  }
})();
