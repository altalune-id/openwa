package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/schema"
)

func TestPostgres_StampAndSuspendSurviveSave(t *testing.T) {
	store := newPostgresStoreForTest(t)
	ctx := t.Context()
	u, err := user.New("stamp@example.com", "Stamp", user.SourceOIDC)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, u))

	at := time.Date(2026, 11, 24, 8, 30, 0, 0, time.UTC)
	require.NoError(t, store.StampSignIn(ctx, u.ID, at))
	require.NoError(t, store.SetSuspended(ctx, u.ID, &at))
	got, err := store.ByID(ctx, u.ID)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, got), "a later Save keeps the stamp and the suspension")
	got, err = store.ByEmail(ctx, u.Email)
	require.NoError(t, err)
	require.NotNil(t, got.LastSignInAt)
	require.NotNil(t, got.SuspendedAt)
	assert.True(t, at.Equal(*got.LastSignInAt))
	assert.True(t, at.Equal(*got.SuspendedAt))

	require.NoError(t, store.SetSuspended(ctx, u.ID, nil))
	got, err = store.ByID(ctx, u.ID)
	require.NoError(t, err)
	assert.Nil(t, got.SuspendedAt, "unsuspend clears the mark")

	assert.True(t, user.IsNotFoundError(store.StampSignIn(ctx, uuid.New(), at)))
	assert.True(t, user.IsNotFoundError(store.SetSuspended(ctx, uuid.New(), &at)))
}

func TestPostgres_AdminListsCountEveryOrgAndUser(t *testing.T) {
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	store := user.NewStore(db.DBConfig{Schema: h.Schema, TablePrefix: cfg.DB.TablePrefix}, db.Pool{W: sqlDB, R: sqlDB})
	tbl := func(name string) string { return h.Schema + "." + cfg.DB.TablePrefix + name }
	ctx := t.Context()

	alice, err := user.New("alice-admin@example.com", "Alice", user.SourceOIDC)
	require.NoError(t, err)
	bob, err := user.New("bob-admin@example.com", "Bob", user.SourceOIDC)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, alice))
	require.NoError(t, store.Save(ctx, bob))
	project := seedProject(t, sqlDB, tbl, alice.ID)
	var orgID uuid.UUID
	require.NoError(t, sqlDB.QueryRowContext(ctx, "SELECT org_id FROM "+tbl("projects")+" WHERE id = $1", project).Scan(&orgID))
	now := time.Now().UTC()
	for _, m := range []struct {
		who  uuid.UUID
		role string
	}{{alice.ID, "owner"}, {bob.ID, "member"}} {
		_, err := sqlDB.ExecContext(ctx, "INSERT INTO "+tbl("memberships")+" (id, org_id, user_id, role, created_at) VALUES ($1, $2, $3, $4, $5)", uuid.New(), orgID, m.who, m.role, now)
		require.NoError(t, err)
	}
	_, err = sqlDB.ExecContext(ctx, "INSERT INTO "+tbl("devices")+" (id, public_id, org_id, project_id, name, created_at, updated_at) VALUES ($1, 'dev_admincount000001', $2, $3, 'Phone', $4, $4)", uuid.New(), orgID, project, now)
	require.NoError(t, err)

	orgs, err := store.AdminListOrgs(ctx)
	require.NoError(t, err)
	require.Len(t, orgs, 1)
	assert.Equal(t, orgID, orgs[0].ID)
	assert.Equal(t, int64(2), orgs[0].MemberCount)
	assert.Equal(t, int64(1), orgs[0].ProjectCount)
	assert.Equal(t, int64(1), orgs[0].DeviceCount)

	users, err := store.AdminListUsers(ctx)
	require.NoError(t, err)
	counts := map[string]int64{}
	for _, u := range users {
		counts[u.Email] = u.OrgCount
	}
	assert.Equal(t, map[string]int64{alice.Email: 1, bob.Email: 1}, counts)
}
