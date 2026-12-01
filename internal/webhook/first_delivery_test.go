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

// The onboarding checklist's "first delivery" step stays done after the 30-day prune deletes the delivery log it came from.
func TestDelivered_SurvivesThePrune(t *testing.T) {
	f := newPgFixture(t)
	ctx := tenant.Into(t.Context(), f.tc)
	e, err := webhook.New(f.tc.OrgID, f.tc.ProjectID, nil, "https://example.com/hook", "orders", []events.Type{events.MessageMatched})
	require.NoError(t, err)
	secret, err := webhook.NewSecret()
	require.NoError(t, err)
	e.Secrets.Primary, err = webhook.SealSecret(newSealer(t), e.ID, webhook.SlotPrimary, secret)
	require.NoError(t, err)
	require.NoError(t, f.store.Save(ctx, e))

	ok, err := f.store.Delivered(ctx, events.MessageMatched)
	require.NoError(t, err)
	require.False(t, ok)
	old := time.Now().UTC().Add(-40 * 24 * time.Hour)
	failed := webhook.Attempt{ID: uuid.New(), OrgID: f.tc.OrgID, ProjectID: f.tc.ProjectID, EndpointID: e.ID, DeliveryID: uuid.New(), EventID: uuid.New(),
		EventType: events.MessageMatched, Attempt: 1, StatusCode: 500, CreatedAt: old}
	require.NoError(t, f.store.SaveAttempt(ctx, failed))
	ok, err = f.store.Delivered(ctx, events.MessageMatched)
	require.NoError(t, err)
	require.False(t, ok, "a failed attempt is not a delivery")

	good := failed
	good.ID, good.StatusCode = uuid.New(), 200
	require.NoError(t, f.store.SaveAttempt(ctx, good))
	_, err = f.store.PruneAttempts(ctx, time.Now().UTC().Add(-30*24*time.Hour))
	require.NoError(t, err)
	ok, err = f.store.Delivered(ctx, events.MessageMatched)
	require.NoError(t, err)
	require.True(t, ok, "the first delivery is remembered after its log is pruned")
}
