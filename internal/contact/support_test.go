package contact_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/contact"
	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit contact names and numbers never reach staff, and search cannot probe for a number.
func TestSupport_ContactsHiddenFromStaffVisibleToOwner(t *testing.T) {
	svc, _, ctx, tc := newSvc(t)
	device := uuid.New()
	require.NoError(t, svc.UpsertFromMessage(ctx, device, contact.SenderInput{JID: "628999000111@s.whatsapp.net", Phone: "628999000111", PushName: "SENTINEL"}))

	owner, _, err := svc.List(ctx, contact.ListOpts{Search: "6289990"})
	require.NoError(t, err)
	require.Len(t, owner, 1)
	require.Equal(t, "SENTINEL", owner[0].PushName)

	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	listed, _, err := svc.List(staff, contact.ListOpts{})
	require.NoError(t, err)
	require.Len(t, listed, 1, "staff still see the count")
	got, err := svc.Get(staff, device, "628999000111@s.whatsapp.net")
	require.NoError(t, err)
	for _, c := range append(listed, got) {
		require.Empty(t, c.JID+c.LID+c.Phone+c.Name+c.PushName+c.BusinessName)
	}
	probed, _, err := svc.List(staff, contact.ListOpts{Search: "nomatch"})
	require.NoError(t, err)
	require.Len(t, probed, 1, "search is ignored in a visit, so it cannot test whether a number exists")
}
