package user_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
)

type fixedCounter struct{ members, joined int64 }

func (c fixedCounter) CountMembers(context.Context, uuid.UUID) (int64, error) { return c.members, nil }
func (c fixedCounter) CountOrgsJoined(context.Context, uuid.UUID) (int64, error) {
	return c.joined, nil
}

func (fixedCounter) IsStaff(context.Context, uuid.UUID) (bool, error) { return false, nil }

func limitedPendingFixture(t *testing.T, c fixedCounter) pendingFixture {
	t.Helper()
	f := newPendingFixture(t)
	f.wf = user.NewOnboardWorkflow(fakes.NewUser(), f.orgs, newFakeProjects(), f.invites, user.Policy{Mode: user.PolicyModeCloud},
		newTestLogger(), noopUnexpected(), fakes.UnitOfWork, user.WithJoinLimits(limits.NewService(fakes.NewLimits(), config.ModeCloud), c))
	return f
}

func TestOnboard_AcceptPending_RefusedAtOrgsJoined(t *testing.T) {
	t.Parallel()
	f := limitedPendingFixture(t, fixedCounter{members: 1, joined: 5})
	userID := uuid.New()

	_, err := f.wf.AcceptPending(context.Background(), userID, "alice@example.com", f.invite)
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok || re.Key != limits.UserOrgsJoined || re.Name != "Acme" {
		t.Fatalf("err = %v, want user.orgs_joined naming Acme", err)
	}
	if _, err := f.orgs.MembershipOf(context.Background(), f.acme.ID, userID); !user.IsMembershipMissingError(err) {
		t.Fatalf("a refused join must not create a membership: %v", err)
	}
	if f.invites.byID[f.invite].AcceptedAt != nil {
		t.Fatal("a refused invite stays pending")
	}
}

func TestOnboard_CloudLoginAtLimitRoutesToSignup(t *testing.T) {
	t.Parallel()
	f := limitedPendingFixture(t, fixedCounter{members: 5})

	_, err := f.wf.Onboard(context.Background(), uuid.New(), "alice@example.com")
	if !user.IsSignupRequiredError(err) {
		t.Fatalf("err = %v, want SignupRequiredError so the person lands where the invite and its refusal show", err)
	}
}
