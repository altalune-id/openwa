package invite_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/testutil/fakes"
)

type fakeUsers struct {
	mu    sync.Mutex
	byID  map[uuid.UUID]*invite.UserRef
	byEml map[string]uuid.UUID
	// SaveErr, ByEmailErr — inject failures.
	SaveErr    error
	ByEmailErr error
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{byID: map[uuid.UUID]*invite.UserRef{}, byEml: map[string]uuid.UUID{}}
}

func (f *fakeUsers) ByEmail(_ context.Context, email string) (*invite.UserRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ByEmailErr != nil {
		return nil, f.ByEmailErr
	}
	id, ok := f.byEml[email]
	if !ok {
		return nil, &notFoundErr{msg: "user: not found: email=" + email}
	}
	cp := *f.byID[id]
	return &cp, nil
}

func (f *fakeUsers) Save(_ context.Context, u *invite.UserRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.SaveErr != nil {
		return f.SaveErr
	}
	cp := *u
	f.byID[u.ID] = &cp
	f.byEml[u.Email] = u.ID
	return nil
}

type fakeOrgs struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*invite.OrgRef
	mems map[[2]uuid.UUID]*invite.MembershipRef
	// ByIDErr, MembershipErr, SaveMembershipErr — inject failures.
	ByIDErr             error
	MembershipErr       error
	SaveMembershipErr   error
	saveMembershipCalls int
}

func newFakeOrgs() *fakeOrgs {
	return &fakeOrgs{
		byID: map[uuid.UUID]*invite.OrgRef{},
		mems: map[[2]uuid.UUID]*invite.MembershipRef{},
	}
}

func (f *fakeOrgs) ByID(_ context.Context, id uuid.UUID) (*invite.OrgRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ByIDErr != nil {
		return nil, f.ByIDErr
	}
	if o, ok := f.byID[id]; ok {
		cp := *o
		return &cp, nil
	}
	return nil, &notFoundErr{msg: "org: not found"}
}

func (f *fakeOrgs) SaveMembership(_ context.Context, m *invite.MembershipRef) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saveMembershipCalls++
	if f.SaveMembershipErr != nil {
		return f.SaveMembershipErr
	}
	cp := *m
	f.mems[[2]uuid.UUID{m.OrgID, m.UserID}] = &cp
	return nil
}

func (f *fakeOrgs) MembershipOf(_ context.Context, orgID, userID uuid.UUID) (*invite.MembershipRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.MembershipErr != nil {
		return nil, f.MembershipErr
	}
	if m, ok := f.mems[[2]uuid.UUID{orgID, userID}]; ok {
		cp := *m
		return &cp, nil
	}
	return nil, &invite.MembershipMissingError{}
}

type notFoundErr struct{ msg string }

func (e *notFoundErr) Error() string { return e.msg }

func newAcceptWorkflow(t *testing.T, invites invite.Store, users *fakeUsers, orgs *fakeOrgs, clock func() time.Time) *invite.AcceptWorkflow {
	t.Helper()
	if clock == nil {
		clock = func() time.Time { return time.Now().UTC() }
	}
	unex := 0
	return invite.NewAcceptWorkflow(invites, users, orgs, newTestLogger(), noopUnexpected(&unex), fakes.UnitOfWork, invite.WithAcceptClock(clock))
}

func seedAcceptable(t *testing.T, store invite.Store, orgs *fakeOrgs, orgID uuid.UUID, email string, ttl time.Duration) (*invite.Invite, string) {
	t.Helper()
	raw := "raw-" + uuid.NewString()
	inv, err := invite.New(invite.NewParams{
		OrgID: orgID,
		Email: email,
		Role:  invite.RoleMember,
		TTL:   ttl,
		Token: raw,
	})
	if err != nil {
		t.Fatalf("seed New: %v", err)
	}
	ctx := seedCtx(orgID)
	if err := store.Save(ctx, inv); err != nil {
		t.Fatalf("seed Save: %v", err)
	}
	orgs.byID[orgID] = &invite.OrgRef{ID: orgID, Slug: "acme", Name: "Acme"}
	return inv, raw
}

func seedCtx(orgID uuid.UUID) context.Context {
	return context.Background()
}

func TestAccept_HappyPath_NewUser(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()

	orgID := uuid.New()
	_, raw := seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	res, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "alice@example.com", Name: "Alice"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res.User == nil || res.User.Email != "alice@example.com" {
		t.Errorf("user not created: %+v", res.User)
	}
	if res.Membership == nil || res.Membership.OrgID != orgID {
		t.Errorf("membership missing: %+v", res.Membership)
	}
	if res.Invite == nil || res.Invite.UsedAt == nil {
		t.Errorf("invite must be marked used: %+v", res.Invite)
	}
}

func TestAccept_HappyPath_ExistingUser(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()
	orgID := uuid.New()

	existingID := uuid.New()
	if err := users.Save(context.Background(), &invite.UserRef{ID: existingID, Email: "alice@example.com", Name: "Alice", Source: "oidc"}); err != nil {
		t.Fatal(err)
	}
	_, raw := seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	res, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "alice@example.com"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res.User.ID != existingID {
		t.Errorf("reused existing user ID: got %v want %v", res.User.ID, existingID)
	}
}

func TestAccept_ExistingOwnerKeepsMembership(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()
	orgID := uuid.New()

	ownerID := uuid.New()
	if err := users.Save(context.Background(), &invite.UserRef{ID: ownerID, Email: "owner@example.com", Name: "Owner", Source: "oidc"}); err != nil {
		t.Fatal(err)
	}
	inv, raw := seedAcceptable(t, store, orgs, orgID, "owner@example.com", time.Hour)
	orgs.mems[[2]uuid.UUID{orgID, ownerID}] = &invite.MembershipRef{OrgID: orgID, UserID: ownerID, Role: invite.RoleOwner}

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	res, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "owner@example.com"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	m, err := orgs.MembershipOf(context.Background(), orgID, ownerID)
	if err != nil {
		t.Fatalf("MembershipOf: %v", err)
	}
	if m.Role != invite.RoleOwner {
		t.Errorf("role=%q want owner", m.Role)
	}
	if orgs.saveMembershipCalls != 0 {
		t.Errorf("SaveMembership calls=%d want 0: an existing membership must stay untouched", orgs.saveMembershipCalls)
	}
	if res.Membership == nil || res.Membership.Role != invite.RoleOwner {
		t.Errorf("result membership=%+v want the existing owner row", res.Membership)
	}
	stored, err := store.ByID(context.Background(), inv.ID)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if stored.UsedAt == nil {
		t.Error("invite must be marked used")
	}
}

func TestAccept_NonMemberJoinsWithInviteRole(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()
	orgID := uuid.New()
	_, raw := seedAcceptable(t, store, orgs, orgID, "bob@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	res, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "bob@example.com"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	m, err := orgs.MembershipOf(context.Background(), orgID, res.User.ID)
	if err != nil {
		t.Fatalf("MembershipOf: %v", err)
	}
	if m.Role != invite.RoleMember {
		t.Errorf("role=%q want member", m.Role)
	}
}

func TestAccept_MembershipLookupFailureWritesNothing(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()
	orgID := uuid.New()
	inv, raw := seedAcceptable(t, store, orgs, orgID, "bob@example.com", time.Hour)
	orgs.MembershipErr = errors.New("db down")

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	if _, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "bob@example.com"}); err == nil {
		t.Fatal("Execute: want error on membership lookup failure")
	}
	if orgs.saveMembershipCalls != 0 {
		t.Errorf("SaveMembership calls=%d want 0", orgs.saveMembershipCalls)
	}
	stored, err := store.ByID(context.Background(), inv.ID)
	if err != nil {
		t.Fatalf("ByID: %v", err)
	}
	if stored.UsedAt != nil {
		t.Error("invite must stay pending")
	}
}

func TestAccept_TokenMismatch(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	orgs := newFakeOrgs()
	users := newFakeUsers()
	orgID := uuid.New()
	seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: "wrong-token", Email: "alice@example.com"})
	if !invite.IsTokenMismatchError(err) {
		t.Errorf("want IsTokenMismatchError, got %T: %v", err, err)
	}
}

func TestAccept_EmailMismatch(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	orgs := newFakeOrgs()
	users := newFakeUsers()
	orgID := uuid.New()
	_, raw := seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "eve@example.com"})
	if !invite.IsTokenMismatchError(err) {
		t.Errorf("want IsTokenMismatchError, got %T: %v", err, err)
	}
}

func TestAccept_Expired(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	orgs := newFakeOrgs()
	users := newFakeUsers()
	orgID := uuid.New()
	_, raw := seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, func() time.Time {
		return time.Now().UTC().Add(2 * time.Hour)
	})
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "alice@example.com"})
	if !invite.IsExpiredError(err) {
		t.Errorf("want IsExpiredError, got %T: %v", err, err)
	}
}

func TestAccept_AlreadyUsed(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	orgs := newFakeOrgs()
	users := newFakeUsers()
	orgID := uuid.New()
	_, raw := seedAcceptable(t, store, orgs, orgID, "alice@example.com", time.Hour)

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	if _, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "alice@example.com"}); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if _, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "alice@example.com"}); !invite.IsAlreadyUsedError(err) {
		t.Errorf("second Execute: want IsAlreadyUsedError, got %T: %v", err, err)
	}
}

func TestAccept_EmptyToken(t *testing.T) {
	t.Parallel()
	wf := newAcceptWorkflow(t, fakes.NewInvite(), newFakeUsers(), newFakeOrgs(), nil)
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Email: "alice@example.com"})
	if !invite.IsTokenMismatchError(err) {
		t.Errorf("want IsTokenMismatchError, got %v", err)
	}
}

func TestAccept_InvalidEmail(t *testing.T) {
	t.Parallel()
	wf := newAcceptWorkflow(t, fakes.NewInvite(), newFakeUsers(), newFakeOrgs(), nil)
	_, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: "x", Email: ""})
	if !invite.IsInvalidEmailError(err) {
		t.Errorf("want IsInvalidEmailError, got %v", err)
	}
}

func TestAccept_ExistingMemberKeepsRole(t *testing.T) {
	t.Parallel()
	store := fakes.NewInvite()
	users := newFakeUsers()
	orgs := newFakeOrgs()
	orgID, memberID := uuid.New(), uuid.New()
	if err := users.Save(context.Background(), &invite.UserRef{ID: memberID, Email: "member@example.com", Name: "Member", Source: "oidc"}); err != nil {
		t.Fatal(err)
	}
	orgs.mems[[2]uuid.UUID{orgID, memberID}] = &invite.MembershipRef{OrgID: orgID, UserID: memberID, Role: invite.RoleMember}
	orgs.byID[orgID] = &invite.OrgRef{ID: orgID, Slug: "acme", Name: "Acme"}
	raw := "raw-" + uuid.NewString()
	inv, err := invite.New(invite.NewParams{OrgID: orgID, Email: "member@example.com", Role: invite.RoleOwner, TTL: time.Hour, Token: raw})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), inv); err != nil {
		t.Fatal(err)
	}

	wf := newAcceptWorkflow(t, store, users, orgs, nil)
	if _, err := wf.Execute(context.Background(), invite.AcceptRequest{Token: raw, Email: "member@example.com"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	m, err := orgs.MembershipOf(context.Background(), orgID, memberID)
	if err != nil {
		t.Fatalf("MembershipOf: %v", err)
	}
	if m.Role != invite.RoleMember {
		t.Errorf("role=%q want member: an owner invite must not promote an existing member", m.Role)
	}
	if orgs.saveMembershipCalls != 0 {
		t.Errorf("SaveMembership calls=%d want 0", orgs.saveMembershipCalls)
	}
}
