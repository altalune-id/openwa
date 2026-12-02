package device_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit the linked number, its push name and the rules' numbers never reach staff; the owner still sees them.
func TestSupport_DeviceNumberHiddenFromStaffVisibleToOwner(t *testing.T) {
	f := newSvcFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Sales")
	require.NoError(t, err)
	f.sessions.Statuses[d.ID] = device.SessionStatus{State: device.SessionConnected, Phone: "628999000111", PushName: "SENTINEL", Live: true}

	owner, err := f.svc.Get(f.ctx(t), d.ID)
	require.NoError(t, err)
	require.Equal(t, "628999000111", owner.Status.Phone)

	tc := f.tc
	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	got, err := f.svc.Get(staff, d.ID)
	require.NoError(t, err)
	listed, err := f.svc.List(staff)
	require.NoError(t, err)
	for _, v := range append(listed, got) {
		require.Empty(t, v.Status.Phone+v.Status.PushName)
		require.Equal(t, device.Rules{}, v.Device.Rules)
		require.Equal(t, device.SessionConnected, v.Status.State, "staff still see the connection state")
	}
	resolved, err := f.svc.Resolve(staff, d.PublicID)
	require.NoError(t, err)
	require.Equal(t, device.Rules{}, resolved.Rules)
}

// SECURITY: a visit never pairs, logs out or deletes a device, because the WhatsApp session lives outside the tenant transaction.
func TestSupport_WriteModeCannotUnpairDevice(t *testing.T) {
	f := newSvcFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Sales")
	require.NoError(t, err)
	tc := f.tc
	tc.ReadOnly = true
	staff := tenant.Into(t.Context(), tc)
	require.True(t, tenant.IsReadOnlyError(f.svc.Unlink(staff, d.ID)))
	require.True(t, tenant.IsReadOnlyError(f.svc.Delete(staff, d.ID)))
	_, err = f.svc.StartLink(staff, d.ID)
	require.True(t, tenant.IsReadOnlyError(err))
	_, err = f.svc.LinkWithPhone(staff, d.ID, "+62 812")
	require.True(t, tenant.IsReadOnlyError(err))
	require.Empty(t, f.sessions.Unlinked)
	require.Empty(t, f.sessions.Linked)
}

// SECURITY: a visit never shows a pairing QR or code, which would let staff link the customer's number.
func TestSupport_LinkStateHidesQRAndCode(t *testing.T) {
	f := newSvcFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Sales")
	require.NoError(t, err)
	f.sessions.State = device.LinkState{Outcome: device.LinkPending, QR: "2@secret", PairingCode: "ABCD-EFGH"}
	tc := f.tc
	tc.ReadOnly = true
	st, err := f.svc.LinkState(tenant.Into(t.Context(), tc), d.ID)
	require.NoError(t, err)
	require.Empty(t, st.QR+st.PairingCode)
	require.Equal(t, device.LinkPending, st.Outcome)
}
