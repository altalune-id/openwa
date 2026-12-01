# schema

Embedded goose Postgres migrations, the runtime migrator, the
RLS boot-time guard, and the tenant-table registry consumed by `tenant.PgConn`.

Migrations are `.sql` templates rendered with `{{.Schema}}`, `{{.TablePrefix}}`,
and `{{.Role}}` before goose applies them. Postgres is the only database.

## Layout

```
schema/
├── migrations/postgres/    # 001_init … 033_webhook_first_deliveries, VERSION
├── migrator.go             # goose runner, template rendering, embed FS
├── migrator_templatefs.go  # per-boot template-rendered file system
├── rls_guard.go            # boot-time BYPASSRLS assertion
├── table_guard.go          # boot-time check for tables with no org_id
└── tenant_tables_gen.go    # generated from RLS migrations (make tenant-tables)
```

`VERSION` pins the highest `NNN`.

`TenantTableSuffixes` (in `tenant_tables_gen.go`) drives RLS policy
enforcement — every table in this list carries `org_id` and gets
`FORCE ROW LEVEL SECURITY` on Postgres. Regenerate with
`make tenant-tables` after adding a tenant-scoped table.

## Tables

`users`, `sessions`, `whatsapp_leases`, `mail_queue`, `plan_limits` and
`limit_overrides` carry no RLS; they are listed in `RequiredTableSuffixes`. Every
other table is tenant-scoped and appears in `TenantTableSuffixes`. `mail_queue`
holds sealed mail with no tenant column: the worker claims across every org, and a
settled row keeps no payload (CHECK). `plan_limits` and `limit_overrides` are
operator-written and global: a plan row applies to every org on that plan
(`orgs.plan`), and an override names its own user, org or project subject. A
NULL `value` means unlimited.

```mermaid
erDiagram
    users ||--o{ memberships : "belongs to"
    projects |o--o{ users : "last opened by"
    orgs ||--o{ memberships : "has"
    orgs ||--o{ projects : "owns"
    orgs ||--o{ invites : "pending"
    projects ||--o{ todos : "contains"
    projects ||--o{ blog_posts : "contains"
    blog_posts ||--o{ blog_post_tags : "tagged"
    projects ||--o{ api_keys : "project key"
    orgs ||--o{ api_keys : "org key"
    api_keys ||--o{ api_key_projects : "grants"
    projects ||--o{ api_key_projects : "granted"
    projects ||--o{ webhook_endpoints : "sends to"
    projects ||--o{ webhook_first_deliveries : "first delivered"
    webhook_endpoints ||--o{ webhook_deliveries : "attempts"
    devices |o--o{ webhook_endpoints : "scopes"
    projects ||--o{ devices : "pairs"
    devices ||--o{ messages : "carries"
    devices ||--|| whatsapp_sessions : "links"
    projects ||--o| alert_settings : "alerts"
    projects ||--o{ alert_optouts : "unsubscribed"
    projects ||--o{ alert_send_counts : "counts"
    orgs }o--o{ plan_limits : "plan"
    orgs ||..o{ audit_events : "logs, no FK"

    orgs {
        uuid id PK
        text plan "default 'first'; joins plan_limits.plan"
    }
    plan_limits {
        text plan PK
        text key PK "e.g. org.projects"
        bigint value "null = unlimited"
    }
    invites {
        uuid org_id FK
        text email "one pending per org and address, ignoring case"
        timestamptz accepted_at "null = pending"
    }
    audit_events {
        uuid org_id "no FK: history outlives the org"
        text actor_kind "user|staff|api_key|system"
        text action "e.g. apikey.created"
        jsonb detail "allowlisted keys only"
    }
    limit_overrides {
        text subject_kind PK "user|org|project"
        uuid subject_id PK
        text key PK
        bigint value "null = unlimited"
    }
    users {
        uuid id PK
        text locale
        text theme "theme family, '' until chosen"
        text color_mode "light|dark|system, '' until chosen"
        text tips_seen "JSON array, default []"
        uuid last_project_id FK "null until a project is opened; set null on delete; partial index users_last_project_idx"
        timestamptz last_sign_in_at "stamped at sign-in"
        timestamptz suspended_at "null = active"
    }
    memberships {
        uuid org_id FK
        uuid user_id FK
        text role "owner|admin|member"
    }
    projects {
        uuid id PK
        uuid org_id FK
        text slug "unique per org"
    }
    api_keys {
        uuid id PK
        uuid org_id FK
        uuid project_id FK "null for org and personal keys"
        text kind "project|org|personal"
        bool all_projects
        bytea secret_hash UK
        text secret_hint "last 4 chars"
        uuid created_by FK
    }
    api_key_projects {
        uuid org_id FK
        uuid key_id FK
        uuid project_id FK
    }
    devices {
        uuid id PK
        uuid project_id FK "UNIQUE (project_id, id) backs the webhook scope FK"
        jsonb rules "v2 items; no v marker = v1"
        int version
    }
    webhook_endpoints {
        uuid id PK
        uuid project_id FK
        uuid device_id FK "null = every number; (project_id, device_id) to devices, cascade; immutable; unique with url when set"
        text event_types
        text secret_hint "last 4 chars of the primary secret; '' for endpoints created before hints"
        text secondary_secret_hint "last 4 chars of the old secret during a rotation, else ''"
    }
    webhook_deliveries {
        uuid endpoint_id FK
        text event_type
        int status_code "partial index (org_id, project_id, event_type) where 2xx and no error"
    }
    whatsapp_sessions {
        uuid device_id PK
        text state "unlinked|linking|connected|disconnected|logged_out"
        int version
        timestamptz disconnected_at "set in SQL when connected goes down; never written from Go"
        timestamptz disconnect_notified_at "set by the alert claim; never cleared; no version bump"
    }
    alert_settings {
        uuid project_id PK
        uuid org_id FK
        bool disconnect_enabled "no row = true"
        text recipients "JSON array; [] = org owners and admins"
    }
    alert_optouts {
        uuid project_id PK
        text email PK
    }
    alert_send_counts {
        uuid project_id PK
        text kind PK "test: clicks per UTC hour | email: emails per UTC day"
        timestamptz window_start PK
        int sent
    }
    mail_queue {
        uuid id PK
        bytea payload "sealed to id; NULL once settled"
        text status "pending|sent|failed"
        int attempt
        timestamptz next_attempt_at
    }
    messages {
        uuid id PK
        uuid project_id FK
        uuid device_id FK
        text direction "in|out"
        text match_outcome "matched|ignored|none; null = not evaluated"
        text matched_rule_id "deciding rule id; null when none"
        timestamptz wa_timestamp
    }
```

Also tenant-scoped: `blog_categories`, `blog_tags`, `outbox_entries`, `bootstrap`.

`audit_events` is append-only twice over: it has only SELECT and INSERT policies,
and triggers refuse UPDATE, DELETE and TRUNCATE even with RLS off. A `BEFORE DELETE`
trigger on `users` revokes every org and project key the deleted user created.
`invites_pending_org_email_key` allows one pending invite per org and address, case-insensitive.
`webhook_first_deliveries` keeps the first 2xx delivery of each event type per project, so the
30-day delivery-log prune never undoes the onboarding checklist's delivery step.
`orgs_created_by_idx` serves the org-creation limit count, which the console reads
on every page.

## API keys

- **Three kinds, one table.** A `project` key has a `project_id` for life. An
  `org` key and a `personal` token have none and reach either every project
  (`all_projects`) or the rows in `api_key_projects`; a personal token's
  `created_by` is its owner. `api_keys_kind_shape` refuses any other mix.
- **A grant row cannot cross orgs.** Both foreign keys on `api_key_projects`
  are composite, `(org_id, key_id)` and `(org_id, project_id)`. RLS only
  checks the row's own `org_id`.
- **Grants only widen.** The domain has no verb that removes a project; moving to
  all projects deletes the named rows in the same write.
- **New keys expire within a year** (`apikey.MaxLifetime`). `expires_at` may be
  null on existing rows.

## SECURITY DEFINER functions (Postgres)

Each one lifts RLS for a lookup that runs before any tenant scope exists.
All are owned by the migration role, with `EXECUTE` revoked from `PUBLIC`,
pinned by `TestMigrateUp_DefinerFunctionsAreOwnedByTheMigrationRole`.

| Function                                | Resolves                                       |
| --------------------------------------- | ---------------------------------------------- |
| `resolve_api_key_by_secret_hash(bytea)` | a key and its project grant, by hash           |
| `resolve_org_by_slug(text)`             | an org from a path slug                        |
| `resolve_invite_by_token_hash(text)`    | an invite from its link                        |
| `list_pending_invites_for_email(text)`  | invites waiting for a signing-up user          |
| `list_orgs_for_user(uuid)`              | a user's orgs, to resolve their tenant         |
| `list_org_ids()`                        | every org id, for cross-tenant jobs            |
| `resolve_system_org()`                  | the singleton org on a selfhosted login        |
| `count_orgs_created_by(uuid)`           | the orgs a user created, for the limit         |
| `is_staff(uuid)`                        | an owner or admin of the system org            |
| `admin_list_orgs()`                     | every org with its counts, for staff           |
| `admin_list_users()`                    | every user with sign-in state, for staff       |
| `revoke_keys_of_deleted_user()`         | trigger: a deleted user's org and project keys |

## Adding a migration

1. Add `NNN_<name>.sql` under `migrations/postgres/` at the next number.
   Use goose `-- +goose Up` / `-- +goose Down` markers and `{{.Schema}}` /
   `{{.TablePrefix}}` template variables.
2. Bump `VERSION` to the highest `NNN`.
3. If the new table carries `org_id`, add its RLS policy in the Postgres
   migration and run `make tenant-tables` to regenerate the registry.
4. A join table between tenant rows takes composite `(org_id, …)` foreign
   keys, so a row cannot pair one org's parent with another org's child.
5. If the migration must run as owner (DDL), prefix the block with
   `{{if .Role}}SET ROLE {{.Role}};{{end}}`.
6. On a hot table, add a `CHECK` as `NOT VALID`, then `VALIDATE CONSTRAINT`
   and `CREATE INDEX CONCURRENTLY` in a separate `-- +goose NO TRANSACTION`
   migration (`017_message_match.sql`, `018_message_match_index.sql`).
