#!/usr/bin/env bash
# Runs the Playwright browser integration tests for Starfall.
#
# This environment has no npm/npx, so instead of `npx playwright test` we
# resolve the Playwright CLI from a node_modules tree (a local install if
# present, otherwise a sibling project) and invoke it with node directly.
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure the wasm bundle exists and is current.
if [ ! -f web/main.wasm ] || [ ! -f web/wasm_exec.js ]; then
  echo "==> building web bundle" >&2
  make build >&2
fi

# Locate Playwright. Prefer a local install; fall back to a sibling checkout.
PW_ROOT=""
for cand in "$PWD/node_modules" "${STARFALL_PW_NODE_MODULES:-}"; do
  if [ -n "$cand" ] && [ -f "$cand/@playwright/test/cli.js" ]; then
    PW_ROOT="$cand"
    break
  fi
done
if [ -z "$PW_ROOT" ] && [ -d "/home/andrew/proj/starfall/node_modules" ]; then
  PW_ROOT="/home/andrew/proj/starfall/node_modules"
fi
if [ -z "$PW_ROOT" ]; then
  echo "error: @playwright/test not found. Install it with: npm install" >&2
  exit 1
fi

export NODE_PATH="$PW_ROOT${NODE_PATH:+:$NODE_PATH}"
echo "==> using playwright from $PW_ROOT" >&2
exec node "$PW_ROOT/@playwright/test/cli.js" test "$@"