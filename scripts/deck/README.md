# OmniRoute design engineering case study

Run `make deck` from the repository root. The build uses the Playwright installation in `scripts/shots`. To use an existing Chromium executable, set `OMNIROUTE_CHROMIUM_EXECUTABLE` to its full path.

The nine pages appear in [the PDF](../../docs/omniroute-case-study.pdf) and [the preview folder](../../docs/slides). The build also writes the matching PDF and social preview to `gateway/ui`. Run `make build` to embed both in the local gateway.

- `build_deck.mjs` contains the narrative, screenshot bounds and print checks. `deck.css` controls the layouts. `diagrams.mjs` contains the vector graphics.
- `config.json` contains the contact links. The font files live under `fonts/`.
- The build reads both themes from `gateway/ui/styles.css`. It calls `gateway/ui/ui_kit.js` in an isolated browser document to generate the status and metric examples.
- `screenshots/` holds the 3× desktop references and two 2× mobile screens. The desktop sources preserve the specific demo states shown in this case study, including the original Switchboard.

To recapture the two mobile screens alongside the standard 16 gallery snapshots, run `OMNIROUTE_DECK_SHOTS=1 make shots`. Set `OMNIROUTE_SHOTS_DIR` to a temporary directory to keep that gallery separate from `docs/shots`. The mobile mode runs a question and paraphrase against the local demo, checks both 360 px and 390 px widths, then captures the complete 390 px pane above the bottom navigation. The Obsidian view shows the response and the Daylight view shows its route.

Run `go -C gateway test -race ./...` and `node scripts/shots/verify_ui.mjs` to check the local build. The browser suite uses a local fixture. Its contrast checks sample body text, muted copy and the primary navigation button in each theme.

