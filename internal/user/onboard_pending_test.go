package user_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
)

type pendingFixture struct {
	orgs    *fakeOrgs
	invites *fakeInvites
	wf      *user.OnboardWorkflow
	acme    *user.OrgRef
	invite  uuid.UUID
}

func newPendingFixture(t *testing.T) pendingFixture {
	t.Helper()
	orgs, invites := newFakeOrgs(), newFakeInvites()
	acme := &user.OrgRef{ID: uuid.New(), Slug: "acme", Name: "Acme", OwnerID: uuid.New(), CreatedAt: time.Now().UTC()}
	if err := orgs.Save(context.Background(), acme); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	live, expired, other := uuid.New(), uuid.New(), uuid.New()
	for _, inv := range []*user.InviteRef{
		{ID: live, OrgID: acme.ID, Email: "alice@example.com", Role: "admin", ExpiresAt: now.Add(time.Hour)},
		{ID: expired, OrgID: acme.ID, Email: "alice@example.com", Role: "member", ExpiresAt: now.Add(-time.Hour)},
		{ID: other, OrgID: acme.ID, Email: "bob@example.com", Role: "member", ExpiresAt: now.Add(time.Hour)},
	} {
		if err := invites.Save(context.Background(), inv); err != nil {
			t.Fatal(err)
		}
	}
	wf := user.NewOnboardWorkflow(fakes.NewUser(), orgs, newFakeProjects(), invites, user.Policy{Mode: user.PolicyModeCloud},
		newTestLogger(), noopUnexpected(), fakes.UnitOfWork)
	return pendingFixture{orgs: orgs, invites: invites, wf: wf, acme: acme, invite: live}
}

func TestOnboard_PendingInvites_ListsLiveInvitesForEmail(t *testing.T) {
	t.Parallel()
	f := newPendingFixture(t)

	got, err := f.wf.PendingInvites(context.Background(), "Alice@Example.com")
	if err != nil {
		t.Fatalf("PendingInvites: %v", err)
	}
	if len(got) != 1 || got[0].ID != f.invite || got[0].OrgName != "Acme" || got[0].Role != "admin" {
		t.Fatalf("got %+v, want only the live invite to Acme", got)
	}
}

func TestOnboard_AcceptPending_JoinsTheInvitingOrg(t *testing.T) {
	t.Parallel()
	f := newPendingFixture(t)
	userID := uuid.New()

	res, err := f.wf.AcceptPending(context.Background(), userID, "alice@example.com", f.invite)
	if err != nil {
		t.Fatalf("AcceptPending: %v", err)
	}
	if res.OrgID != f.acme.ID {
		t.Errorf("org=%v want %v", res.OrgID, f.acme.ID)
	}
	m, err := f.orgs.MembershipOf(context.Background(), f.acme.ID, userID)
	if err != nil || m.Role != "admin" {
		t.Fatalf("membership=%+v err=%v, want admin", m, err)
	}
	if f.invites.byID[f.invite].AcceptedAt == nil {
		t.Error("invite must be marked accepted")
	}
}

// SECURITY: an invite is accepted only by the email it names; another person's invite id reads as not invited.
func TestOnboard_AcceptPending_RefusesAnotherEmailsInvite(t *testing.T) {
	t.Parallel()
	f := newPendingFixture(t)
	userID := uuid.New()

	_, err := f.wf.AcceptPending(context.Background(), userID, "mallory@example.com", f.invite)
	if !user.IsNotInvitedError(err) {
		t.Fatalf("err=%v, want NotInvitedError", err)
	}
	if _, err := f.orgs.MembershipOf(context.Background(), f.acme.ID, userID); !user.IsMembershipMissingError(err) {
		t.Fatalf("a refused accept must not create a membership: %v", err)
	}
}
