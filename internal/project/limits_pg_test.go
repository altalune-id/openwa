package project_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/schema"
)

type slowCountStore struct{ project.Store }

func (s slowCountStore) List(ctx context.Context, orgID uuid.UUID) ([]*project.Project, error) {
	out, err := s.Store.List(ctx, orgID)
	time.Sleep(50 * time.Millisecond)
	return out, err
}

// SECURITY: concurrent creates at the limit minus one must leave exactly one winner; without the org row lock every one of them counts the same rows and passes. Runs as a NOBYPASSRLS role under FORCE RLS.
func TestLimits_ConcurrentCreatesStopAtLimit(t *testing.T) {
	h := pgtest.New(t)
	suffix := strings.ToLower(strings.ReplaceAll(uuid.NewString()[:8], "-", ""))
	ownerRole, appRole, prefix := "openwa_limowner_"+suffix, "openwa_limapp_"+suffix, "l"+suffix+"_"
	admin, err := db.Open(t.Context(), db.DBConfig{DSN: h.DSN}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	pgtest.CreateRole(t, admin, ownerRole, "NOLOGIN BYPASSRLS")
	pgtest.CreateRole(t, admin, appRole, "LOGIN PASSWORD 'pw' NOBYPASSRLS")
	for _, stmt := range []string{
		`GRANT USAGE, CREATE ON SCHEMA public TO %[1]q`,
		`GRANT USAGE ON SCHEMA public TO %[2]q`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %[2]q`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO %[2]q`,
	} {
		_, err := admin.ExecContext(t.Context(), fmt.Sprintf(stmt, ownerRole, appRole))
		require.NoError(t, err)
	}
	migDB, err := db.Open(t.Context(), db.DBConfig{DSN: h.DSN, Role: ownerRole, MaxOpenConns: 1}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = migDB.Close() })
	cfg := config.Defaults()
	cfg.DB.Schema = "public"
	cfg.DB.TablePrefix = prefix
	cfg.DB.AllowBypassRLS = false
	cfg.Tenant.RLSEnforce = true
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))

	ownerID, orgID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	_, err = migDB.ExecContext(t.Context(), "INSERT INTO public."+prefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, $3, $3)", ownerID, ownerID.String()+"@x.co", now)
	require.NoError(t, err)
	_, err = migDB.ExecContext(t.Context(), "INSERT INTO public."+prefix+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1, 'acme', 'Acme', $2, $3, $3)", orgID, ownerID, now)
	require.NoError(t, err)

	appConn, err := db.Open(t.Context(), db.DBConfig{DSN: pgtest.DSNWithUser(t, h.DSN, appRole, "pw"), MaxOpenConns: 16}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = appConn.Close() })
	dbCfg := db.DBConfig{Schema: "public", TablePrefix: prefix}
	pool := db.Pool{W: appConn, R: appConn}
	pc := tenant.NewPgConn(appConn)

	svc := project.NewService(slowCountStore{project.NewStore(dbCfg, pool, pc)}, discardLog(), failOnUnexpected(t), tenant.NewUnitOfWork(pc),
		project.WithLimits(limits.NewService(limits.NewStore(dbCfg, pool), config.ModeCloud)))
	ctx := tenant.Into(t.Context(), tenant.Context{OrgID: orgID, UserID: ownerID})
	for range 2 {
		_, err := svc.Create(ctx, orgID, "", "Existing")
		require.NoError(t, err)
	}

	const racers = 8
	var wg sync.WaitGroup
	errs := make([]error, racers)
	for i := range racers {
		wg.Go(func() {
			_, errs[i] = svc.Create(ctx, orgID, "", "Racer")
		})
	}
	wg.Wait()

	var won, refused int
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case limits.IsReachedError(err):
			refused++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	require.Equal(t, 1, won, "exactly one create fits under the limit")
	require.Equal(t, racers-1, refused)
	got, err := svc.List(ctx, orgID)
	require.NoError(t, err)
	require.Len(t, got, 3)
}
