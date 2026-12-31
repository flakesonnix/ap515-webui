#!/usr/bin/env bash
# Smoke test (Mock-Modus): Server starten, Endpunkte prüfen, aufräumen.
set -euo pipefail

BIN="${AP515_BIN:-./ap515-webui}"
PORT="${AP515_SMOKE_PORT:-18915}"
BASE="http://127.0.0.1:$PORT"
STATE=$(mktemp -d)

cleanup() {
    local rc=$?
    trap - EXIT
    # Bei Fehler: Log-Pfad + Inhalt ausgeben (STATE wird danach entfernt).
    if [ "$rc" -ne 0 ]; then
        echo "FAIL: server log: $STATE/server.log" >&2
        cat "$STATE/server.log" >&2 2>/dev/null || true
    fi
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
    rm -rf "$STATE"
    exit "$rc"
}

# Start mock server / Server im Mock-Modus starten
AP515_MOCK=1 AP515_STATE_DIR="$STATE" AP515_LISTEN="127.0.0.1:$PORT" "$BIN" >"$STATE/server.log" 2>&1 &
PID=$!
trap cleanup EXIT

wait_ready() {
    local i
    for i in $(seq 1 50); do
        if curl -sf "$BASE/healthz" >/dev/null 2>&1; then
            return 0
        fi
        sleep 0.2
    done
    echo "FAIL: healthz not ready (50 tries)" >&2
    echo "server log: $STATE/server.log" >&2
    cat "$STATE/server.log" >&2 2>/dev/null || true
    exit 1
}

# assert_contains <name> <needle> <haystack>
assert_contains() {
    local name="$1" needle="$2" haystack="$3"
    if printf '%s' "$haystack" | grep -qF -- "$needle"; then
        echo "ok: $name"
    else
        echo "FAIL: $name (missing: $needle)" >&2
        printf '%s\n' "$haystack" >&2
        exit 1
    fi
}

wait_ready

# 1. healthz
BODY=$(curl -s "$BASE/healthz")
assert_contains "healthz ok" '"ok":true' "$BODY"

# 2. status
BODY=$(curl -s "$BASE/api/status")
assert_contains "status reachable" '"reachable":true' "$BODY"
assert_contains "status mock" '"mock":true' "$BODY"
assert_contains "status nix2twink" 'nix2twink' "$BODY"

# 3. render
BODY=$(curl -s -X POST -H 'Content-Type: application/json' -d '{}' "$BASE/api/render")
assert_contains "render radius secret placeholder" '__AP515_RADIUS_SECRET__' "$BODY"
assert_contains "render wlan auth-server" 'wlan auth-server' "$BODY"

# 4. apply (empty body => stored/default config, mock)
BODY=$(curl -s -X POST -H 'Content-Type: application/json' -d '{}' "$BASE/api/apply")
assert_contains "apply ok" '"ok":true' "$BODY"

# 5. history
BODY=$(curl -s "$BASE/api/history")
assert_contains "history apply" '"action":"apply"' "$BODY"

# 6. show
BODY=$(curl -s -X POST -H 'Content-Type: application/json' -d '{"cmd":"show version"}' "$BASE/api/show")
assert_contains "show mock" 'mock' "$BODY"

# 7. index + static
BODY=$(curl -s "$BASE/")
assert_contains "index ap515-webui" 'ap515-webui' "$BODY"

if curl -sf "$BASE/static/js/app.js" >/dev/null 2>&1; then
    echo "ok: static js 200"
else
    echo "FAIL: static js 200" >&2
    exit 1
fi

echo "smoke: OK"
