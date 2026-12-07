#!/usr/bin/env bash
# Runs the Playwright browser integration tests for Starfall.
#
# Resolves the @playwright/test CLI from a node_modules tree, in this order:
#   1. $STARFALL_PW_NODE_MODULES — an explicit tree to use (shared or CI
#      managed installs).
#   2. The project-local ./node_modules (`npm install`).
# The CLI is invoked with node directly so no npx wrapper is required.
set -euo pipefail
cd "$(dirname "$0")/.."

# Ensure the wasm bundle exists and is current.
if [ ! -f web/main.wasm ] || [ ! -f web/wasm_exec.js ]; then
  echo "==> building web bundle" >&2
  make build >&2
fi

PW_ROOT=""
for root in "${STARFALL_PW_NODE_MODULES:-}" "$PWD/node_modules"; do
  if [ -n "$root" ] && [ -f "$root/@playwright/test/cli.js" ]; then
    PW_ROOT="$root"
    break
  fi
done

if [ -z "$PW_ROOT" ]; then
  cat >&2 <<'EOF'
error: @playwright/test not found.

Set it up with either:
  - npm install            (uses the committed package-lock.json), or
  - STARFALL_PW_NODE_MODULES=/path/to/node_modules scripts/test-e2e.sh

Browser binaries are needed too; install them once with:
  npx playwright install chromium
EOF
  exit 1
fi

export NODE_PATH="$PW_ROOT${NODE_PATH:+:$NODE_PATH}"
echo "==> using playwright from $PW_ROOT" >&2
exec node "$PW_ROOT/@playwright/test/cli.js" test "$@"