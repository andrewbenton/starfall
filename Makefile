GO ?= go
GOROOT_DIR := $(shell $(GO) env GOROOT)

# Packages are listed explicitly: cmd/web is js/wasm-only, and a bare ./...
# pattern fails natively with "build constraints exclude all Go files".
# internal/render is mixed: its palette rules test natively, its WebGL code
# only under GOOS=js GOARCH=wasm.

.PHONY: all fmt test test-e2e vet build serve clean

all: build

fmt:
	gofmt -l -w .

test:
	$(GO) test ./internal/game/... ./internal/render/... -count=1 -race

# Browser integration tests: boots the real server and drives the wasm game
# in headless Chromium via Playwright (see scripts/test-e2e.sh).
test-e2e: build
	bash scripts/test-e2e.sh

vet:
	$(GO) vet ./internal/game/... ./cmd/serve/
	GOOS=js GOARCH=wasm $(GO) vet ./cmd/web/ ./internal/render/

build:
	GOOS=js GOARCH=wasm $(GO) build -o web/main.wasm ./cmd/web
	cp "$(GOROOT_DIR)/lib/wasm/wasm_exec.js" web/wasm_exec.js

serve: build
	$(GO) run ./cmd/serve -addr :8080 -dir web

clean:
	rm -f web/main.wasm web/wasm_exec.js