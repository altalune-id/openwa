package audit_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

// TestRecord_TenantUserIsTheActorWithoutAPrincipal proves a write a person causes with no session, such as an invite accepted at onboarding, names that person, not the system.
func TestRecord_TenantUserIsTheActorWithoutAPrincipal(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID, userID := uuid.New(), uuid.New()
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID, UserID: userID})
	require.NoError(t, uow(ctx, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "member.joined"})
	}))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, audit.ActorUser, entries[0].ActorKind)
	require.Equal(t, userID, entries[0].ActorID)
}

// TestRecord_StaffContextRecordsActorStaff proves an /admin write names the operator as staff, not as a member of the system org.
func TestRecord_StaffContextRecordsActorStaff(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID, staffID := uuid.New(), uuid.New()
	ctx := audit.AsStaff(session.PrincipalInto(tenant.Into(context.Background(), tenant.Context{OrgID: orgID, UserID: staffID}), session.Principal{UserID: staffID, Email: "ops@example.com"}))
	require.NoError(t, uow(ctx, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "limit.plan_set"})
	}))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, audit.ActorStaff, entries[0].ActorKind)
	require.Equal(t, staffID, entries[0].ActorID)
	require.Equal(t, "ops@example.com", entries[0].ActorEmail)
}
