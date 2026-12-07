# Starfall

**Play now: <https://andrewbenton.github.io/starfall/>** (keyboard required)

A browser-based Galaga-like written in **Go** compiled to WebAssembly and
drawn on a **WebGL canvas**. No game engine, no external dependencies —
standard library only, by design.

<p align="center">
  <img src="docs/media/gameplay.png" alt="Starfall gameplay: a duel against the CPU rival amid the swarm">
</p>

<p align="center">
  <img src="docs/media/showcase.gif" alt="Starfall: main menu, early waves, and the game-over standings">
</p>

[Watch the full 72-second match](docs/media/full-match.mp4) — menu, four
waves, and the final standings, start to finish.

- **Single-player:** you vs. a heuristic CPU rival (Easy / Medium / Hard).
  The CPU is a deterministic state-machine pilot — reaction-time gating,
  aimed fire with lead prediction, threat dodging, aggression and dodge
  skill per difficulty tier. No LLM anywhere in the loop.
- **Solo:** single-player with no opponent — one ship against the swarm,
  for a pure survival run. Same waves, same rules, nobody to duel.
- **Two-player:** local shared-keyboard multiplayer.
- **Options menu:** frame-rate cap, FPS counter, and a colorblind-safe
  accessibility palette; settings persist in localStorage.
- **Deterministic core:** the simulation is a pure, fixed-step (1/60s),
  seeded function of inputs, which is what makes the CPU fair, the tests
  sharp, and future network play possible.

## Run it locally

```sh
make build   # compiles cmd/web to web/main.wasm (GOOS=js GOARCH=wasm)
make serve   # serves web/ at http://localhost:8080
```

Then open <http://localhost:8080> in any modern browser. `make serve`
builds first if needed.

## Controls

| Action        | Player 1        | Player 2 / CPU |
|---------------|-----------------|----------------|
| Move          | W A S D         | Arrow keys     |
| Fire (hold)   | Space or F      | Enter or .     |
| Pause         | P or Esc        | P or Esc       |

Menus: `1` single-player vs the CPU rival (then `1/2/3` for difficulty),
`2` solo (no opponent, straight into the match), `3` two-player,
`4` options, `0/Esc` back. Game over: `R` rematch, `M` menu.

There are **no touch controls**: taps and swipes do nothing, and the menus
are driven by number keys, so a phone or tablet can't get past the title
screen. Visitors on touch-primary devices — or any phone-sized window —
get a "Keyboard required" notice first; dismiss it to continue anyway
(fine if a Bluetooth keyboard is paired). Touch controls are planned, see
the [roadmap](#roadmap) below.

## Options

Press `4` on the title menu. Navigate with `W/S` or the arrow keys, change
values with `A/D` or the arrow keys, leave with `0/Esc`. Settings are saved
to localStorage and reloaded on every visit.

| Option               | Values              | Effect                                                                 |
|----------------------|---------------------|------------------------------------------------------------------------|
| Max frame rate       | Off / 30 / 60 / 120 | Caps rendering below the display rate; the fixed-step accumulator keeps the simulation real-time. |
| FPS counter          | On / Off            | Shows the measured frame rate in the playfield's bottom-right corner.  |
| Colorblind palette   | On / Off            | Swaps gameplay colors for an Okabe–Ito colorblind-safe palette (see below). |
| Music volume         | Off / Low / Full    | Background chiptune loop; ducks while the game is paused.             |
| SFX volume           | Off / Low / Full    | Shot blips and thruster hums.                                         |

The colorblind mode is an accessibility remap, not a filter: ships,
bullets, enemies, and enemy fire move to hues and lightness that stay
separable under protan, deutan, and tritan vision, and bullets keep their
pilot's exact hue (whitening would wash out the differences the safe
palette exists to preserve). Starfield and interface text are unchanged.

Sound is synthesized live with the Web Audio API — no asset files, in
keeping with the stdlib-only rule: a four-chord (Am–F–C–G) chiptune loop
scheduled a fraction of a second ahead of the audio clock, pitch-swept shot
blips (a high square "pew" for friendly fire, a lower sawtooth for enemy
fire, with the CPU rival counted as enemy), and a filtered-noise thruster
hum that follows each human pilot's movement. Audio starts on the first
keypress or click, as browsers require.

## Architecture

```
internal/game/    pure simulation: no platform deps, no I/O, fully
                  deterministic. Fixed TickDT = 1/60, seeded RNG.
                  Ships, bullets, enemies (enter → formation → dive →
                  return), waves, collisions, scoring, CPU rival.
internal/render/  mixed. Pure and natively tested: palette rules,
                  themes, button layout, sprite definitions. js/wasm:
                  the WebGL batched-triangle renderer (one shader, one
                  dynamic vertex buffer), decorative starfield, and a
                  2D-canvas HUD overlay for text.
cmd/web/          js/wasm entry point: keyboard mapping, fixed-step
                  accumulator loop on requestAnimationFrame, draw calls.
cmd/serve/        tiny static server for local play (correct
                  application/wasm MIME for instantiateStreaming).
web/              index.html, style.css, and build output (main.wasm,
                  wasm_exec.js — both gitignored).
```

The simulation never imports anything platform-specific, and the renderer
never mutates simulation state. That boundary is what the tests lean on.

## Testing

```sh
make test   # go test ./internal/game/... ./internal/render/... -count=1 -race
make vet    # native + GOOS=js GOARCH=wasm vet
```

The simulation and the pure parts of the renderer are tested natively
(no browser needed):

- **Determinism:** identical seed + identical input script ⇒ identical
  state, verified by a state checksum over thousands of ticks; different
  seeds must diverge.
- **Invariants:** ships stay in bounds, bullets are culled, entity
  bookkeeping stays consistent across fuzzed input scripts.
- **Mechanics:** movement clamping and diagonal normalization, fire
  cooldown and bullet cap, formation sway tracking, full dive cycles with
  aimed enemy fire, collision scoring, respawn invulnerability, wave
  progression, game-over and standings rules.
- **CPU skill ordering:** over many seeds, hard beats medium beats easy on
  kills, dodges, and (for hits taken) survival — the heuristic tiers are
  measured, not just asserted.
- **Palette rules:** each pilot's ship, bullets, and HUD elements share one
  identity hue; bullets are that hue whitened for contrast, and all shot
  colors (P1 / P2 / CPU / enemy) are pairwise distinct — unit-tested in
  `internal/render/palette_test.go`.
- **Colorblind-safe palette:** the Okabe–Ito-based gameplay palette keeps
  every pilot identity, enemy type, and enemy fire pairwise distinguishable
  under simulated protan, deutan, and tritan vision (dichromat-approximation
  matrices are a test instrument only — the game never simulates vision).
- **Options inertness:** options never touch the deterministic simulation;
  identical seed and inputs yield identical checksums regardless of options.
- **Full matches** play to completion — at every difficulty, and in solo
  mode — without stalling, and a fuzz harness hammers the sim with random
  actions across every menu state.

### Browser integration tests

```sh
make test-e2e   # builds the wasm, starts the server, runs headless Chromium
```

Playwright drives the real build end-to-end: it boots `cmd/serve`, loads
the page in headless Chromium, and asserts the game actually launches and
runs in a browser:

1. **Boot** — the wasm module instantiates, the boot overlay disappears,
   and no page or console errors occur.
2. **Render loop** — a frame counter exposed by the game keeps advancing,
   and a framebuffer readback (`?preserve=1` opt-in) proves real pixels
   are being drawn to the WebGL canvas.
3. **Solo start** — pressing `2` starts a match with exactly one human
   ship: no CPU opponent, but a live wave of enemies.
4. **Two-player start** — pressing `3` starts a match: state, mode, and a
   live wave of enemies.
5. **Input** — holding `D` moves player 1's ship and advances the
   simulation checksum.
6. **Pause** — `P` toggles between playing and paused.
7. **Options** — `4` opens the options menu; arrow keys change the
   frame-rate cap, FPS counter, colorblind palette, and music/SFX volumes,
   and the settings persist into a started match (localStorage).
8. **Audio** — the WebAudio context reaches `running` state after a user
   gesture.

The tests talk to the game through a small read-only `window.__starfall`
bridge installed by `cmd/web` (state, mode, wave, frame count, FPS,
checksum, entity counts, ship snapshots, options, audio state). It never
mutates simulation state, so it cannot affect determinism.

Playwright is resolved from `$STARFALL_PW_NODE_MODULES`, else from a local
`node_modules` — see `scripts/test-e2e.sh`. Install with `npm ci` if you want
a local copy; the committed `package-lock.json` pins the version.

### Continuous integration

`.github/workflows/ci.yml` runs `make vet` and `make test` on every push to
`main` and on pull requests. It invokes the same make targets you run locally,
so CI cannot drift from the documented commands — and it keeps the explicit
package lists rather than a bare `./...`, which would fail on the js/wasm-only
packages. The browser suite stays a local check: it needs a real browser and
the frame-rate test measures wall-clock pacing, which is a poor fit for a
shared runner.

### Deployment

`.github/workflows/pages.yml` builds the wasm bundle and publishes `web/` to
GitHub Pages on every push to `main`. `main.wasm` and `wasm_exec.js` are
gitignored build outputs, so the artifact is assembled in the workflow rather
than uploaded from the checkout.

To turn it on, set **Settings → Pages → Build and deployment → Source** to
**GitHub Actions**. `web/index.html` loads every asset by relative path, so the
bundle works unchanged under a project subpath
(`<https://user.github.io/repo/>`) with no base-URL rewriting.

## Roadmap

- **Networked multiplayer:** the deterministic, input-scripted core is
  lockstep-ready; the next step is an anonymous WebSocket relay plus a
  thin input-broadcast client. No simulation changes expected.
- **Touch controls:** drag-to-move ships with autofire, plus tap targets
  for the menu rows — enough to make a phone or tablet playable without a
  keyboard. Today those visitors get the "Keyboard required" notice above.
- **Public HTTPS hosting:** done for GitHub Pages — see
  [Deployment](#deployment) above. The `web/` directory is a static bundle, so
  any host that serves `application/wasm` works (Cloudflare Pages, or
  `cmd/serve` behind a TLS terminator).

## Notes

- Go has no ternary operator and `syscall/js` has sharp edges; both are
  handled in the render/web layers, which are the only js/wasm code.
- The starfield is decoration driven by real frame time and lives in the
  render package, so it can never affect simulation determinism.

## License

MIT — see [LICENSE](LICENSE).