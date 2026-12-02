package chat_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/chat"
	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit chat names, numbers and previews never reach staff; the owner still sees them.
func TestSupport_ChatsHiddenFromStaffVisibleToOwner(t *testing.T) {
	f := newSvc(t)
	c, err := f.svc.EnsureForJID(f.ctx(t), f.device, "628999000111@s.whatsapp.net", "77@lid", chat.KindDM, "SENTINEL")
	require.NoError(t, err)

	owner, err := f.svc.Get(f.ctx(t), c.ID)
	require.NoError(t, err)
	require.Equal(t, "SENTINEL", owner.Name)

	tc := f.tc
	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	got, err := f.svc.Get(staff, c.ID)
	require.NoError(t, err)
	listed, _, err := f.svc.List(staff, chat.ListOpts{})
	require.NoError(t, err)
	resolved, err := f.svc.Resolve(staff, c.PublicID)
	require.NoError(t, err)
	for _, x := range append(listed, got, resolved) {
		require.Empty(t, x.Name+x.JID+x.LID+x.LastMessagePreview+x.DisplayName())
	}
	require.True(t, tenant.IsReadOnlyError(f.svc.Archive(staff, c.ID)))
	require.True(t, tenant.IsReadOnlyError(f.svc.MarkRead(staff, c.ID)))
	_, err = f.svc.JoinGroup(staff, f.device, "https://chat.whatsapp.com/x")
	require.True(t, tenant.IsReadOnlyError(err))
	_, err = f.svc.LeaveGroup(staff, c.ID)
	require.True(t, tenant.IsReadOnlyError(err))
}

// SECURITY: a visitor's search must not filter on the hidden chat name, or a prefix answers whether a name exists.
func TestSupport_SearchIgnoredDuringVisit(t *testing.T) {
	f := newSvc(t)
	_, err := f.svc.EnsureForJID(f.ctx(t), f.device, "628999000111@s.whatsapp.net", "", chat.KindDM, "SENTINEL")
	require.NoError(t, err)
	_, err = f.svc.EnsureForJID(f.ctx(t), f.device, "628999000222@s.whatsapp.net", "", chat.KindDM, "Other")
	require.NoError(t, err)

	tc := f.tc
	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	all, _, err := f.svc.List(staff, chat.ListOpts{})
	require.NoError(t, err)
	for _, q := range []string{"SEN", "zzz"} {
		got, _, err := f.svc.List(staff, chat.ListOpts{Search: q})
		require.NoError(t, err)
		require.Len(t, got, len(all), q)
	}
}
