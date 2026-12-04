#!/usr/bin/env bash
# Runs `openwa mcp` over stdio on Postgres and asserts stdout carries only JSON-RPC.
set -uo pipefail

cd "$(dirname -- "$0")/.."

for tool in go jq python3; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "verify-mcp-stdio-smoke: ${tool} is required but not on PATH" >&2
        exit 1
    fi
done

tmpdir=$(mktemp -d -t openwa-mcp-stdio-smoke.XXXXXX)

cleanup() {
    rm -rf "$tmpdir"
    if [ -n "${PGC:-}" ]; then "$runtime" rm -f "$PGC" >/dev/null 2>&1 || true
    elif [ -n "${TEST_PG_DSN:-}" ]; then psql "$TEST_PG_DSN" -q -c "DROP DATABASE IF EXISTS ${SMOKE_DB} WITH (FORCE)" >/dev/null 2>&1 || true
    fi
}
trap cleanup EXIT

BIN="${tmpdir}/openwa"
if ! go build -o "$BIN" ./cmd/openwa; then
    echo "go build ./cmd/openwa failed" >&2
    exit 1
fi

stdout="${tmpdir}/stdout.jsonl"
stderr="${tmpdir}/stderr.log"

fail() {
    for f in "$stderr" "$stdout"; do
        if [ -s "$f" ]; then
            echo "--- ${f##*/} ---" >&2
            cat "$f" >&2
        fi
    done
    echo "verify-mcp-stdio-smoke: $*" >&2
    exit 1
}

SMOKE_DB="openwa_stdio_$(LC_ALL=C tr -dc a-z0-9 </dev/urandom | head -c 8)"
if [ -n "${TEST_PG_DSN:-}" ]; then
    command -v psql >/dev/null || { echo "psql is required to create the smoke database on TEST_PG_DSN" >&2; exit 1; }
    psql "$TEST_PG_DSN" -v ON_ERROR_STOP=1 -q -c "CREATE DATABASE ${SMOKE_DB} TEMPLATE template0"
    SMOKE_DSN=$(printf '%s' "$TEST_PG_DSN" | sed -E "s#(postgres(ql)?://[^/]+)/[^?]*#\1/${SMOKE_DB}#")
else
    runtime=$(command -v docker || command -v podman) || { echo "need TEST_PG_DSN or docker/podman" >&2; exit 1; }
    PGC=$("$runtime" run -d --rm -e POSTGRES_USER=openwa -e POSTGRES_PASSWORD=openwa -e POSTGRES_DB="$SMOKE_DB" -p 127.0.0.1::5432 postgres:17.12-alpine)
    pgport=$("$runtime" port "$PGC" 5432/tcp | sed 's/.*://')
    for _ in $(seq 1 30); do "$runtime" exec "$PGC" pg_isready -U openwa >/dev/null 2>&1 && break; sleep 1; done
    SMOKE_DSN="postgres://openwa:openwa@127.0.0.1:${pgport}/${SMOKE_DB}?sslmode=disable"
fi

export OPENWA_MODE=selfhosted
export OPENWA_DB_DSN="$SMOKE_DSN"
export OPENWA_DB_AUTO_MIGRATE=true
export OPENWA_DB_ALLOW_BYPASS_RLS=true
export OPENWA_HTTP_ADDR="127.0.0.1:0"
export OPENWA_HTTP_BASE_URL="http://127.0.0.1:5150"
export OPENWA_SESSION_PATH="${tmpdir}/session.json"
export OPENWA_MAIL_DRIVER=console
export OPENWA_SECURITY_ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export OPENWA_MCP_ENABLED=false

if ! "$BIN" init --email admin@openwa.local --org-slug smoke-org --org-name "Smoke Org" \
    --project-slug smoke >"${tmpdir}/init.log" 2>&1; then
    cat "${tmpdir}/init.log" >&2
    fail "openwa init failed"
fi

python3 -I - "$BIN" "$stdout" "$stderr" <<'PY' || fail "the stdio session did not complete"
import json, select, subprocess, sys

binary, out_path, err_path = sys.argv[1:4]
messages = [
    {"jsonrpc": "2.0", "id": 1, "method": "initialize",
     "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "smoke", "version": "0"}}},
    {"jsonrpc": "2.0", "method": "notifications/initialized"},
    {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
    {"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "project_list", "arguments": {}}},
    {"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": {"name": "device_create", "arguments": {"name": "Smoke Device"}}},
    {"jsonrpc": "2.0", "id": 5, "method": "tools/call", "params": {"name": "device_list", "arguments": {}}},
]
with open(out_path, "wb") as out, open(err_path, "wb") as err:
    proc = subprocess.Popen([binary, "mcp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=err)
    for msg in messages:
        proc.stdin.write((json.dumps(msg) + "\n").encode())
        proc.stdin.flush()
        if "id" not in msg:
            continue
        while True:
            ready, _, _ = select.select([proc.stdout], [], [], 10)
            if not ready:
                sys.exit("no answer to request %d within 10s" % msg["id"])
            line = proc.stdout.readline()
            if not line:
                sys.exit("stdout closed before request %d was answered" % msg["id"])
            out.write(line)
            if json.loads(line).get("id") == msg["id"]:
                break
    proc.stdin.close()
    try:
        code = proc.wait(timeout=10)
    except subprocess.TimeoutExpired:
        proc.kill()
        sys.exit("no clean exit within 10s of stdin EOF")
    out.write(proc.stdout.read())
    if code != 0:
        sys.exit("exit status %d on stdin EOF" % code)
PY

while IFS= read -r line; do
    printf '%s' "$line" | jq -e '.jsonrpc == "2.0"' >/dev/null 2>&1 || fail "a stdout line is not a JSON-RPC message: ${line}"
done <"$stdout"

want='["chat_list","contact_list","device_create","device_get","device_list","member_list","message_list","project_list"]'
got=$(jq -c 'select(.id == 2) | [.result.tools[].name] | sort' "$stdout")
[ "$got" = "$want" ] || fail "tools/list = ${got}, want ${want}"

for id in 3 4 5; do
    jq -e "select(.id == ${id}) | .result.isError != true" "$stdout" >/dev/null || fail "request ${id} failed"
done
jq -e 'select(.id == 3) | .result.structuredContent.projects | map(.slug) | index("smoke") != null' "$stdout" >/dev/null \
    || fail "project_list does not return the pinned project"
jq -e 'select(.id == 5) | .result.structuredContent.devices | map(select(.name == "Smoke Device")) | length == 1' "$stdout" >/dev/null \
    || fail "device_list does not show the device device_create made"
jq -e 'select(.id == 5) | .result.structuredContent.devices | all(.live != true)' "$stdout" >/dev/null \
    || fail "device_list reports a live device; stdio never starts the WhatsApp runtime"

grep -q "mcp: stdio serving as system" "$stderr" || fail "stderr carries no start line"

echo "verify-mcp-stdio-smoke: ok"
