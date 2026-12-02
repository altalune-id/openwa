package apikey_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: an org or project key acts for its creator, so deleting the creator must revoke it; otherwise the key outlives every right it was minted under.
func TestDeleteUser_RevokesOrgAndProjectKeys(t *testing.T) {
	f := newPgFixture(t)
	creator := uuid.New()
	now := time.Now().UTC()
	_, err := f.sqlDB.ExecContext(t.Context(),
		"INSERT INTO "+f.prefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, $3, $3)",
		creator, creator.String()+"@example.com", now)
	require.NoError(t, err)
	ctx := tenant.Into(t.Context(), tenant.Context{OrgID: f.tc.OrgID, UserID: creator})

	orgKey, _, err := apikey.Scheme{}.MintOrg(f.tc.OrgID, "org", []string{authn.ScopeDevicesRead}, apikey.ProjectGrant{All: true}, nil, now)
	require.NoError(t, err)
	orgKey.CreatedBy = creator
	require.NoError(t, f.store.Save(ctx, orgKey))
	projKey, _, err := apikey.Scheme{}.Mint(f.tc.OrgID, f.tc.ProjectID, "project", []string{authn.ScopeDevicesRead}, nil, nil, now)
	require.NoError(t, err)
	projKey.CreatedBy = creator
	require.NoError(t, f.store.Save(ctx, projKey))

	_, err = f.sqlDB.ExecContext(t.Context(), "DELETE FROM "+f.prefix+"users WHERE id = $1", creator)
	require.NoError(t, err)

	for _, id := range []uuid.UUID{orgKey.ID, projKey.ID} {
		got, err := f.store.ByID(ctx, id)
		require.NoError(t, err)
		require.NotNil(t, got.RevokedAt, "key %s must be revoked with its creator", id)
	}
}
