package invite_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

func sendAs(t *testing.T, role invite.Role, asked invite.Role) (*fakes.Invite, error) {
	t.Helper()
	orgID, callerID := uuid.New(), uuid.New()
	orgs := newFakeOrgs()
	orgs.mems[[2]uuid.UUID{orgID, callerID}] = &invite.MembershipRef{OrgID: orgID, UserID: callerID, Role: role}
	store := fakes.NewInvite()
	wf := invite.NewSendWorkflow(store, orgs, &recordingMailer{}, "", newTestLogger(), noopUnexpected(nil))
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID, UserID: callerID})
	_, err := wf.Execute(ctx, invite.SendRequest{Email: "new@example.com", Role: asked})
	return store, err
}

func TestInviteSend_AdminCannotInviteOwner(t *testing.T) {
	t.Parallel()
	store, err := sendAs(t, invite.RoleAdmin, invite.RoleOwner)
	require.True(t, invite.IsOwnerRequiredError(err), "got %T: %v", err, err)
	require.Zero(t, store.Len(), "a refused invite must not be stored")
}

func TestInviteSend_OwnerCanInviteOwner(t *testing.T) {
	t.Parallel()
	store, err := sendAs(t, invite.RoleOwner, invite.RoleOwner)
	require.NoError(t, err)
	require.Equal(t, 1, store.Len())
}

func TestInviteSend_AdminCanInviteAdmin(t *testing.T) {
	t.Parallel()
	_, err := sendAs(t, invite.RoleAdmin, invite.RoleAdmin)
	require.NoError(t, err)
}

func TestInviteSend_OwnerInviteWithoutMembershipIsRefused(t *testing.T) {
	t.Parallel()
	orgs := newFakeOrgs()
	store := fakes.NewInvite()
	wf := invite.NewSendWorkflow(store, orgs, &recordingMailer{}, "", newTestLogger(), noopUnexpected(nil))
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: uuid.New(), UserID: uuid.New()})
	_, err := wf.Execute(ctx, invite.SendRequest{Email: "new@example.com", Role: invite.RoleOwner})
	require.True(t, invite.IsOwnerRequiredError(err), "got %T: %v", err, err)
	require.Zero(t, store.Len())
}
