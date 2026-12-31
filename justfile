# ap515-webui tasks (go/node/curl assumed in devShell)

default:
    @just --list

# Build ./ap515-webui
build:
    go build -o ap515-webui ./cmd/ap515-webui
    @echo "done: ./ap515-webui"

# Run Go tests
test:
    go test ./...

# Run go vet
vet:
    go vet ./...

# Format Go sources
fmt:
    gofmt -w cmd internal
    @echo "gofmt done"

# Vet + JS syntax check (if node is present)
lint: vet
    @if command -v node >/dev/null 2>&1; then \
        for f in internal/webui/web/js/*.js; do \
            [ -e "$f" ] || continue; \
            echo "node --check $f"; \
            node --check "$f" || exit 1; \
        done; \
    else \
        echo "node not found, skipping JS check"; \
    fi

# Test + vet + lint
check: test vet lint

# Run in mock mode (dev/demo default)
run:
    AP515_MOCK=1 go run ./cmd/ap515-webui

# Run built binary in real mode (env/file controls config)
serve:
    ./ap515-webui

# Single pass; AP515_MOCK env var controls mock mode
once:
    go run ./cmd/ap515-webui -once

# Build, then run smoke script against the binary
smoke: build
    AP515_BIN=./ap515-webui ./scripts/smoke.sh

# Nix package build
package:
    nix build .#default
    @echo "built: result/bin/ap515-webui"
    @test -x result/bin/ap515-webui

# Remove build artifacts
clean:
    rm -f ap515-webui
    rm -rf result result-*
