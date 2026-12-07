# AGENTS.md

Browser Galaga-like in Go → WebAssembly + WebGL. Go 1.27, module `starfall`.
**Standard library only, by design** — no external dependencies, no asset
files (audio is procedural WebAudio, sprites are code-drawn quads).

## Commands

- `make build` — compile `cmd/web` to `web/main.wasm` (GOOS=js GOARCH=wasm)
  and copy `wasm_exec.js` from GOROOT. Both outputs are gitignored.
- `make test` — `go test ./internal/game/... ./internal/render/... -count=1 -race`;
  for a focused run, name the package and test explicitly, e.g.
  `go test ./internal/game/ -run TestDiveStartsAtCurrentPosition -race`.
- `make vet` — native vet (game, serve) + wasm vet (cmd/web, internal/render)
- `make serve` — build + serve `web/` at http://localhost:8080
- `make test-e2e` — build + `scripts/test-e2e.sh` (headless Chromium)
- `make fmt` — gofmt

**Never use `go build ./...` or `go test ./...`.** `cmd/web` and several
files in `internal/render` are `//go:build js && wasm` only, so a bare
`./...` pattern fails natively with "build constraints exclude all Go
files". Always list packages explicitly, as the Makefile does.

## Architecture boundaries (test-enforced)

- `internal/game/` — pure deterministic simulation: fixed `TickDT = 1/60`,
  seeded RNG, no I/O, no platform imports. It must stay natively testable.
- `internal/render/` — mixed. Pure and natively tested: `palette.go`,
  `button.go`, `theme.go`, `sprite.go`, `sprites_gen.go`, `budget.go`.
  js/wasm only: `render.go`, `hud.go`, `starfield.go`.
- `internal/audio/` — js/wasm-only procedural WebAudio (SFX + music);
  must never be imported from `internal/game/`.
- `cmd/web/` — js/wasm entry (input, accumulator loop, draw). `cmd/serve/` —
  native static server with correct `application/wasm` MIME.
- The renderer never mutates sim state, and **options must never affect the
  deterministic simulation** (asserted via checksum tests). Keep it that way.

## Sprite codegen

`internal/render/sprites_gen.go` is generated — **never edit it by hand**.
Edit the role-character grids in `internal/render/gen_sprites.py` and run
`python3 internal/render/gen_sprites.py`; the script mechanically validates
each sprite (rectangular, mirror-symmetric, valid roles, center-filled)
before writing the Go file.

## Determinism is the core invariant

Tests verify identical seed + identical input script ⇒ identical state
checksum (thousands of ticks), and that different seeds diverge. Any change
to game logic must preserve this — run `make test` after touching
`internal/game/`. New sim behavior should get sim tests, not just e2e.

## E2E test quirks

- This environment has **no npm/npx**. `scripts/test-e2e.sh` resolves the
  Playwright CLI from local `node_modules`, `$STARFALL_PW_NODE_MODULES`, or
  the sibling checkout `/home/andrew/proj/starfall/node_modules` (present),
  and invokes `node .../cli.js test` directly.
- Playwright config: port 8123, `workers: 1`, `fullyParallel: false`, and
  `reuseExistingServer: true` (it serves `web/` from disk per request, so a
  stale server is safe; a stale **wasm build** is not — `make build` first).
- Tests talk to the game through a read-only `window.__starfall` bridge
  installed by `cmd/web/main.go` (`installTestBridge`). It must never mutate
  sim state.
- Append `?preserve=1` to the page URL to enable `preserveDrawingBuffer`
  for framebuffer `readPixels` assertions.

## Workflow

`TODO.md` (untracked) is the feature roadmap, worked **in order**. Each
item: implement → automate what can be automated (sim unit tests, e2e) →
hand to the user for visual browser verification. Mark items `[x]` only
with the verification status noted.