-- +goose Up
-- +goose StatementBegin

-- NOTE: remembers the first 2xx delivery of each event type per project, so the delivery-log prune never undoes a done onboarding step.
CREATE TABLE {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries (
  org_id              UUID NOT NULL REFERENCES {{.Schema}}.{{.TablePrefix}}orgs(id) ON DELETE CASCADE,
  project_id          UUID NOT NULL REFERENCES {{.Schema}}.{{.TablePrefix}}projects(id) ON DELETE CASCADE,
  event_type          TEXT NOT NULL,
  delivered_at        TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (org_id, project_id, event_type)
);

INSERT INTO {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries (org_id, project_id, event_type, delivered_at)
SELECT org_id, project_id, event_type, min(created_at)
FROM {{.Schema}}.{{.TablePrefix}}webhook_deliveries
WHERE status_code BETWEEN 200 AND 299 AND error = ''
GROUP BY org_id, project_id, event_type;

{{if .RLSEnforce}}
ALTER TABLE {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}webhook_first_deliveries_tenant
  ON {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());
{{end}}

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}webhook_first_deliveries;
-- +goose StatementEnd
