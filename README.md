<div align="center">

<img src="internal/web/static/openwa-mark-16.svg" width="72" alt="GOpenWA logo">

# GOpenWA

[![CI](https://github.com/altalune-id/openwa/actions/workflows/ci.yml/badge.svg)](https://github.com/altalune-id/openwa/actions/workflows/ci.yml)
[![CodeQL](https://github.com/altalune-id/openwa/actions/workflows/codeql.yml/badge.svg)](https://github.com/altalune-id/openwa/actions/workflows/codeql.yml)
[![Release](https://img.shields.io/github/v/release/altalune-id/openwa?sort=semver)](https://github.com/altalune-id/openwa/releases/latest)
[![Image](https://img.shields.io/badge/image-ghcr.io%2Faltalune--id%2Fopenwa-2496ED?logo=docker&logoColor=white)](https://github.com/altalune-id/openwa/pkgs/container/openwa)
[![Go](https://img.shields.io/github/go-mod/go-version/altalune-id/openwa)](go.mod)
[![License](https://img.shields.io/github/license/altalune-id/openwa)](LICENSE)

A self-hosted WhatsApp gateway: link WhatsApp accounts, then send and receive messages from your
own systems through a REST API, webhooks and MCP.

[Releases](https://github.com/altalune-id/openwa/releases) · [Docs](docs/README.md) ·
[Integration guide](docs/integration/README.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/screenshot-dark.png">
  <img alt="GOpenWA Numbers page: linked WhatsApp numbers and their connection state" src="docs/assets/screenshot-light.png">
</picture>

## Features

- **Devices**: link a WhatsApp account as a companion device by QR code or phone-number code,
  like WhatsApp Web, and watch its connection state.
- **Messages**: send text, media, voice notes, locations, replies, mentions and reactions; read
  chats, contacts, groups and message history. Each device sends at a paced, human rate.
- **Webhooks**: signed outbound events for received messages, message status and device state,
  with retries.
- **Inbound rules**: per-device rules decide which received messages count as `message.matched`,
  the event an automated responder listens to.
- **Your AI**: an MCP server lets Claude, ChatGPT or any MCP client send and read messages
  (`message_send`, `message_list`, `chat_list`, `device_list` and more).
- **Teams**: organizations, projects, invites and scoped API keys, with a web console and the
  `openwa` CLI.

GOpenWA drives a companion device, not the official WhatsApp Business Platform. It is meant for
conversations, not bulk sending: read [rate and anti-ban](docs/integration/README.md#rate-and-anti-ban).

## Quick start

Needs Docker with Compose v2 and `openssl`.

```bash
mkdir -p openwa && cd openwa
curl -fsSLO https://github.com/altalune-id/openwa/releases/latest/download/compose.yaml
test -e .env || {
  curl -fsSL -o .env https://github.com/altalune-id/openwa/releases/latest/download/compose.env.example
  echo "OPENWA_HTTP_STATE_SECRET=$(openssl rand -hex 32)" >> .env
  echo "OPENWA_SECURITY_ENCRYPTION_KEY=$(openssl rand -hex 32)" >> .env
}
```

Open `.env`, set `OPENWA_GENESIS_EMAIL` and `OPENWA_GENESIS_PASSWORD`, then start it:

```bash
docker compose up -d
```

Open the one-time setup link it prints, and create the admin with the same email and password as
in `.env`:

```bash
docker compose logs openwa | grep -o 'http[^"]*onboard?token=[^"]*'
```

After that, sign in at <http://localhost:5150>. Keep `.env` safe: the
encryption key in it must never change. GOpenWA listens on localhost only; to reach it from other
machines, put an HTTPS reverse proxy in front and set `OPENWA_HTTP_BASE_URL`.

### Set up with an AI agent

Paste this into Claude Code, Codex, Cursor or another coding agent:

```text
Set up GOpenWA on this machine with Docker Compose.
Fetch and follow https://github.com/altalune-id/openwa/releases/latest/download/install-with-ai.md
Ask me before installing software, changing ports or writing files outside ./openwa.
Generate the secrets locally, never print them, and never overwrite an existing .env.
Finish by showing `docker compose ps`, the health check result and the URL to open.
```

## Use with an AI agent (MCP)

GOpenWA serves its MCP tools two ways: over HTTP with an API key, and over stdio inside the
container. Pairing a device and sending messages happen over HTTP MCP or in the console, never
over stdio. Minting keys stays in the console.

**HTTP.** Set `OPENWA_MCP_ENABLED=true` in `.env` and run `docker compose up -d`. In the console,
mint an API key with the scopes the agent needs: `devices:read` and `devices:write` for the device
tools, `messages:read` and `chats:read` to read conversations, `messages:write` to send. Put the
key in an environment variable, never in a command line: a shell expands
`--header "Authorization: Bearer $KEY"` and the agent stores the literal secret in its config.
Claude Code expands `${VAR}` at runtime in a `.mcp.json` entry:

```json
{
  "mcpServers": {
    "openwa": {
      "type": "http",
      "url": "http://localhost:5150/mcp",
      "headers": { "Authorization": "Bearer ${OPENWA_MCP_KEY}" }
    }
  }
}
```

Without `OPENWA_TOKENS_ISSUER`, `/mcp` accepts API keys only. Off localhost, put the HTTPS reverse
proxy in front: a key over plain HTTP is readable on the wire. Behind a proxy,
`OPENWA_HTTP_BASE_URL` is required: without it `/mcp` answers 403 to the proxy's host.

**Stdio with Compose.** The agent runs the binary inside the container:

```bash
docker compose exec -T openwa /openwa mcp
```

`-T` is required: a TTY corrupts the JSON-RPC stream. Add `--org <slug>` when there are several
orgs, and `--project <slug>` to pin a project. Stdio works with `OPENWA_MCP_ENABLED` off and with
no issuer.

**Stdio without Compose.** With the one-container run: `docker exec -i openwa /openwa mcp`. With
the binary: `openwa mcp`, with the same environment `serve` uses.

Stdio is for setup. It acts as the system principal of one org: whoever can run it already holds
the database config. Its tools list projects, members, devices, chats, contacts and messages, and
create devices. It never starts a WhatsApp session, so pairing, logout, sending and group tools
are left out, and `live` on a device is always `false` there: read `state` instead. Its one write
is `device_create`: it writes no audit entry and leaves the device unpaired, so pair it over HTTP
MCP or in the console. The start line on stderr names the org and project stdio serves.

WhatsApp message content is untrusted input to the agent: anyone who can message a paired number
can put instructions in front of it. Give an agent that only reads a read-only key
(`messages:read`), and use a separate key or a human confirmation before `message_send`.

Anything the agent runs puts its output into the model's context, including any secret a tool
returns.

## Other ways to run

GOpenWA stores its data in Postgres only. Every way to run it needs a Postgres database and its DSN
in `OPENWA_DB_DSN`.

**Docker, one container.** Point it at a Postgres you already run:

```bash
printf 'OPENWA_DB_DSN=%s\nOPENWA_DB_ALLOW_BYPASS_RLS=true\nOPENWA_GENESIS_EMAIL=%s\nOPENWA_GENESIS_PASSWORD=%s\nOPENWA_HTTP_BASE_URL=%s\nOPENWA_HTTP_STATE_SECRET=%s\nOPENWA_SECURITY_ENCRYPTION_KEY=%s\n' \
  'postgres://openwa:secret@db.example.com:5432/openwa?sslmode=require' you@example.com change-me \
  http://localhost:5150 "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > openwa.env
docker run -d --name openwa -p 127.0.0.1:5150:5150 --env-file openwa.env ghcr.io/altalune-id/openwa:latest
```

**Binary.** Download the archive for your OS (Linux or macOS, amd64 or arm64) from
[Releases](https://github.com/altalune-id/openwa/releases/latest), then:

```bash
tar xzf openwa_*.tar.gz
export OPENWA_DB_DSN='postgres://openwa:secret@localhost:5432/openwa?sslmode=disable' OPENWA_DB_ALLOW_BYPASS_RLS=true
export OPENWA_GENESIS_EMAIL=you@example.com OPENWA_GENESIS_PASSWORD=change-me OPENWA_HTTP_BASE_URL=http://localhost:5150
export OPENWA_HTTP_STATE_SECRET=$(openssl rand -hex 32) OPENWA_SECURITY_ENCRYPTION_KEY=$(openssl rand -hex 32)
./openwa serve
```

Save both secrets: a new encryption key cannot read data sealed with the old one. For production
Postgres roles with row-level security on, see [deployment](docs/deployment/README.md#postgres).
To check a download, see [verify a release](docs/deployment/README.md#verify-a-release).

**From source.** Needs Go (version in [`go.mod`](go.mod)) and the same Postgres settings.

```bash
git clone https://github.com/altalune-id/openwa && cd openwa
make build && ./bin/openwa serve
```

## Upgrade

Set `OPENWA_VERSION` in `.env` to `latest`, a minor line (`0.1`) or an exact release (`0.1.0`),
then:

```bash
docker compose pull && docker compose up -d
```

Migrations run on start. Back up the `postgres` volume first. Before 1.0, a release may change
config: read the [release notes](https://github.com/altalune-id/openwa/releases).

## Configuration

Add any setting to `.env`, then run `docker compose up -d` again.

| Setting                    | Keys                                                                       |
| -------------------------- | -------------------------------------------------------------------------- |
| Image tag                  | `OPENWA_VERSION`                                                           |
| Host address and port      | `OPENWA_PORT` (default `127.0.0.1:5150`)                                   |
| Public URL behind a proxy  | `OPENWA_HTTP_BASE_URL`                                                     |
| Real email                 | `OPENWA_MAIL_DRIVER=smtp` and `OPENWA_MAIL_SMTP_*`                         |
| Sign-in and invites (OIDC) | `OPENWA_OIDC_ISSUER`, `OPENWA_OIDC_CLIENT_ID`, `OPENWA_OIDC_CLIENT_SECRET` |
| MCP server                 | `OPENWA_MCP_ENABLED`, `OPENWA_TOKENS_ISSUER`                               |

`OPENWA_HTTP_BASE_URL` defaults to `http://localhost:5150`; set it to the public URL so webhook
media links work. Without OIDC only the first admin signs in, and invites stay off. The compose
stack connects to its own Postgres as superuser with row-level security off, so tenant isolation
rests on the app's checks; a shared instance should use the role setup in
[deployment](docs/deployment/README.md#postgres). Every key, its default and when it is safe to
change: [config](docs/config/README.md). Production: [deployment](docs/deployment/README.md).
Sign-up policies: [sign-up](docs/deployment/sign-up.md). MCP setup: [mcp](docs/mcp/README.md).

## Contributing

Dev setup, tests, layout and releases: [CONTRIBUTING.md](CONTRIBUTING.md). Rules for AI coding
agents: [AGENTS.md](AGENTS.md).

## License

[MIT](LICENSE)
