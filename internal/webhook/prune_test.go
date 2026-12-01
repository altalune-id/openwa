package webhook_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/webhook"
)

// SECURITY: delivery logs hold receivers' response bodies, so they go after 30 days; an attempt whose delivery is still pending stays.
func TestPrune_WebhookDeliveriesOlderThan30Days(t *testing.T) {
	f := newPgFixture(t)
	ctx := tenant.Into(t.Context(), f.tc)
	e, err := webhook.New(f.tc.OrgID, f.tc.ProjectID, nil, "https://example.com/hook", "orders", []events.Type{events.PostPublished})
	require.NoError(t, err)
	secret, err := webhook.NewSecret()
	require.NoError(t, err)
	e.Secrets.Primary, err = webhook.SealSecret(newSealer(t), e.ID, webhook.SlotPrimary, secret)
	require.NoError(t, err)
	require.NoError(t, f.store.Save(ctx, e))
	now := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)
	attempt := func(delivery uuid.UUID, at time.Time) uuid.UUID {
		a := webhook.Attempt{ID: uuid.New(), OrgID: f.tc.OrgID, ProjectID: f.tc.ProjectID, EndpointID: e.ID, DeliveryID: delivery, EventID: uuid.New(),
			EventType: events.PostPublished, Attempt: 1, StatusCode: 200, CreatedAt: at}
		require.NoError(t, f.store.SaveAttempt(ctx, a))
		return a.ID
	}
	old, recent := now.Add(-31*24*time.Hour), now.Add(-29*24*time.Hour)
	settledDelivery, pendingDelivery := uuid.New(), uuid.New()
	attempt(settledDelivery, old)
	keptRecent := attempt(uuid.New(), recent)
	keptPending := attempt(pendingDelivery, old)
	_, err = f.sqlDB.ExecContext(t.Context(),
		"INSERT INTO "+f.prefix+"outbox_entries (id, event_id, org_id, project_id, target, payload, attempt, next_attempt_at, status, created_at) VALUES ($1, $2, $3, $4, 'webhook:x', '\\x7b7d', 1, $5, 'pending', $5)",
		pendingDelivery, uuid.New(), f.tc.OrgID, f.tc.ProjectID, old)
	require.NoError(t, err)

	n, err := f.store.PruneAttempts(ctx, now.Add(-30*24*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	rows, err := f.sqlDB.QueryContext(t.Context(), "SELECT id FROM "+f.prefix+"webhook_deliveries WHERE org_id = $1", f.tc.OrgID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var kept []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		kept = append(kept, id)
	}
	require.NoError(t, rows.Err())
	require.ElementsMatch(t, []uuid.UUID{keptRecent, keptPending}, kept)
}
