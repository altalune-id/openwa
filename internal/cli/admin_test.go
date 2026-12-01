package cli

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/testutil/pgtest"
)

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root := NewRootCmd(stubServerBoot, stubClientBoot)
	out := &bytes.Buffer{}
	root.SetOut(out)
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String(), err
}

func TestAdminLimitsCLI_SetAndClear(t *testing.T) {
	setSelfhostedEnv(t)
	h := pgtest.NewDatabase(t)
	t.Setenv("OPENWA_DB_DSN", h.DSN)
	t.Setenv("OPENWA_DB_ALLOW_BYPASS_RLS", "true")
	_, err := runRoot(t, "migrate", "up")
	require.NoError(t, err)
	conn := h.OpenDB(t)
	_, err = runRoot(t, "admin", "limits", "set", "org.projects", "7")
	require.True(t, IsNoSystemOrgError(err), "an operator write needs the system org to hold its audit row, got %v", err)
	orgID := seedAdminOrg(t, conn, "acme")
	systemID := seedAdminOrg(t, conn, "system")
	_, err = conn.ExecContext(t.Context(), "UPDATE openwa_orgs SET system = true WHERE id = $1", systemID)
	require.NoError(t, err)

	_, err = runRoot(t, "admin", "limits", "set", "org.projects", "7")
	require.NoError(t, err)
	_, err = runRoot(t, "admin", "limits", "set", "org.projects", "unlimited", "--org", "acme")
	require.NoError(t, err)
	out, err := runRoot(t, "admin", "limits", "list")
	require.NoError(t, err)
	for _, want := range []string{"first\torg.projects\t7", "org\t" + orgID.String() + "\torg.projects\tunlimited", "project.devices\tproject\tunlimited"} {
		require.Contains(t, out, want)
	}

	var value sql.NullInt64
	require.NoError(t, conn.QueryRow("SELECT value FROM openwa_limit_overrides WHERE subject_id = $1", orgID).Scan(&value))
	require.False(t, value.Valid, "unlimited stores NULL")

	_, err = runRoot(t, "admin", "limits", "unset", "org.projects", "--org", "acme")
	require.NoError(t, err)
	require.ErrorIs(t, conn.QueryRow("SELECT value FROM openwa_limit_overrides WHERE subject_id = $1", orgID).Scan(&value), sql.ErrNoRows)
	_, err = runRoot(t, "admin", "limits", "unset", "org.projects")
	require.NoError(t, err)
	out, err = runRoot(t, "admin", "limits", "list")
	require.NoError(t, err)
	require.NotContains(t, out, "first\torg.projects\t7")

	var actions []string
	rows, err := conn.QueryContext(t.Context(), "SELECT action FROM openwa_audit_events WHERE org_id = $1 AND actor_kind = 'system' ORDER BY occurred_at", systemID)
	require.NoError(t, err)
	for rows.Next() {
		var a string
		require.NoError(t, rows.Scan(&a))
		actions = append(actions, a)
	}
	require.NoError(t, rows.Close())
	require.Equal(t, []string{"limit.plan_set", "limit.override_set", "limit.override_deleted", "limit.plan_cleared"}, actions)

	_, err = runRoot(t, "admin", "limits", "set", "org.projects", "3", "--user", "nobody@example.com")
	require.True(t, limits.IsSubjectMismatchError(err), "org.projects counts against an org, got %v", err)
	_, err = runRoot(t, "admin", "limits", "set", "no.such_key", "3")
	require.True(t, limits.IsUnknownKeyError(err), "got %v", err)
}

func seedAdminOrg(t *testing.T, conn *sql.DB, slug string) uuid.UUID {
	t.Helper()
	userID, orgID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	_, err := conn.ExecContext(t.Context(), "INSERT INTO openwa_users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, $3, $3)", userID, userID.String()+"@x.co", now)
	require.NoError(t, err)
	_, err = conn.ExecContext(t.Context(), "INSERT INTO openwa_orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, 'Acme', $3, $4, $4)", orgID, slug, userID, now)
	require.NoError(t, err)
	return orgID
}

func TestExitCodeFor_LimitReached(t *testing.T) {
	err := &limits.ReachedError{Key: limits.OrgProjects, Max: 3}
	require.Equal(t, ExitLimitReached, ExitCodeFor(err))
	require.True(t, strings.Contains(err.ToAppError().Message(), "3"))
}
