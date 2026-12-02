package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/boot"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/user"
)

func postSignup(t *testing.T, srv *boot.Server, u *user.User) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/signup/complete", strings.NewReader(url.Values{
		"workspace_name": {"Rollback Works"}, "accept_terms": {"1"},
	}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(probeCookie(t, srv, session.Principal{UserID: u.ID, Email: u.Email}))
	rec := httptest.NewRecorder()
	srv.Web.ServeHTTP(rec, req)
	return rec
}

func TestSignup_CreatesOrgAndFirstProject(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud)
	ctx := context.Background()
	u, err := srv.Users.Create(ctx, user.CreateRequest{Email: "signup-ok@example.com", Name: "Signup", Source: user.SourceOIDC})
	require.NoError(t, err)

	rec := postSignup(t, srv, u)
	require.Equal(t, http.StatusSeeOther, rec.Code, "body=%s", rec.Body.String())
	require.Contains(t, rec.Header().Get("Location"), "/overview")

	orgs, err := srv.Orgs.List(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, orgs, 1)
	projects, err := srv.Projects.List(tenant.Into(ctx, tenant.Context{OrgID: orgs[0].ID, UserID: u.ID}), orgs[0].ID)
	require.NoError(t, err)
	require.Len(t, projects, 1)
}

func TestSignup_ProjectFailureRollsBackOrg(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud)
	ctx := context.Background()
	u, err := srv.Users.Create(ctx, user.CreateRequest{Email: "signup-uow@example.com", Name: "Signup", Source: user.SourceOIDC})
	require.NoError(t, err)

	_, err = srv.Platform.Pool.W.ExecContext(ctx, `
CREATE FUNCTION public.openwa_test_fail_project() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'project insert refused by test'; END $$;
CREATE TRIGGER openwa_test_fail_project BEFORE INSERT ON public.openwa_projects
FOR EACH ROW EXECUTE FUNCTION public.openwa_test_fail_project();`)
	require.NoError(t, err)

	rec := postSignup(t, srv, u)
	require.Equal(t, http.StatusInternalServerError, rec.Code, "body=%s", rec.Body.String())

	orgs, err := srv.Orgs.List(ctx, u.ID)
	require.NoError(t, err)
	require.Empty(t, orgs, "a failed first project must leave no org or membership behind")
}
