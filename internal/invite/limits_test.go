package invite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

type fixedCounter struct{ members, joined int64 }

func (c fixedCounter) CountMembers(context.Context, uuid.UUID) (int64, error) { return c.members, nil }
func (c fixedCounter) CountOrgsJoined(context.Context, uuid.UUID) (int64, error) {
	return c.joined, nil
}

func (fixedCounter) IsStaff(context.Context, uuid.UUID) (bool, error) { return false, nil }

func cloudLimits() *limits.Service { return limits.NewService(fakes.NewLimits(), config.ModeCloud) }

func acceptWithCounter(t *testing.T, c fixedCounter) (*fakes.Invite, *fakeOrgs, *invite.Invite, error) {
	t.Helper()
	store, users, orgs := fakes.NewInvite(), newFakeUsers(), newFakeOrgs()
	orgID := uuid.New()
	inv, raw := seedAcceptable(t, store, orgs, orgID, "new@example.com", time.Hour)
	wf := invite.NewAcceptWorkflow(store, users, orgs, newTestLogger(), noopUnexpected(nil), fakes.UnitOfWork,
		invite.WithAcceptLimits(cloudLimits(), c))
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "new@example.com"})
	return store, orgs, inv, err
}

func TestInviteAccept_RefusedAtOrgsJoined(t *testing.T) {
	t.Parallel()
	store, orgs, inv, err := acceptWithCounter(t, fixedCounter{members: 1, joined: 5})
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "got %T: %v", err, err)
	require.Equal(t, limits.UserOrgsJoined, re.Key)
	require.Equal(t, "Acme", re.Name, "the refusal names the org the person tried to join")
	require.Zero(t, orgs.saveMembershipCalls)
	stored, err := store.ByID(context.Background(), inv.ID)
	require.NoError(t, err)
	require.Nil(t, stored.UsedAt, "a refused invite stays pending")
}

func TestInviteAccept_RefusedAtSeats(t *testing.T) {
	t.Parallel()
	_, orgs, _, err := acceptWithCounter(t, fixedCounter{members: 5, joined: 0})
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "got %T: %v", err, err)
	require.Equal(t, limits.OrgMembers, re.Key)
	require.Zero(t, orgs.saveMembershipCalls)
}

func TestInviteAccept_UnderLimitsJoins(t *testing.T) {
	t.Parallel()
	_, orgs, _, err := acceptWithCounter(t, fixedCounter{members: 4, joined: 4})
	require.NoError(t, err)
	require.Equal(t, 1, orgs.saveMembershipCalls)
}

func TestInviteSend_RefusedAtSeatsCountingPending(t *testing.T) {
	t.Parallel()
	orgID, ownerID := uuid.New(), uuid.New()
	store := fakes.NewInvite()
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID, UserID: ownerID})
	wf := invite.NewSendWorkflow(store, nil, &recordingMailer{}, "", newTestLogger(), noopUnexpected(nil),
		invite.WithSendLimits(cloudLimits(), fixedCounter{members: 4}), invite.WithSendUnitOfWork(fakes.UnitOfWork))
	_, err := wf.Execute(ctx, invite.SendRequest{Email: "one@example.com", Role: invite.RoleMember})
	require.NoError(t, err, "4 members and no pending invite leave one seat")

	_, err = wf.Execute(ctx, invite.SendRequest{Email: "two@example.com", Role: invite.RoleMember})
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "got %T: %v", err, err)
	require.Equal(t, limits.OrgMembers, re.Key)
	require.Equal(t, int64(1), re.Pending)
	require.Equal(t, 1, store.Len())
}
