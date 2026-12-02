package boot_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/controlplane"
	mcpinternal "altalune.id/openwa/internal/mcp"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/user"
)

func joinSecondOrg(t *testing.T, f *mcpFixture) *org.Org {
	t.Helper()
	ctx := t.Context()
	other, err := f.srv.Users.EnsureFromOIDC(ctx, user.Claims{Issuer: f.issuer.url, Subject: "second-org-owner", Email: "second@example.com", EmailVerified: true, Name: "Second"})
	require.NoError(t, err)
	second, err := f.srv.Orgs.Create(ctx, org.CreateRequest{Slug: "second-org", Name: "Second Org", OwnerID: other.ID})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(tenant.Into(ctx, tenant.Context{OrgID: second.ID, UserID: other.ID}), second.ID, f.ownerID, org.RoleMember)
	require.NoError(t, err)
	return second
}

func TestMCP_MultiOrgToken_ListsDevices(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	_, err := f.srv.Devices.Create(f.projCtx, "Home Device")
	require.NoError(t, err)
	joinSecondOrg(t, f)

	token := f.issuer.mint(t, mcpAudience, []string{authn.ScopeDevicesRead})
	rec := f.call(t, token, callToolBody(mcpinternal.ToolDeviceList, map[string]any{"projectId": f.projectID}))
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.NotContains(t, rec.Body.String(), `"isError":true`, "body=%s", rec.Body.String())
	require.Contains(t, rec.Body.String(), "Home Device", "body=%s", rec.Body.String())
}

// SECURITY: a token whose person belongs to two orgs must never reach a store with no org; each procedure resolves an org, asks for one, or refuses.
func TestEveryControlPlaneProcedureResolvesMultiOrgToken(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	joinSecondOrg(t, f)

	token := f.issuer.mint(t, controlAudience, authn.AllScopes())
	procedures := make([]string, 0, len(controlplane.ScopeTable()))
	for proc := range controlplane.ScopeTable() {
		procedures = append(procedures, proc)
	}
	slices.Sort(procedures)
	for _, proc := range procedures {
		t.Run(proc, func(t *testing.T) {
			rec := f.connectRPC(t, token, "/api"+proc, map[string]any{})
			require.NotContains(t, rec.Body.String(), "Tenant context names no org",
				"a two-org token reached %s with no org; body=%s", proc, rec.Body.String())
		})
	}
}
