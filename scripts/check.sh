#!/usr/bin/env bash
# Same checks as .github/workflows/ci.yml check job.
set -euo pipefail

echo "==> gofmt"
unformatted=$(gofmt -l cmd internal)
if [[ -n "$unformatted" ]]; then
    echo "$unformatted"
    exit 1
fi

echo "==> go vet"
go vet ./...

echo "==> go test"
go test ./...

echo "==> JS syntax"
if command -v node >/dev/null 2>&1; then
    for f in internal/webui/web/js/*.js; do
        node --check "$f"
    done
else
    echo "node not found, skipping JS check"
fi

if [[ "${AP515_SMOKE:-}" == "1" ]]; then
    echo "==> smoke"
    tmpbin=$(mktemp)
    trap 'rm -f "$tmpbin"' EXIT
    go build -o "$tmpbin" ./cmd/ap515-webui
    AP515_BIN="$tmpbin" ./scripts/smoke.sh
    trap - EXIT
    rm -f "$tmpbin"
fi

echo "check: OK"
