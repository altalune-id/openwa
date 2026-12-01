package limits

import (
	"altalune.id/openwa/internal/platform/db"
)

// NewStore builds the Postgres Store.
func NewStore(cfg db.DBConfig, pool db.Pool) Store {
	return newPostgresStore(pool.W, cfg.Schema, cfg.TablePrefix)
}
