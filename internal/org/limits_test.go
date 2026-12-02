package org_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/testutil/fakes"
)

func newLimitedService(t *testing.T, mode config.Mode) (*org.Service, *fakes.Org, *fakes.Limits) {
	t.Helper()
	store, lim := fakes.NewOrg(), fakes.NewLimits()
	svc := org.NewService(store, capabilities.Capabilities{OrgCreation: true}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		unexpectedForTest, fakes.UnitOfWork, org.WithLimits(limits.NewService(lim, mode)))
	return svc, store, lim
}

func TestOrgCreate_SecondOrgRefused(t *testing.T) {
	svc, _, lim := newLimitedService(t, config.ModeCloud)
	owner := uuid.New()

	_, err := svc.Create(context.Background(), org.CreateRequest{Name: "First", OwnerID: owner})
	require.NoError(t, err)
	_, err = svc.Create(context.Background(), org.CreateRequest{Name: "Second", OwnerID: owner})
	re, ok := limitReached(err)
	require.True(t, ok, "want *limits.ReachedError, got %T: %v", err, err)
	require.Equal(t, limits.UserOrgsCreated, re.Key)
	require.Equal(t, []limits.Subject{{Kind: limits.SubjectUser, ID: owner}}, lim.Locked[0], "the creator's row is locked before counting")
}

func TestOrgCreate_JoinedLimitCountsMemberships(t *testing.T) {
	svc, store, lim := newLimitedService(t, config.ModeCloud)
	owner := uuid.New()
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectUser, ID: owner}, limits.UserOrgsCreated, limits.Unlimited, uuid.Nil))
	for range 5 {
		o, err := org.NewOrg("joined-"+uuid.NewString()[:8], "Joined", uuid.New())
		require.NoError(t, err)
		require.NoError(t, store.Save(context.Background(), o))
		m, err := org.NewMembership(o.ID, owner, org.RoleMember)
		require.NoError(t, err)
		require.NoError(t, store.SaveMembership(context.Background(), m))
	}

	_, err := svc.Create(context.Background(), org.CreateRequest{Name: "Sixth", OwnerID: owner})
	re, ok := limitReached(err)
	require.True(t, ok, "want *limits.ReachedError, got %T: %v", err, err)
	require.Equal(t, limits.UserOrgsJoined, re.Key)
	require.Equal(t, "Sixth", re.Name)
}

func TestOrgCreate_SelfHostedUnlimited(t *testing.T) {
	svc, _, _ := newLimitedService(t, config.ModeSelfhosted)
	owner := uuid.New()
	for _, name := range []string{"One", "Two", "Three"} {
		_, err := svc.Create(context.Background(), org.CreateRequest{Name: name, OwnerID: owner})
		require.NoError(t, err)
	}
}

func TestOrgCreateAllowed_ReportsTheLimit(t *testing.T) {
	svc, _, _ := newLimitedService(t, config.ModeCloud)
	owner := uuid.New()
	require.NoError(t, svc.CreateAllowed(context.Background(), owner))
	_, err := svc.Create(context.Background(), org.CreateRequest{Name: "First", OwnerID: owner})
	require.NoError(t, err)
	_, ok := limitReached(svc.CreateAllowed(context.Background(), owner))
	require.True(t, ok)
}

func limitReached(err error) (*limits.ReachedError, bool) {
	return errors.AsType[*limits.ReachedError](err)
}

func TestAddMember_RefusedAtSeats(t *testing.T) {
	svc, _, lim := newLimitedService(t, config.ModeCloud)
	owner := uuid.New()
	o, err := svc.Create(context.Background(), org.CreateRequest{Name: "Acme", OwnerID: owner})
	require.NoError(t, err)
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectOrg, ID: o.ID}, limits.OrgMembers, 1, uuid.Nil))

	_, err = svc.AddMember(context.Background(), o.ID, uuid.New(), org.RoleMember)
	re, ok := limitReached(err)
	require.True(t, ok, "got %T: %v", err, err)
	require.Equal(t, limits.OrgMembers, re.Key)
}

func TestOrgCreate_StaffBypassesCreatorLimits(t *testing.T) {
	store, lim := fakes.NewOrg(), fakes.NewLimits()
	svc := org.NewService(store, capabilities.Capabilities{OrgCreation: true, SupportAccess: true}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		unexpectedForTest, fakes.UnitOfWork, org.WithLimits(limits.NewService(lim, config.ModeCloud)))
	staff := uuid.New()
	sys, err := org.NewOrg("system", "System", staff)
	require.NoError(t, err)
	sys.System = true
	require.NoError(t, store.Save(context.Background(), sys))
	m, err := org.NewMembership(sys.ID, staff, org.RoleOwner)
	require.NoError(t, err)
	require.NoError(t, store.SaveMembership(context.Background(), m))

	for _, name := range []string{"One", "Two"} {
		_, err := svc.Create(context.Background(), org.CreateRequest{Name: name, OwnerID: staff})
		require.NoError(t, err, "staff is not held to the per-user org limits")
	}
}
