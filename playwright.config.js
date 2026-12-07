// Playwright configuration for the Starfall browser integration tests.
//
// The suite drives the real artifact: `go run ./cmd/serve` is started as a
// web server, then headless Chromium loads the page and interacts with the
// wasm game through the window.__starfall test bridge (see cmd/web/main.go).
//
// Note: this environment has no npm/npx, so the runner is invoked directly
// via scripts/test-e2e.sh, which resolves Playwright from a local or sibling
// node_modules tree.
const { defineConfig } = require('@playwright/test');

const PORT = 8123;
const BASE_URL = `http://localhost:${PORT}/`;

module.exports = defineConfig({
  testDir: './tests',
  timeout: 90_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1, // one page at a time: the wasm game is heavy and we want deterministic logs
  retries: 0,
  reporter: [['list']],
  use: {
    baseURL: BASE_URL,
    browserName: 'chromium',
    headless: true,
    viewport: { width: 900, height: 1000 },
    screenshot: 'only-on-failure',
  },
  webServer: {
    // Serves web/ from disk on every request, so reusing an already-running
    // server is safe and avoids port conflicts during development.
    command: `go run ./cmd/serve -addr :${PORT} -dir web`,
    url: BASE_URL,
    reuseExistingServer: true,
    timeout: 60_000,
    stdout: 'ignore',
    stderr: 'pipe',
  },
});