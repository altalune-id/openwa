-- +goose Up
-- +goose StatementBegin

-- SECURITY: TRUNCATE skips row triggers, so a statement trigger keeps the log append-only against it too.
CREATE TRIGGER {{.TablePrefix}}audit_events_no_truncate
  BEFORE TRUNCATE ON {{.Schema}}.{{.TablePrefix}}audit_events
  FOR EACH STATEMENT EXECUTE FUNCTION {{.Schema}}.{{.TablePrefix}}audit_events_append_only();

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS {{.TablePrefix}}audit_events_no_truncate ON {{.Schema}}.{{.TablePrefix}}audit_events;
-- +goose StatementEnd
