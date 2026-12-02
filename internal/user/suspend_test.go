package user_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
)

type staffSet map[uuid.UUID]bool

func (s staffSet) IsStaff(_ context.Context, id uuid.UUID) (bool, error) { return s[id], nil }
func (staffSet) SystemOrgID(context.Context) (uuid.UUID, error)          { return uuid.New(), nil }

func suspendFixture(t *testing.T) (*user.Service, staffSet, *user.User, *user.User) {
	t.Helper()
	store := fakes.NewUser()
	staff := staffSet{}
	svc := user.NewService(store, user.GenesisConfig{}, newTestLogger(), noopUnexpected(),
		user.WithSuspension(staff, audit.Recording{UoW: fakes.UnitOfWork}, "help@example.com"))
	op, err := svc.Create(context.Background(), user.CreateRequest{Email: "ops@example.com", Name: "Ops", Source: user.SourceOIDC})
	require.NoError(t, err)
	member, err := svc.Create(context.Background(), user.CreateRequest{Email: "member@example.com", Name: "Member", Source: user.SourceOIDC})
	require.NoError(t, err)
	staff[op.ID] = true
	return svc, staff, op, member
}

func as(id uuid.UUID) context.Context {
	return session.PrincipalInto(context.Background(), session.Principal{UserID: id})
}

func TestSuspend_RequireActiveRefusesWithTheContact(t *testing.T) {
	svc, _, op, member := suspendFixture(t)
	require.NoError(t, svc.RequireActive(context.Background(), member.ID))
	require.NoError(t, svc.Suspend(as(op.ID), member.ID))

	err := svc.RequireActive(context.Background(), member.ID)
	require.True(t, user.IsSuspendedError(err), "got %v", err)
	se, ok := errors.AsType[*user.SuspendedError](err)
	require.True(t, ok)
	require.Equal(t, "This account is suspended. Contact help@example.com.", se.ToAppError().Message())
}

// SECURITY: staff cannot lock staff out, the caller included, so the platform never loses its last operator by accident.
func TestStaffCannotSuspendStaff(t *testing.T) {
	svc, staff, op, member := suspendFixture(t)
	other, err := svc.Create(context.Background(), user.CreateRequest{Email: "ops2@example.com", Name: "Ops 2", Source: user.SourceOIDC})
	require.NoError(t, err)
	staff[other.ID] = true

	require.True(t, user.IsStaffProtectedError(svc.Suspend(as(op.ID), op.ID)), "staff suspending themselves")
	require.True(t, user.IsStaffProtectedError(svc.Suspend(as(op.ID), other.ID)), "staff suspending staff")
	require.True(t, user.IsNotFoundError(svc.Suspend(as(member.ID), op.ID)), "a non-staff caller learns nothing")
	require.NoError(t, svc.RequireActive(context.Background(), op.ID))
	require.NoError(t, svc.Suspend(as(op.ID), member.ID))
	require.NoError(t, svc.Unsuspend(as(op.ID), member.ID))
	require.NoError(t, svc.RequireActive(context.Background(), member.ID), "unsuspend restores access")
}

type scopedStaff struct {
	staffSet
	sys    uuid.UUID
	scopes []uuid.UUID
	staffd []bool
}

func (s *scopedStaff) IsStaff(ctx context.Context, id uuid.UUID) (bool, error) {
	tc, err := tenant.From(ctx)
	s.staffd = append(s.staffd, audit.IsStaff(ctx))
	if err == nil {
		s.scopes = append(s.scopes, tc.OrgID)
	} else {
		s.scopes = append(s.scopes, uuid.Nil)
	}
	return s.staffSet[id], nil
}

func (s *scopedStaff) SystemOrgID(context.Context) (uuid.UUID, error) { return s.sys, nil }

// SECURITY: both staff checks run inside the write's unit of work, so a demotion between check and write cannot slip through.
func TestSuspend_StaffChecksRunInTheWriteTransaction(t *testing.T) {
	store := fakes.NewUser()
	staff := &scopedStaff{staffSet: staffSet{}, sys: uuid.New()}
	svc := user.NewService(store, user.GenesisConfig{}, newTestLogger(), noopUnexpected(),
		user.WithSuspension(staff, audit.Recording{UoW: fakes.UnitOfWork}, "help@example.com"))
	op, err := svc.Create(context.Background(), user.CreateRequest{Email: "ops@example.com", Name: "Ops", Source: user.SourceOIDC})
	require.NoError(t, err)
	member, err := svc.Create(context.Background(), user.CreateRequest{Email: "m@example.com", Name: "M", Source: user.SourceOIDC})
	require.NoError(t, err)
	staff.staffSet[op.ID] = true

	require.NoError(t, svc.Suspend(as(op.ID), member.ID))
	require.Equal(t, []uuid.UUID{staff.sys, staff.sys}, staff.scopes, "caller and target staff checks both run in the system org's write")
	require.Equal(t, []bool{true, true}, staff.staffd, "the write is recorded as staff")
}
