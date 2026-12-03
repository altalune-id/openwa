# Platform template

A **platform package** is a cross-cutting primitive domain modules depend on — DB pool, session
store, tokens, mailer, tenant scoping, worker supervisor, request IDs. Domain packages follow
[`modules`](../modules/README.md). Adding one is mechanical: one directory, one port, one
factory, one field on `Kernel`.

## What counts

- **Adapter over an external system** — `internal/platform/{db,session,tokens,outbox,mailqueue,notify,queue}`,
  `mailer/`.
- **Cross-cutting primitive** — `logger/`, `telemetry/`, `reqid/`, `nanoid/`, `slug/`, `httpclient/`,
  `internal/platform/{tenant,capabilities,sealer,authn,publicid,keyset}`. `keyset` is the `(timestamp, id)` cursor codec every keyset-paginated `List` shares (chat, message, contact); predicates stay in each module's `postgres.go` as `ts < $1 OR (ts = $1 AND id < $2)` because jet has no row-value comparison.
- `internal/platform/publicid` — prefixed nanoid ids (`<prefix>_` + 16 characters) for every id an outside surface sees; the UUID v7 stays the primary key and never leaves the database. Each prefix is a constant of the module that owns the aggregate (`device.PublicIDPrefix`, `whatsapp.LinkIDPrefix`, spec 04's chat and message prefixes).
- **Long-running loop** — `worker/` (the Supervisor), `scheduler/`, `outbox.Worker`,
  `mailqueue.Worker`, `queue.Consumer`, `queue.Listen`.
- **Public contract** — `internal/platform/events`: the webhook event catalog and payloads.
  Stdlib and uuid only; additive within a version ([`webhooks`](../webhooks/README.md#versioning)).
- **Not one** — domain logic (`internal/<name>/`), a surface
  (`internal/{web,controlplane,dataplane,ingest,mcp,cli}/`), a helper with one caller.

## Root or `internal/platform/`

- **Root** — `httpclient/ logger/ mailer/ mcp/ nanoid/ reqid/ scheduler/ slug/ telemetry/ worker/`.
  Downstream forks copy them verbatim, so signature changes cost every fork.
- **`internal/platform/<name>/`** — everything only this app's internals need.
- **An exported root carries no `mapstructure` tags and no deployment policy.** It takes a plain
  `Options`/`Config` struct (`scheduler.Options`, `mailer.Config`); the operator-facing knobs live
  in `internal/platform/config` (`SchedulerConfig`, `MailConfig`) and boot maps one onto the other,
  so the importable package never pulls in Viper. `logger/` and `telemetry/` predate the rule and
  still tag their own `Config` — do not copy them.
- **A root package must not import `internal/`** — depguard rule `platform-boundary-root`.

## Required files

| File                    | Required?             | Purpose                                            |
| ----------------------- | --------------------- | -------------------------------------------------- |
| `<name>.go` or `doc.go` | Yes                   | Package godoc + the port type or interface         |
| `<name>_test.go`        | Yes                   | Covers every exported symbol                       |
| `config.go`             | If cfg-driven         | `Config` + defaults, `Validate()` when non-trivial |
| `errors.go`             | If ≥ 1 typed error    | Typed structs + `Is<TypeName>` + `ToAppError`      |
| `options.go`            | If functional options | `type Option func(*settings)` + `With*` builders   |
| `factory.go`            | If > 1 backend        | `New…` choosing among backends by `cfg.Kind`       |
| `<backend>.go` + test   | Per backend           | `postgres.go`, `memory.go`                         |

## Conventions

**Constructor**

- **One per package** — `New` (`mailer.New(cfg Config) (Mailer, error)`) or `New<Thing>` for a
  factory (`session.NewStore(cfg, pool, sealer, unexpected) Store`).
- **Return the interface** when backends are swappable, the concrete `*T` otherwise.
- **No package-level singletons, no `Init()`/`MustInit()`** — importing does nothing.
- **`ctx` first** if the constructor performs I/O; **`Close() error`** if it holds resources.
- **Required inputs are positional.** Options cover testing seams (clock, RNG, fakes) and rare
  knobs — `httpclient/options.go` and `mcp/options.go` are the shape.

**Config**

- Each cfg-driven package owns its `Config` in `config.go`; `internal/platform/config.Config`
  embeds them.
- **Env binding is automatic** from the yaml path — `http.baseURL` ← `OPENWA_HTTP_BASE_URL`, walked by
  `BindEnv` in `internal/platform/config/`.
- **Every field carries an `awareness:"..."` tag** (`required`/`bootstrap`/`secret`/`mode:<x>`).
- `make config-examples` regenerates `.env.example` and `config.example.yaml`; CI fails on drift.

**Errors**

- **One struct per failure mode**, helper `Is<FullTypeName>` (`IsMissingConfigError`) — never
  `IsErr*`, never a shortcut.
- **`ToAppError() *apperror.AppError`** on anything that reaches a wire.
- **Unexpected failures go through `apperror.UnexpectedFunc`** taken at construction — a func type,
  like `http.HandlerFunc`. `session.NewStore` substitutes a discard when it is nil.
- **Never `panic`** outside `TestMain`.

**Logging + telemetry**

- **Accept a `*slog.Logger`**; `forbidigo` fails a call on the `slog` default.
- **Tracer and meter are injected** from `Kernel.Tracer`/`Kernel.Meter` — `db.NewHealthMonitor`
  takes a `metric.Meter` and no-ops on nil. Package-level `otel.Tracer(…)` belongs to domain
  services, not here.

## Long-running loops

```go
type Worker interface {
    Name() string
    Run(ctx context.Context) error
}
```

`sup.Register(x)` in `internal/boot/server.go` adds it; `Supervisor.Run` runs every worker under
one errgroup and returns the first non-nil error.

1. **Return `nil` on graceful shutdown** (ctx canceled) — never `ctx.Err()`.
2. **Return non-nil only on unrecoverable failure** — the errgroup cancels every sibling.
3. **Never block cancellation past the graceful window** — 10s, `worker.HTTP`'s shutdown budget.
4. **A periodic loop logs per-tick failures instead of returning them.** `outbox.Worker` logs a
   failed sweep for exactly this reason: a database blip must not kill the process.

| Choose          | When                                                                                                                                           |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| scheduler `Job` | At most one replica does the work per tick, or an operator triggers it by name (`openwa scheduler run <job>`)                                  |
| `worker.Worker` | Every replica needs its own result (per-process state, a health snapshot), or per-tick failures must not reach the scheduler's `ErrorReporter` |

## Import boundary

depguard in `.golangci.yaml` is the source of truth.

| Rule                     | Scope                                                                      | Effect                                                                 |
| ------------------------ | -------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `platform-boundary`      | `internal/platform/**`                                                     | Denies `internal/{todo,user,org,project,invite,auth,api,web,cli,boot}` |
| `platform-boundary-root` | `httpclient/ logger/ mailer/ mcp/ nanoid/ reqid/ slug/ telemetry/ worker/` | Denies all of `altalune.id/openwa/internal`                            |
| `mcp-purity`             | root `mcp/` only                                                           | Allows only stdlib + the MCP Go SDK                                    |
| `scheduler-purity`       | `scheduler/`                                                               | stdlib, otel, `robfig/cron/v3`, `reqid`                                |
| `httpclient-purity`      | `httpclient/`                                                              | stdlib, `resty/v2`, `otelhttp`                                         |

A platform package MAY import stdlib, the third-party library its adapter needs,
`internal/apperror`, and a narrow set of siblings (`tenant`→`apperror`, `tokens`→`session`,
`notify`→`apperror`+`mailer`, `queue`→`apperror`+`tenant`+root `worker`,
`mailqueue`→`apperror`+`db`+`sealer`+root `mailer`+`worker`).

## Adapters

One port, a Postgres backend and, where a test or a dev run needs one, an in-memory backend.
Reference: `internal/platform/session/`.

- `session.go` declares `type Store`; `factory.go` builds the Postgres store; `memory.go` and
  `postgres.go` implement it.
- **One contract suite, run against every backend** — `store_contract_test.go` exports
  `runStoreContract(t, newStore func(t *testing.T) session.Store)`, called once per backend
  (`memory_test.go` and `postgres_test.go`).
- A divergence between backends is a bug or a documented difference, never a second suite.

## Shape variants

| Variant             | Reference impl                 | What differs                                                                                                                                              |
| ------------------- | ------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Single primitive    | `reqid/`                       | One file + test. No config, no I/O, no `Close`                                                                                                            |
| Adapter             | `internal/platform/session/`   | `factory.go` + the contract suite above                                                                                                                   |
| Worker              | `internal/platform/outbox/`    | Implements `worker.Worker`; `sup.Register` in boot                                                                                                        |
| Worker owning jobs  | `scheduler/`                   | Many `Job`s; per-job config under `config.SchedulerConfig.Jobs`                                                                                           |
| Producer + consumer | `internal/platform/outbox/`    | Producer is a `Store` registered as a Closer; consumer is the `Worker`, delivering through `webhook.Deliverer`                                            |
| Queue over NATS     | `internal/platform/queue/`     | `Client.Submit`/`Emit`; `queue.Consumer` and `queue.Listen` workers. Contract: [`queue`](../queue/README.md)                                              |
| Mail queue          | `internal/platform/mailqueue/` | `Enqueue` joins the caller's tx and wakes the `Worker` after commit; payload sealed, erased once settled; settled rows pruned by the worker after 30 days |

## Boot — the Kernel

Every primitive is one field on `platform.Kernel` (`internal/platform/platform.go`): `Pool`,
`PgConn`, `Log`, `Reporter`, `Sessions`, `Sealer`, `Verifier`, `Mail`, `AltAuth`, `Tracer`,
`Meter`, `Notify`, `Nano`, `Caps`, `Outbox`, `MailQueue`, `Queue`, plus an unexported `closers []io.Closer`.

- **`Kernel.Queue` is never nil.** It is `queue.Disabled(log)` when `queue.enabled=false`, so a
  service calls `Submit` unconditionally. Boot adds it with `AddCloser` right after `Connect`, so
  it closes before the pool and every later boot failure closes it.

- **`AddCloser` then `Close`** — `Close` walks `slices.Backward(closers)` and returns
  `errors.Join`. Reverse order means the last thing built is the first torn down, so a dependent
  flushes before what it depends on disappears.
- **Boot registers notify sinks first, then the pool** (`internal/boot/server.go`) — the pool closes
  first and the sinks last, so an incident raised during shutdown still has somewhere to land.
- **A `Service` never reaches into `Kernel`.** It takes what it needs as a constructor param.

```mermaid
flowchart TB
  SIG["SIGTERM / SIGINT"] --> M["cmd/openwa/main.go<br/>signal.NotifyContext cancels the root ctx"]
  M --> SUP["Supervisor.Run returns<br/>worker.HTTP drains in 10s; every other worker exits on ctx.Done()"]
  SUP --> R["internal/cli/serve.go RunE returns — deferred s.Close() fires"]
  R --> C["boot.Server.Close()<br/>shutdownOTel flushes spans + metrics, then Kernel.Close runs the closers in reverse"]
```

Exit is code 0: `context.Canceled` maps to `ExitOK` in `internal/cli/exit.go`.

## Audit log

`internal/platform/audit` appends one `audit_events` row per change, in the same
transaction as the change. `audit.Recording{UoW, Rec}.Do` runs a write and its
entry together and joins a caller's open transaction; its zero value records
nothing. `Record` refuses to run outside a unit of work. Only allowlisted
`Detail` keys reach the log, and a webhook URL is logged as its host only.

| Action                                                                  | Owner of the unit of work                                                       |
| ----------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| `member.added`, `member.removed`                                        | `org.Service.AddMember`, `RemoveMember`                                         |
| `member.joined`                                                         | `invite.AcceptWorkflow.join`, `user.OnboardWorkflow`                            |
| `org.renamed`                                                           | `org.Service.Rename`                                                            |
| `invite.sent`, `invite.revoked`                                         | `invite.SendWorkflow.Execute`, `invite.Service.Revoke`                          |
| `apikey.created`, `apikey.granted`, `apikey.revoked`                    | `apikey.Service.saveMinted`, `promote`, `Revoke`                                |
| `webhook.created`, `.updated`, `.deleted`                               | `webhook.Service.Create`, `Update`, `Delete`                                    |
| `webhook.secret_rotated`, `webhook.secret_retired`                      | `webhook.Service.Rotate`, `RetireSecondary`                                     |
| `limit.plan_set`, `.plan_cleared`, `.override_set`, `.override_deleted` | `openwa admin limits` and `/admin/limits`, in the system org's log              |
| `user.suspended`, `user.unsuspended`                                    | `user.Service.Suspend`, `Unsuspend`, in the system org's log                    |
| `support.entered`, `support.renewed`, `support.exited`                  | `/admin` assume, renew, exit and expiry, in the visited org's log, marked staff |

## Rate limits

`internal/platform/ratelimit` counts with GCRA in in-process `memory` stores, so limits are per
instance. `Kernel.RateLimit` holds every bucket except the credential gate, which has its own
`Kernel.CredentialLimit` store that admits new IPs when full. Every refusal is `RTL001` with
`Retry-After` and a warn log naming the rule and subject.
`rateLimit.enabled: false` turns every rule off, the credential gate included.

| Rule                  | Subject                       | Budget                       | Where                                        |
| --------------------- | ----------------------------- | ---------------------------- | -------------------------------------------- |
| `auth-fail-ip`        | client IP                     | 20 per minute, burst 60      | control plane, data plane and MCP, pre-authn |
| `api-principal`       | key or person                 | 600 per minute, burst 120    | after authn on every API surface             |
| `api-org`             | org                           | 3000 per minute, burst 600   | after authn on every API surface             |
| `device-create-org`   | org                           | 10 per hour                  | every new device row                         |
| `device-link`         | caller and device             | 10 per 10 minutes, burst 5   | `device.Service.StartLink`                   |
| `device-pair`         | caller and device             | 3 per hour                   | `device.Service.LinkWithPhone`               |
| `device-pair-phone`   | target phone number           | 3 per hour, across every org | `device.Service.LinkWithPhone`               |
| `device-link-org`     | org                           | 10 per hour                  | `StartLink` and `LinkWithPhone`              |
| `message-send-device` | device                        | 60 per minute, burst 20      | `message.Service.Send`                       |
| `message-send-org`    | org                           | 60 per minute, burst 20      | `message.Service.Send`                       |
| `message-send-global` | the instance                  | 1200 per minute, burst 200   | `message.Service.Send`                       |
| `invite-daily`        | org, from `invite.sent` audit | 50 per 24 hours              | `invite.SendWorkflow`                        |

The credential gate charges every request that carries a credential (`Authorization` or
`X-API-Key`) before authentication, and `authn.Throttled` refunds the charge when the credential
is good, so a failure is what authentication decides, whatever status the transport answers with.
A request whose context ends before authentication finishes keeps its charge.
A request refused by a rate limit or a suspension keeps its charge too, except a key whose
creator is suspended: it still answers 401 but gives the charge back. A person with no active
org is charged `api-org` for the first org the request binds (`ratelimit.ChargeOrg`), and is
refunded then, or when the request ends without binding one.
The client IP is the value of the `http.clientIPHeader` header when set and it parses, else the
`http.trustedProxyHops`-th `X-Forwarded-For` entry from the right, else the connection address; an
IPv6 client is keyed by its /64. Set `http.clientIPHeader` only to a header the edge overwrites on
every request (`X-Real-Ip` on Railway).

`Send` refuses `MSG012` once a device holds 100 queued messages, counted under the device row
lock, and checks that before fetching a media URL. A refused send spends no bucket. Media URL
fetches take one of 16 slots, one per org, and are refused at once when none is free; a fetch fails when headers take over 10
seconds or the body falls below 64 KiB a second.

## Support visits

Staff open a visit from `/admin/orgs/{org}` with a reason (`SUP001` without one). The visit lives
in the session as `session.Support` for 60 minutes; staff renew or exit it from the banner.

| Rule                                                                                                 | Where                                                                        |
| ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| Only staff on a live visit to that org enter it; anyone else gets not found                          | `handlers.Deps.admitSupport`                                                 |
| Every visit is read-only: transactions open `READ ONLY`                                              | `db.WithReadOnly`, `tenant.Context.ReadOnly`                                 |
| Writes are refused with `SUP004`                                                                     | `tenant.RefuseInVisit` in each service; console non-GET in `RequireSignedIn` |
| Message text, chat names, phone numbers, QR and pairing codes, webhook payloads are hidden           | `support.go` in `message`, `chat`, `contact`, `device`; `webhook.Service`    |
| Opening a visit is logged as staff in the visited org and emails its owners in the same unit of work | `handlers.AdminHandler.PostAssume`                                           |

`tenant.SupportVisit(ctx)` is the single check every service reads.

## Adding a primitive

Steps, in order: [`howto/platform-primitive.md`](../howto/platform-primitive.md) — directory, port,
constructor, tests, the `Kernel` field, then `make config-examples`. Everything above is the
contract it has to satisfy. Two requirements that procedure does not carry:

- **Package name is a noun** — `session`, `outbox`, `tokens`. Never `pkg`, `util`, `common`.
- **A worker's tests cover `Run(ctx)` cancellation**, on top of the exported-symbol coverage every
  package here owes.

## Anti-patterns

- Package-level singletons (`var Global = …`), or `Init()`/`MustInit()` with import side effects.
- A goroutine started at construction — it belongs in `Run(ctx)` under the Supervisor.
- A platform package importing a domain package or a surface.
- A cross-import between platform packages outside the allow-list.
- `time.Sleep` in a loop — use a `time.Ticker` plus `ctx.Done()`.
- `log.Println`, `fmt.Print*`, or the `slog` default instead of the injected logger.
- A `panic` for an expected failure mode.
- Shared mutable state with no `Close()`.
