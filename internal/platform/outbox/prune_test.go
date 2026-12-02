package outbox_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// SECURITY: outbox payloads carry message bodies, so settled entries go after 30 days, the privacy policy's promise.
func TestPrune_OutboxEntriesOlderThan30Days(t *testing.T) {
	store, ctx, tc, sqlDB := newPostgresStoreAndDB(t)
	now := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)
	old, recent := now.Add(-31*24*time.Hour), now.Add(-29*24*time.Hour)
	insert := func(status string, settled time.Time) uuid.UUID {
		id := uuid.New()
		var delivered any
		if status == "delivered" {
			delivered = settled
		}
		_, err := sqlDB.ExecContext(t.Context(),
			"INSERT INTO openwa_outbox_entries (id, event_id, org_id, project_id, target, payload, attempt, next_attempt_at, status, created_at, delivered_at) VALUES ($1, $2, $3, $4, 'webhook:x', '\\x7b7d', 1, $5, $6, $5, $7)",
			id, uuid.New(), tc.OrgID, tc.ProjectID, settled, status, delivered)
		require.NoError(t, err)
		return id
	}
	oldDelivered, oldFailed := insert("delivered", old), insert("failed", old)
	recentDelivered, recentFailed := insert("delivered", recent), insert("failed", recent)

	n, err := store.PruneSettled(ctx, now.Add(-30*24*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	kept := ids(t, sqlDB, tc.OrgID)
	require.ElementsMatch(t, []uuid.UUID{recentDelivered, recentFailed}, kept)
	require.NotContains(t, kept, oldDelivered)
	require.NotContains(t, kept, oldFailed)
}

func TestPrune_KeepsPendingEntries(t *testing.T) {
	store, ctx, tc, sqlDB := newPostgresStoreAndDB(t)
	now := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)
	id := uuid.New()
	ancient := now.Add(-365 * 24 * time.Hour)
	_, err := sqlDB.ExecContext(t.Context(),
		"INSERT INTO openwa_outbox_entries (id, event_id, org_id, project_id, target, payload, attempt, next_attempt_at, status, created_at) VALUES ($1, $2, $3, $4, 'webhook:x', '\\x7b7d', 0, $5, 'pending', $5)",
		id, uuid.New(), tc.OrgID, tc.ProjectID, ancient)
	require.NoError(t, err)
	n, err := store.PruneSettled(ctx, now.Add(-30*24*time.Hour))
	require.NoError(t, err)
	require.Zero(t, n)
	require.Equal(t, []uuid.UUID{id}, ids(t, sqlDB, tc.OrgID))
}

func ids(t *testing.T, sqlDB interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}, org uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := sqlDB.QueryContext(t.Context(), "SELECT id FROM openwa_outbox_entries WHERE org_id = $1", org)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		out = append(out, id)
	}
	require.NoError(t, rows.Err())
	return out
}
