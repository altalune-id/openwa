-- +goose Up
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}orgs_created_by_idx
  ON {{.Schema}}.{{.TablePrefix}}orgs (created_by);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}orgs_created_by_idx;
-- +goose StatementEnd
