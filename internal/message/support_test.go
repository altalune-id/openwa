package message_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

const sentinel = "SENTINEL-628999000111"

func seedSentinel(t *testing.T, e *env) *message.Message {
	t.Helper()
	m := message.NewInbound(message.Ref{DeviceID: e.device, OrgID: e.tc.OrgID, ProjectID: e.tc.ProjectID}, uuid.New(), fakes.MessagePublicID(),
		message.InboundInput{WAID: "w1", Type: "text", Body: sentinel, SenderPhone: sentinel, PushName: sentinel, SenderJID: sentinel + "@s.whatsapp.net", Mentions: []string{sentinel}})
	e.store.Seed(m)
	return m
}

func visit(ctx context.Context, tc tenant.Context) context.Context {
	tc.ReadOnly = true
	return tenant.Into(ctx, tc)
}

// SECURITY: during a support visit no message text, sender or number reaches staff; the owner still sees everything.
func TestSupport_MessagesHiddenFromStaffVisibleToOwner(t *testing.T) {
	e := newEnv(t)
	m := seedSentinel(t, e)

	owner, err := e.svc.Get(e.ctx(t), m.ID)
	require.NoError(t, err)
	require.Equal(t, sentinel, owner.Body)

	staff := visit(t.Context(), e.tc)
	got, err := e.svc.Get(staff, m.ID)
	require.NoError(t, err)
	listed, _, err := e.svc.List(staff, message.ListOpts{})
	require.NoError(t, err)
	resolved, err := e.svc.Resolve(staff, m.PublicID)
	require.NoError(t, err)
	for _, x := range append(listed, got, resolved) {
		require.NotContains(t, x.Body+x.SenderPhone+x.SenderName+x.SenderJID+x.SenderLID, "SENTINEL")
		require.Empty(t, x.Mentions)
		require.Empty(t, x.Raw)
	}
	stored, err := e.store.ByID(e.ctx(t), m.ID)
	require.NoError(t, err)
	require.Equal(t, sentinel, stored.Body, "redaction never changes the stored row")
}

// SECURITY: during a visit nothing reaches WhatsApp and no media leaves the server.
func TestSupport_WriteModeNeverSends(t *testing.T) {
	e := newEnv(t)
	m := seedSentinel(t, e)
	staff := visit(t.Context(), e.tc)
	_, err := e.svc.Send(staff, e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.True(t, tenant.IsReadOnlyError(err), "send: %v", err)
	_, err = e.svc.React(staff, m.ID, "👍")
	require.True(t, tenant.IsReadOnlyError(err), "react: %v", err)
	_, err = e.svc.Revoke(staff, m.ID)
	require.True(t, tenant.IsReadOnlyError(err), "revoke: %v", err)
	_, err = e.svc.Edit(staff, m.ID, "x")
	require.True(t, tenant.IsReadOnlyError(err), "edit: %v", err)
	_, _, _, err = e.svc.OpenMedia(staff, m.ID)
	require.True(t, tenant.IsReadOnlyError(err), "media: %v", err)
	_, err = e.svc.IsOnWhatsApp(staff, e.device, []string{"628111222333"})
	require.True(t, tenant.IsReadOnlyError(err), "lookup: %v", err)
	require.Empty(t, e.waker.Woken, "nothing was queued to send")
}

// SECURITY: opening a thread in a visit sends no read receipt and leaves the unread count alone.
func TestSupport_OpenThreadDoesNotMarkRead(t *testing.T) {
	e := newEnv(t)
	err := e.svc.MarkRead(visit(t.Context(), e.tc), uuid.New())
	require.True(t, tenant.IsReadOnlyError(err), "got %v", err)
	require.Empty(t, e.transport.Reads, "no read receipt reached WhatsApp")
}
