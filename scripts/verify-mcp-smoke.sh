#!/usr/bin/env bash
# Boots `openwa serve` with the MCP surface (S7) on Postgres and asserts its wire shape.
set -uo pipefail

cd "$(dirname -- "$0")/.."

for tool in go curl jq python3; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "verify-mcp-smoke: ${tool} is required but not on PATH" >&2
        exit 1
    fi
done

tmpdir=$(mktemp -d -t openwa-mcp-smoke.XXXXXX)

BIN="${tmpdir}/openwa"
if ! go build -o "$BIN" ./cmd/openwa; then
    echo "go build ./cmd/openwa failed" >&2
    exit 1
fi

cleanup() {
    for pid in "${SERVE_PID:-}" "${ISSUER_PID:-}"; do
        if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
            kill -TERM "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        fi
    done
    rm -rf "$tmpdir"
    if [ -n "${PGC:-}" ]; then "$runtime" rm -f "$PGC" >/dev/null 2>&1 || true
    elif [ -n "${TEST_PG_DSN:-}" ]; then psql "$TEST_PG_DSN" -q -c "DROP DATABASE IF EXISTS ${SMOKE_DB} WITH (FORCE)" >/dev/null 2>&1 || true
    fi
}
trap cleanup EXIT

servelog="${tmpdir}/serve.log"

fail() {
    if [ -s "$servelog" ]; then
        echo "--- serve log ---" >&2
        cat "$servelog" >&2
        echo "--- end serve log ---" >&2
    fi
    if [ -n "${fail_context:-}" ]; then
        echo "--- offending payload ---" >&2
        printf "%s\n" "$fail_context" >&2
    fi
    echo "verify-mcp-smoke: $*" >&2
    exit 1
}

pick_port() {
    for _ in 1 2 3 4 5; do
        p=$(( (RANDOM % 20000) + 40000 ))
        if ! nc -z 127.0.0.1 "$p" 2>/dev/null; then
            printf "%s" "$p"
            return 0
        fi
    done
    return 1
}

ISSUER_PORT=$(pick_port) || fail "no free port for the stub issuer"
APP_PORT=$(pick_port) || fail "no free port for openwa"
[ "$ISSUER_PORT" != "$APP_PORT" ] || fail "stub issuer and openwa drew the same port"

ISSUER="http://127.0.0.1:${ISSUER_PORT}"
BASE="http://127.0.0.1:${APP_PORT}"
AUDIENCE="${BASE}/mcp"

# This smoke runs with tokens.issuer set; discovery is lazy and API keys carry the calls.
mkdir -p "${tmpdir}/issuer/.well-known"
cat >"${tmpdir}/issuer/.well-known/openid-configuration" <<JSON
{"issuer":"${ISSUER}",
 "authorization_endpoint":"${ISSUER}/authorize",
 "token_endpoint":"${ISSUER}/token",
 "jwks_uri":"${ISSUER}/jwks",
 "response_types_supported":["code"],
 "subject_types_supported":["public"],
 "code_challenge_methods_supported":["S256"],
 "id_token_signing_alg_values_supported":["RS256"]}
JSON

python3 -m http.server "$ISSUER_PORT" --bind 127.0.0.1 --directory "${tmpdir}/issuer" \
    >"${tmpdir}/issuer.log" 2>&1 &
ISSUER_PID=$!

issuer_ready=0
for _ in $(seq 1 60); do
    if curl -sf -o /dev/null "${ISSUER}/.well-known/openid-configuration"; then
        issuer_ready=1
        break
    fi
    sleep 0.25
done
[ "$issuer_ready" -eq 1 ] || fail "stub issuer did not come up on ${ISSUER}"

SMOKE_DB="openwa_smoke_$(LC_ALL=C tr -dc a-z0-9 </dev/urandom | head -c 8)"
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
export OPENWA_DB_DSN="$SMOKE_DSN"
export OPENWA_DB_AUTO_MIGRATE=true
export OPENWA_DB_ALLOW_BYPASS_RLS=true
export OPENWA_HTTP_ADDR="127.0.0.1:${APP_PORT}"
export OPENWA_HTTP_BASE_URL="$BASE"
export OPENWA_SESSION_PATH="${tmpdir}/session.json"
export OPENWA_MAIL_DRIVER=console
export OPENWA_GENESIS_EMAIL="admin@openwa.local"
export OPENWA_GENESIS_PASSWORD="mcp-smoke-genesis-pw"
export OPENWA_SECURITY_ENCRYPTION_KEY="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
export OPENWA_API_KEY_PREFIX="key_"
export OPENWA_TOKENS_ISSUER="$ISSUER"
export OPENWA_MCP_ENABLED=true
export OPENWA_MCP_APPS_UI=true

if ! "$BIN" init --email admin@openwa.local --org-slug smoke-org --org-name "Smoke Org" \
    >"${tmpdir}/init.log" 2>&1; then
    cat "${tmpdir}/init.log" >&2
    fail "openwa init failed"
fi

"$BIN" serve >"$servelog" 2>&1 &
SERVE_PID=$!

ready=0
for _ in $(seq 1 60); do
    if ! kill -0 "$SERVE_PID" 2>/dev/null; then
        fail "server exited before becoming ready"
    fi
    if curl -sf -o /dev/null "${BASE}/healthz" 2>/dev/null; then
        ready=1
        break
    fi
    sleep 0.25
done
[ "$ready" -eq 1 ] || fail "server did not become ready on ${BASE}"

jar="${tmpdir}/cookies"

console_post() {
    local path out code
    path="$1"
    out="$2"
    shift 2
    code=$(curl -s -b "$jar" -c "$jar" -o "$out" -w "%{http_code}" "$@" "${BASE}${path}")
    printf "%s" "$code"
}

code=$(console_post /login "${tmpdir}/login.html" \
    --data-urlencode "email=${OPENWA_GENESIS_EMAIL}" --data-urlencode "password=${OPENWA_GENESIS_PASSWORD}")
[ "$code" = "303" ] || fail "console login returned ${code}, want 303"

code=$(console_post /orgs/smoke-org/projects "${tmpdir}/project.html" \
    --data-urlencode "slug=smoke-proj" --data-urlencode "name=Smoke Project")
[ "$code" = "303" ] || fail "project create returned ${code}, want 303"

mint_key() {
    local name out code key
    local -a scope_args=()
    name="$1"
    shift
    for scope in "$@"; do
        scope_args+=(--data-urlencode "scopes=${scope}")
    done
    out="${tmpdir}/mint-${name}.html"
    code=$(console_post /orgs/smoke-org/projects/smoke-proj/apikeys "$out" \
        --data-urlencode "name=${name}" "${scope_args[@]}" --data-urlencode "expires_in=30")
    [ "$code" = "200" ] || fail "minting API key ${name} returned ${code}, want 200"
    key=$(grep -oE '<input id="apikey-minted"[^>]* value="key_[A-Za-z0-9_-]{20,}"' "$out" | grep -oE 'key_[A-Za-z0-9_-]{20,}')
    [ -n "$key" ] || fail "minting API key ${name} revealed no plaintext"
    [ "$(printf "%s\n" "$key" | wc -l | tr -d ' ')" = "1" ] || fail "minting API key ${name} revealed more than one key"
    printf "%s" "$key"
}

READ_KEY=$(mint_key "mcp-reader" "projects:read" "devices:read" "messages:read" "chats:read" "contacts:read")
NOSCOPE_KEY=$(mint_key "mcp-keys-only" "apikeys:read")

rpc() {
    local out cred body code args
    out="$1"
    cred="$2"
    body="$3"
    args=(-s -o "$out" -w "%{http_code}" -X POST
        -H "Content-Type: application/json"
        -H "Accept: application/json, text/event-stream"
        --data-binary "$body")
    if [ -n "$cred" ]; then
        args+=(-H "Authorization: Bearer ${cred}")
    fi
    code=$(curl "${args[@]}" "${BASE}/mcp")
    printf "%s" "$code"
}

jqx() {
    local file filter
    file="$1"
    filter="$2"
    jq -er "$filter" "$file" 2>/dev/null
}

require_true() {
    local file filter what
    file="$1"
    filter="$2"
    what="$3"
    if ! jq -e "$filter" "$file" >/dev/null 2>&1; then
        fail_context=$(head -c 4000 "$file")
        fail "$what"
    fi
}

init_out="${tmpdir}/initialize.json"
code=$(rpc "$init_out" "$READ_KEY" \
    '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"verify-mcp-smoke","version":"0"}}}')
[ "$code" = "200" ] || fail "initialize returned HTTP ${code}, want 200"

caps=$(jqx "$init_out" '.result.capabilities | keys | join(",")') \
    || fail "initialize returned no capabilities object"
[ "$caps" = "logging,resources,tools" ] \
    || fail "initialize advertised capabilities [${caps}], want [logging,resources,tools]"
require_true "$init_out" '.result.capabilities.tools.listChanged == true' \
    "initialize did not advertise tools.listChanged"
require_true "$init_out" '.result.capabilities.resources.listChanged == true' \
    "initialize did not advertise resources.listChanged — mcp.appsUI publishes resources"
require_true "$init_out" '.result.protocolVersion | type == "string" and length > 0' \
    "initialize returned no protocolVersion"
require_true "$init_out" '.result.serverInfo.name == "openwa"' \
    "initialize named a server other than openwa"

tools_out="${tmpdir}/tools-list.json"
code=$(rpc "$tools_out" "$READ_KEY" '{"jsonrpc":"2.0","id":2,"method":"tools/list"}')
[ "$code" = "200" ] || fail "tools/list returned HTTP ${code}, want 200"

names=$(jqx "$tools_out" '[.result.tools[].name] | sort | join(",")') \
    || fail "tools/list returned no tools array"
[ "$names" = "chat_list,contact_list,device_create,device_get,device_list,device_logout,device_pair,group_join,group_list,member_list,message_list,message_send,project_list" ] \
    || fail "tools/list published [${names}], want [chat_list,contact_list,device_create,device_get,device_list,device_logout,device_pair,group_join,group_list,member_list,message_list,message_send,project_list] — 13 tools"

for tool in chat_list contact_list device_create device_get device_list device_logout device_pair group_join group_list member_list message_list message_send project_list; do
    require_true "$tools_out" \
        ".result.tools[] | select(.name == \"${tool}\") | .description | type == \"string\" and length > 0" \
        "tool ${tool} carries no description — a host renders it unlabelled"
    require_true "$tools_out" \
        ".result.tools[] | select(.name == \"${tool}\") | .inputSchema.type == \"object\" and (.inputSchema.properties | type == \"object\")" \
        "tool ${tool} carries no object inputSchema"
done

meta_keys=$(jqx "$tools_out" '.result.tools[] | select(.name == "project_list") | ._meta | keys | join(",")') \
    || fail "project_list carries no _meta — mcp.appsUI must bind it to the app resource"
[ "$meta_keys" = "ui" ] \
    || fail "project_list _meta carries keys [${meta_keys}], want exactly [ui] — a strict host rejects any extra sibling"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "project_list") | ._meta.ui.resourceUri == "ui://openwa/app"' \
    "project_list _meta.ui.resourceUri is not ui://openwa/app"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "project_list") | ._meta | has("ui/resourceUri") | not' \
    'project_list _meta carries the deprecated flat "ui/resourceUri" sibling — the pair breaks strict hosts'

meta_keys_device_list=$(jqx "$tools_out" '.result.tools[] | select(.name == "device_list") | ._meta | keys | join(",")') \
    || fail "device_list carries no _meta — mcp.appsUI must bind it to the app resource"
[ "$meta_keys_device_list" = "ui" ] \
    || fail "device_list _meta carries keys [${meta_keys_device_list}], want exactly [ui] — a strict host rejects any extra sibling"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "device_list") | ._meta.ui.resourceUri == "ui://openwa/app"' \
    "device_list _meta.ui.resourceUri is not ui://openwa/app"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "device_list") | ._meta | has("ui/resourceUri") | not' \
    'device_list _meta carries the deprecated flat "ui/resourceUri" sibling — the pair breaks strict hosts'

meta_keys_device_pair=$(jqx "$tools_out" '.result.tools[] | select(.name == "device_pair") | ._meta | keys | join(",")') \
    || fail "device_pair carries no _meta — mcp.appsUI must bind it to the app resource"
[ "$meta_keys_device_pair" = "ui" ] \
    || fail "device_pair _meta carries keys [${meta_keys_device_pair}], want exactly [ui] — a strict host rejects any extra sibling"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "device_pair") | ._meta.ui.resourceUri == "ui://openwa/app"' \
    "device_pair _meta.ui.resourceUri is not ui://openwa/app"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "device_pair") | ._meta | has("ui/resourceUri") | not' \
    'device_pair _meta carries the deprecated flat "ui/resourceUri" sibling — the pair breaks strict hosts'

meta_keys_message_send=$(jqx "$tools_out" '.result.tools[] | select(.name == "message_send") | ._meta | keys | join(",")') \
    || fail "message_send carries no _meta — mcp.appsUI must bind it to the app resource"
[ "$meta_keys_message_send" = "ui" ] \
    || fail "message_send _meta carries keys [${meta_keys_message_send}], want exactly [ui] — a strict host rejects any extra sibling"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "message_send") | ._meta.ui.resourceUri == "ui://openwa/app"' \
    "message_send _meta.ui.resourceUri is not ui://openwa/app"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "message_send") | ._meta | has("ui/resourceUri") | not' \
    'message_send _meta carries the deprecated flat "ui/resourceUri" sibling — the pair breaks strict hosts'

meta_keys_chat_list=$(jqx "$tools_out" '.result.tools[] | select(.name == "chat_list") | ._meta | keys | join(",")') \
    || fail "chat_list carries no _meta — mcp.appsUI must bind it to the app resource"
[ "$meta_keys_chat_list" = "ui" ] \
    || fail "chat_list _meta carries keys [${meta_keys_chat_list}], want exactly [ui] — a strict host rejects any extra sibling"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "chat_list") | ._meta.ui.resourceUri == "ui://openwa/app"' \
    "chat_list _meta.ui.resourceUri is not ui://openwa/app"
require_true "$tools_out" \
    '.result.tools[] | select(.name == "chat_list") | ._meta | has("ui/resourceUri") | not' \
    'chat_list _meta carries the deprecated flat "ui/resourceUri" sibling — the pair breaks strict hosts'

require_true "$tools_out" '.result.tools[] | select(.name == "message_list") | has("_meta") | not' \
    "message_list carries _meta; only message_send and chat_list are the messaging app tools"
require_true "$tools_out" '.result.tools[] | select(.name == "device_get") | has("_meta") | not' \
    "device_get carries _meta — only device_list and device_pair are app tools"

projects_out="${tmpdir}/project-list.json"
code=$(rpc "$projects_out" "$READ_KEY" \
    '{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"project_list","arguments":{}}}')
[ "$code" = "200" ] || fail "project_list returned HTTP ${code}, want 200"
require_true "$projects_out" '.result.isError != true' \
    "project_list failed — an agent cannot discover a projectId without it"
require_true "$projects_out" '[.result.content[].text] | join(" ") | test("smoke-proj")' \
    "project_list did not name the caller's own project"

devices_out="${tmpdir}/device-list.json"
code=$(rpc "$devices_out" "$READ_KEY" \
    '{"jsonrpc":"2.0","id":12,"method":"tools/call","params":{"name":"device_list","arguments":{}}}')
[ "$code" = "200" ] || fail "device_list returned HTTP ${code}, want 200"
require_true "$devices_out" '.result.isError != true' \
    "device_list with no projectId did not fall back to the credential's active project"

chats_out="${tmpdir}/chat-list.json"
code=$(rpc "$chats_out" "$READ_KEY" \
    '{"jsonrpc":"2.0","id":13,"method":"tools/call","params":{"name":"chat_list","arguments":{}}}')
[ "$code" = "200" ] || fail "chat_list returned HTTP ${code}, want 200"
require_true "$chats_out" '.result.isError != true' \
    "chat_list with no projectId did not fall back to the credential's active project"

res_out="${tmpdir}/resources-list.json"
code=$(rpc "$res_out" "$READ_KEY" '{"jsonrpc":"2.0","id":3,"method":"resources/list"}')
[ "$code" = "200" ] || fail "resources/list returned HTTP ${code}, want 200"
require_true "$res_out" \
    '[.result.resources[] | select(.uri == "ui://openwa/app" and .mimeType == "text/html;profile=mcp-app")] | length == 1' \
    'resources/list does not publish ui://openwa/app at text/html;profile=mcp-app'

read_out="${tmpdir}/resources-read.json"
code=$(rpc "$read_out" "$READ_KEY" \
    '{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"ui://openwa/app"}}')
[ "$code" = "200" ] || fail "resources/read returned HTTP ${code}, want 200"
require_true "$read_out" \
    '.result.contents[0].uri == "ui://openwa/app" and .result.contents[0].mimeType == "text/html;profile=mcp-app"' \
    'resources/read did not return ui://openwa/app at text/html;profile=mcp-app'

bundle="${tmpdir}/app.html"
jqx "$read_out" '.result.contents[0].text' >"$bundle" || fail "resources/read returned no text body"
bundle_size=$(wc -c <"$bundle" | tr -d ' ')
if [ "$bundle_size" -lt 400000 ]; then
    fail "ui://openwa/app is ${bundle_size} bytes, want >= 400000 — a vendored bundle is missing"
fi
for global in __extApps __lit; do
    grep -q "globalThis\.${global}=" "$bundle" \
        || fail "ui://openwa/app does not inline globalThis.${global} — its vendored bundle is missing"
done

# A host renders the bundle in a sandboxed frame with no network, so any external reference is dead.
if grep -oE '(src|href)[[:space:]]*=[[:space:]]*"[^"]*"' "$bundle" >"${tmpdir}/refs.txt"; then
    if [ -s "${tmpdir}/refs.txt" ]; then
        fail_context=$(sort -u "${tmpdir}/refs.txt")
        fail "ui://openwa/app references external files — an MCP Apps bundle must be self-contained"
    fi
fi
if grep -q '@import' "$bundle"; then
    fail_context=$(grep -n '@import' "$bundle")
    fail "ui://openwa/app contains an @import — an MCP Apps bundle must be self-contained"
fi

call_body='{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"project_list","arguments":{}}}'

unauth_headers="${tmpdir}/unauth.headers"
unauth_out="${tmpdir}/unauth.json"
code=$(curl -s -D "$unauth_headers" -o "$unauth_out" -w "%{http_code}" -X POST \
    -H "Content-Type: application/json" -H "Accept: application/json, text/event-stream" \
    --data-binary "$call_body" "${BASE}/mcp")
[ "$code" = "401" ] || fail "unauthenticated tools/call returned HTTP ${code}, want 401"

challenge=$(tr -d '\r' <"$unauth_headers" | grep -i '^www-authenticate:' | head -1)
[ -n "$challenge" ] || fail "unauthenticated tools/call carried no WWW-Authenticate challenge"
metadata_url=$(printf "%s" "$challenge" | sed -n 's/.*resource_metadata="\([^"]*\)".*/\1/p')
[ -n "$metadata_url" ] \
    || fail "WWW-Authenticate names no resource_metadata: ${challenge}"
case "$metadata_url" in
    "${BASE}/.well-known/oauth-protected-resource/mcp") ;;
    *) fail "WWW-Authenticate points at ${metadata_url}, want ${BASE}/.well-known/oauth-protected-resource/mcp" ;;
esac

noscope_out="${tmpdir}/noscope.json"
code=$(rpc "$noscope_out" "$NOSCOPE_KEY" "$call_body")
[ "$code" = "200" ] || fail "scope-denied tools/call returned HTTP ${code}, want 200"
require_true "$noscope_out" '.result.isError == true' \
    "a credential without projects:read was allowed to run project_list"
require_true "$noscope_out" '[.result.content[].text] | join(" ") | test("scope")' \
    "the scope denial for project_list does not name a scope"

meta_out="${tmpdir}/metadata.json"
code=$(curl -s -o "$meta_out" -w "%{http_code}" "$metadata_url")
[ "$code" = "200" ] || fail "GET ${metadata_url} returned ${code}, want 200"
resource=$(jqx "$meta_out" '.resource') || fail "${metadata_url} names no resource"
[ "$resource" = "$AUDIENCE" ] \
    || fail "metadata resource is ${resource}, want ${AUDIENCE} — the verifier enforces that audience"
require_true "$meta_out" "[.authorization_servers[]] | index(\"${ISSUER}\") != null" \
    "metadata does not name ${ISSUER} as an authorization server"

api_meta_out="${tmpdir}/api-metadata.json"
code=$(curl -s -o "$api_meta_out" -w "%{http_code}" "${BASE}/.well-known/oauth-protected-resource/api")
[ "$code" = "200" ] || fail "GET the API's RFC 9728 document returned ${code}, want 200"
api_resource=$(jqx "$api_meta_out" '.resource') || fail "the API metadata names no resource"
[ "$api_resource" = "${BASE}/api" ] \
    || fail "API metadata resource is ${api_resource}, want ${BASE}/api — the control plane is its own resource"
require_true "$meta_out" '[.scopes_supported[]] | index("projects:read") != null and index("members:read") != null and index("devices:read") != null and index("messages:write") != null and index("chats:read") != null and index("contacts:read") != null' \
    "metadata scopes_supported does not cover the registered tools' scopes"

kill -TERM "$SERVE_PID"
shutdown_start=$(date +%s)
for _ in $(seq 1 40); do
    if ! kill -0 "$SERVE_PID" 2>/dev/null; then
        break
    fi
    sleep 0.25
done
shutdown_end=$(date +%s)
elapsed=$(( shutdown_end - shutdown_start ))

if kill -0 "$SERVE_PID" 2>/dev/null; then
    kill -KILL "$SERVE_PID" 2>/dev/null || true
    fail "server did not exit within 10s of SIGTERM"
fi

wait "$SERVE_PID" 2>/dev/null
rc=$?
SERVE_PID=""

# 1 is the CLI's current context.Canceled mapping; 143 is an uncaught SIGTERM. See verify-serve-smoke.sh.
if [ "$rc" -ne 0 ] && [ "$rc" -ne 1 ] && [ "$rc" -ne 143 ]; then
    fail "server exited with unexpected code ${rc}"
fi
if [ "$elapsed" -gt 10 ]; then
    fail "shutdown took ${elapsed}s (>10s budget)"
fi

mkdir -p .cache
cp "$servelog" .cache/verify-mcp.log 2>/dev/null || true

echo "OK: initialize + 13 tools + ui://openwa/app (${bundle_size} bytes) + RFC 9728 challenge; shutdown in ${elapsed}s"
exit 0
