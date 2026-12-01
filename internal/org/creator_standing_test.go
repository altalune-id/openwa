package org_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/schema"
)

func TestPostgres_CreatorStanding_ReadsRoleAndSuspensionTogether(t *testing.T) {
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.DSN, cfg.DB.Schema, cfg.DB.AllowBypassRLS = h.DSN, h.Schema, true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	pfx := cfg.DB.TablePrefix
	store := org.NewStore(db.DBConfig{Schema: h.Schema, TablePrefix: pfx}, db.Pool{W: sqlDB, R: sqlDB}, tenant.NewPgConn(sqlDB))
	now := time.Now().UTC()
	user := func(suspended bool) uuid.UUID {
		id := uuid.New()
		var at any
		if suspended {
			at = now
		}
		_, err := sqlDB.ExecContext(t.Context(), "INSERT INTO "+pfx+"users (id, email, name, avatar_url, is_admin, created_at, updated_at, suspended_at) VALUES ($1, $2, '', '', false, $3, $3, $4)", id, id.String()+"@x.co", now, at)
		require.NoError(t, err)
		return id
	}
	owner, member, gone, outsider := user(false), user(false), user(true), user(false)
	o, err := org.NewOrg("acme", "Acme", owner)
	require.NoError(t, err)
	ctx := tenant.Into(t.Context(), tenant.Context{OrgID: o.ID, UserID: owner})
	require.NoError(t, store.Save(ctx, o))
	for id, role := range map[uuid.UUID]org.Role{owner: org.RoleOwner, member: org.RoleMember, gone: org.RoleAdmin} {
		m, err := org.NewMembership(o.ID, id, role)
		require.NoError(t, err)
		require.NoError(t, store.SaveMembership(ctx, m))
	}

	for name, tc := range map[string]struct {
		id   uuid.UUID
		want org.Standing
	}{
		"owner":     {owner, org.Standing{Member: true, Role: org.RoleOwner}},
		"member":    {member, org.Standing{Member: true, Role: org.RoleMember}},
		"suspended": {gone, org.Standing{Member: true, Role: org.RoleAdmin, Suspended: true}},
		"outsider":  {outsider, org.Standing{}},
		"no user":   {uuid.New(), org.Standing{}},
	} {
		got, err := store.CreatorStanding(ctx, o.ID, tc.id)
		require.NoError(t, err, name)
		assert.Equal(t, tc.want, got, name)
	}
}
