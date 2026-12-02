package webhook_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/webhook"
)

// SECURITY: a visit can neither send a test delivery nor retry one, because both reach outside the tenant transaction.
func TestSupport_WebhookSendsRefused(t *testing.T) {
	f := newHarness(t)
	staff := tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New(), ProjectID: uuid.New(), ReadOnly: true})
	require.True(t, tenant.IsReadOnlyError(f.svc.SendTest(staff, uuid.New())))
	require.True(t, tenant.IsReadOnlyError(f.svc.Retry(staff, uuid.New(), uuid.New())))
	_, err := f.svc.RetryFailed(staff, uuid.New())
	require.True(t, tenant.IsReadOnlyError(err))
	_, err = f.svc.Rotate(staff, uuid.New())
	require.True(t, tenant.IsReadOnlyError(err))
}

// SECURITY: an endpoint URL can carry a token in its path or query, so a visit shows its host only.
func TestSupport_WebhookURLHostOnly(t *testing.T) {
	f := newHarness(t)
	ctx, tc := svcCtx(t)
	e, _, err := f.svc.Create(ctx, "https://hooks.example.com:8443/in/SENTINEL?token=SENTINEL", "orders", []events.Type{events.PostPublished}, "")
	require.NoError(t, err)

	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	got, err := f.svc.ByID(staff, e.ID)
	require.NoError(t, err)
	listed, err := f.svc.List(staff)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	for _, x := range []*webhook.Endpoint{got, listed[0]} {
		require.Equal(t, "hooks.example.com:8443", x.URL)
	}
	owner, err := f.svc.ByID(ctx, e.ID)
	require.NoError(t, err)
	require.Contains(t, owner.URL, "SENTINEL", "the stored endpoint is untouched")
}
