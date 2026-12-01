package org_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/openwa/gen/go/apperror/v1"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/schema"
)

type failingMembershipStore struct{ org.Store }

func (failingMembershipStore) SaveMembership(context.Context, *org.Membership) error {
	return errors.New("membership insert failed")
}

type createFixture struct {
	store   org.Store
	uow     tenant.UnitOfWork
	ownerID uuid.UUID
	count   func(t *testing.T, slug string) int
}

func newCreateFixture(t *testing.T) createFixture {
	t.Helper()
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))

	prefix := cfg.DB.TablePrefix
	pc := tenant.NewPgConn(sqlDB)
	ownerID := uuid.New()
	_, err := sqlDB.ExecContext(t.Context(),
		"INSERT INTO "+prefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, $3, $3)",
		ownerID, ownerID.String()+"@x.co", time.Now().UTC())
	require.NoError(t, err)
	return createFixture{
		store:   org.NewStore(db.DBConfig{Schema: h.Schema, TablePrefix: prefix}, db.Pool{W: sqlDB, R: sqlDB}, pc),
		uow:     tenant.NewUnitOfWork(pc),
		ownerID: ownerID,
		count: func(t *testing.T, slug string) int {
			t.Helper()
			var n int
			require.NoError(t, sqlDB.QueryRowContext(t.Context(), "SELECT count(*) FROM "+prefix+"orgs WHERE slug = $1", slug).Scan(&n))
			return n
		},
	}
}

func unexpectedForTest(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
	return apperror.New("openwa.unexpected", msg, codes.Internal, &apperrorv1.ErrorDetail{Code: "openwa.unexpected"}).WithCause(cause)
}

func TestOrgCreate_MembershipFailureRollsBackOrg(t *testing.T) {
	f := newCreateFixture(t)
	svc := org.NewService(failingMembershipStore{f.store}, capabilities.Capabilities{OrgCreation: true},
		slog.New(slog.NewTextHandler(io.Discard, nil)), unexpectedForTest, f.uow)

	_, err := svc.Create(t.Context(), org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: f.ownerID})
	require.Error(t, err)
	require.Zero(t, f.count(t, "acme"), "the org row must roll back with its failed membership")
}

func TestOrgCreateWith_ThenFailureRollsBackOrg(t *testing.T) {
	f := newCreateFixture(t)
	svc := org.NewService(f.store, capabilities.Capabilities{OrgCreation: true},
		slog.New(slog.NewTextHandler(io.Discard, nil)), unexpectedForTest, f.uow)

	thenErr := errors.New("first project failed")
	_, err := svc.CreateWith(t.Context(), org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: f.ownerID},
		func(context.Context, *org.Org) error { return thenErr })
	require.ErrorIs(t, err, thenErr)
	require.Zero(t, f.count(t, "acme"), "the org row must roll back when the caller's step fails")
}

// SECURITY: runs as a NOBYPASSRLS role under FORCE RLS with limits on, so the signup transaction, its row locks and its counts must pass the real policies and grants.
func TestSignupWorkspace_AppRoleUnderRLS(t *testing.T) {
	f := newDefinerFixture(t)
	pc := tenant.NewPgConn(f.appConn)
	uow := tenant.NewUnitOfWork(pc)
	dbCfg := db.DBConfig{Schema: "public", TablePrefix: f.prefix}
	pool := db.Pool{W: f.appConn, R: f.appConn}
	lim := limits.NewService(limits.NewStore(dbCfg, pool), config.ModeCloud)
	orgs := org.NewService(f.store, capabilities.Capabilities{OrgCreation: true},
		slog.New(slog.NewTextHandler(io.Discard, nil)), unexpectedForTest, uow, org.WithLimits(lim))
	projects := project.NewService(project.NewStore(dbCfg, pool, pc),
		slog.New(slog.NewTextHandler(io.Discard, nil)), unexpectedForTest, uow, project.WithLimits(lim))

	var proj *project.Project
	o, err := orgs.CreateWith(t.Context(), org.CreateRequest{Name: "Signup Under RLS", OwnerID: f.userID}, func(ctx context.Context, o *org.Org) error {
		var err error
		proj, err = projects.Create(ctx, o.ID, "", "Signup Under RLS")
		return err
	})
	require.NoError(t, err)
	require.Equal(t, o.ID, proj.OrgID)

	scoped := tenant.Into(t.Context(), tenant.Context{OrgID: o.ID, UserID: f.userID})
	m, err := orgs.MembershipOf(scoped, o.ID, f.userID)
	require.NoError(t, err)
	require.Equal(t, org.RoleOwner, m.Role)
	got, err := projects.List(scoped, o.ID)
	require.NoError(t, err)
	require.Len(t, got, 1)
}
