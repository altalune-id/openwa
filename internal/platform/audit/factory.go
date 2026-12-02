package audit

import (
	"time"

	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
)

// NewRecorder builds the Postgres-backed Recorder.
func NewRecorder(cfg db.DBConfig, _ db.Pool, pc *tenant.PgConn) *Recorder {
	return &Recorder{store: newPostgresStore(pc, cfg.Schema, cfg.TablePrefix), now: time.Now}
}
