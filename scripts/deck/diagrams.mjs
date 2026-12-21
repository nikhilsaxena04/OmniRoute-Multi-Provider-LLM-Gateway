const mark = `<svg class="mark" viewBox="0 0 100 100" fill="none" aria-hidden="true" stroke-linecap="round" stroke-linejoin="round">
  <path d="M12 24.5 H31.5 Q39 24.5 43.2 31.2 L51 43.4 Q54.8 49.4 62 49.4 H82" stroke="#e85325" stroke-width="10.6"/>
  <path d="M12 75.5 H31.5 Q39 75.5 43.2 68.8 L51 56.6 Q54.8 50.6 62 50.6 H82" stroke="currentColor" stroke-width="10.8"/>
  <circle cx="83.5" cy="50" r="11" fill="#22c55e"/>
</svg>`;

// Adapt the gateway's waterfall and cosine projection as selectable vector graphics.
const waterfall = `<svg viewBox="0 0 800 380" class="diagram" role="img" aria-label="After a 429, Demo Fast completes the request">
  <g stroke="#282d38" stroke-width="1.5" stroke-dasharray="4 6">
    ${[280,378,476,574,672].map(x=>`<path d="M${x} 40V220"/>`).join("")}
  </g>
  <g font-size="23">
    <text x="0" y="87">Pollinations Live</text>
    <text x="0" y="203">Demo Fast</text>
    <text x="799" y="87" fill="#fb8585" text-anchor="end">429</text>
    <text x="799" y="203" fill="#4ade80" text-anchor="end">200 OK</text>
  </g>
  <g stroke-width="16" stroke-linecap="round">
    <path d="M280 79H672M280 195H672" stroke="#20242e"/>
    <path d="M280 79H378" stroke="#f87171"/>
    <path d="M378 195H656" stroke="#22c55e"/>
  </g>
  <path d="M378 92V174m-8 -9 8 9 8-9" fill="none" stroke="#e85325" stroke-width="3"/>
  <text x="400" y="144" fill="#ff8457" font-size="21">Reroute</text>
  ${Array.from({length:10},(_,i)=>`<rect x="${i*81}" y="277" width="71" height="8" rx="4" fill="${i>=3&&i<=5?"#e85325":"#2b303b"}"/>`).join("")}
  <text x="0" y="338" font-size="24">3 failures <tspan fill="#ff8457">→ Open (30s)</tspan> → Half-open probe</text>
</svg>`;
const cosine = `<svg class="diagram" viewBox="0 0 800 380" role="img" aria-label="Cosine projection of a matching paraphrase and an unrelated query">
  <path d="M10 246H792M48 6V342" stroke="#414755" stroke-width="1.6"/>
  <path d="M48 246L98 17A234 234 0 0 1 282 245Z" fill="#0a1d15" stroke="#238548" stroke-width="1.6" stroke-dasharray="6 6"/>
  <path d="M48 246L210 113" stroke="#22c55e" stroke-width="4"/>
  <path d="M48 246L260 173" stroke="#e85325" stroke-width="4"/>
  <path d="M48 246L262 341" stroke="#81899a" stroke-dasharray="7 6" stroke-width="2.5"/>
  <circle cx="48" cy="246" r="5" fill="#fff"/>
  <circle cx="210" cy="113" r="7" fill="#22c55e"/>
  <circle cx="260" cy="173" r="7" fill="#e85325"/>
  <circle cx="262" cy="341" r="6" fill="#81899a"/>
  <g font-size="23">
    <text x="235" y="112">“HTTP 429”</text>
    <text x="282" y="180" fill="#ff895f">“Rate limit?”</text>
    <text x="289" y="349" fill="#abb2c1">“Binary search”</text>
    <text x="793" y="180" text-anchor="end" fill="#4ade80">0.94 · L2 hit</text>
    <text x="793" y="349" text-anchor="end" fill="#abb2c1">0.45</text>
    <text x="793" y="46" text-anchor="end" fill="#aab1c0">cos(u, v) ≥ 0.78</text>
  </g>
</svg>`;
const arrow = `<svg width="20" height="20" viewBox="0 0 20 20" fill="none" aria-hidden="true">
  <path d="M3 17 16 4M4 4H16V16" stroke="currentColor" stroke-width="2"/></svg>`;

export { mark, waterfall, cosine, arrow };
