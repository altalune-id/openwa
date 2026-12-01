package audit_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/audit"
)

// TestList_CursorKeepsEntriesThatShareATimestamp pages through entries recorded at one instant, so a page boundary between them loses none.
func TestList_CursorKeepsEntriesThatShareATimestamp(t *testing.T) {
	rec, uow := newRecorder(t)
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	rec.SetNow(func() time.Time { return at })
	org := uuid.New()
	for _, action := range []string{"a", "b", "c"} {
		require.NoError(t, uow(scoped(org), func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: action})
		}))
	}
	first, err := rec.List(scoped(org), audit.Filter{Limit: 2})
	require.NoError(t, err)
	require.Len(t, first, 2)
	last := first[len(first)-1]
	second, err := rec.List(scoped(org), audit.Filter{Limit: 2, Before: last.OccurredAt, BeforeID: last.ID})
	require.NoError(t, err)
	require.Len(t, second, 1, "the third entry shares the cursor's timestamp and must still appear")
	seen := map[string]bool{first[0].Action: true, first[1].Action: true, second[0].Action: true}
	require.Len(t, seen, 3)
}

func TestCountSince_CountsTheOrgsActionInTheWindow(t *testing.T) {
	rec, uow := newRecorder(t)
	org, other := uuid.New(), uuid.New()
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	record := func(orgID uuid.UUID, action string, when time.Time) {
		rec.SetNow(func() time.Time { return when })
		require.NoError(t, uow(scoped(orgID), func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: action})
		}))
	}
	record(org, "invite.sent", at.Add(-25*time.Hour))
	record(org, "invite.sent", at.Add(-3*time.Hour))
	record(org, "invite.sent", at.Add(-time.Hour))
	record(org, "invite.revoked", at.Add(-time.Hour))
	record(other, "invite.sent", at.Add(-time.Hour))

	n, oldest, err := rec.CountSince(scoped(org), "invite.sent", at.Add(-24*time.Hour))
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.True(t, oldest.Equal(at.Add(-3*time.Hour)), "oldest = %s", oldest)
}
