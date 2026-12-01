package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/auth"
	mcpinternal "altalune.id/openwa/internal/mcp"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/user"
)

func staffCtx(t *testing.T, f *mcpFixture) context.Context {
	t.Helper()
	staff, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "staff-" + uuid.NewString()[:8] + "@example.com", Name: "Staff", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.BootstrapSingleton(t.Context(), "ops", "Ops", staff.ID)
	require.NoError(t, err)
	return session.PrincipalInto(t.Context(), session.Principal{UserID: staff.ID, Source: session.SourceOIDC})
}

func consoleGET(t *testing.T, f *mcpFixture, userID uuid.UUID, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(probeCookie(t, f.srv, session.Principal{UserID: userID, ActiveOrgID: f.orgID, Source: session.SourceOIDC}))
	rec := httptest.NewRecorder()
	f.srv.Web.ServeHTTP(rec, req)
	return rec
}

// TestSuspended_RefusedOnEverySurface suspends a person and drives sign-in, console, procedure, MCP and a key they created. SECURITY: one check per surface, so none lets a suspended person act.
func TestSuspended_RefusedOnEverySurface(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	const list = "/api/device.v1.DeviceService/ListDevices"
	body := map[string]any{"projectId": f.projectID}
	require.Equal(t, http.StatusOK, f.connectRPC(t, f.deviceKey, list, body).Code, "the key works before the suspension")
	require.Equal(t, http.StatusOK, consoleGET(t, f, f.ownerID, "/orgs/mcp-org").Code)

	staff := staffCtx(t, f)
	require.NoError(t, f.srv.Users.Suspend(staff, f.ownerID))

	_, err := f.srv.Auth.LoginOIDC(t.Context(), auth.OIDCClaims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true})
	assert.True(t, user.IsSuspendedError(err), "sign-in: got %T: %v", err, err)

	rec := consoleGET(t, f, f.ownerID, "/orgs/mcp-org")
	assert.Equal(t, http.StatusForbidden, rec.Code, "console")
	assert.Contains(t, rec.Body.String(), "data-suspended", "console")

	proc := f.connectRPC(t, f.issuer.mint(t, controlAudience, authn.AllScopes()), list, body)
	assert.Equal(t, http.StatusForbidden, proc.Code, "procedure: %s", proc.Body.String())
	assert.Contains(t, proc.Body.String(), apperror.CodeUserSuspended, "procedure names the suspension")
	requireBareChallenge(t, proc.Header().Get("WWW-Authenticate"), "procedure")

	mcp := f.call(t, f.issuer.mint(t, mcpAudience, []string{authn.ScopeDevicesRead}), callToolBody(mcpinternal.ToolDeviceList, map[string]any{"projectId": f.projectID}))
	assert.Equal(t, http.StatusForbidden, mcp.Code, "MCP: %s", mcp.Body.String())
	assert.Contains(t, mcp.Body.String(), apperror.CodeUserSuspended, "MCP names the suspension")
	assert.Empty(t, mcp.Header().Get("WWW-Authenticate"), "MCP sends no challenge, so the client does not loop through sign-in")

	assert.Equal(t, http.StatusUnauthorized, f.connectRPC(t, f.deviceKey, list, body).Code, "a key acts for its creator, so it stops with them")

	require.NoError(t, f.srv.Users.Unsuspend(staff, f.ownerID))
	assert.Equal(t, http.StatusOK, f.connectRPC(t, f.issuer.mint(t, controlAudience, authn.AllScopes()), list, body).Code, "unsuspend restores access")
	assert.Equal(t, http.StatusOK, f.connectRPC(t, f.deviceKey, list, body).Code, "unsuspend restores the key")
}

// requireBareChallenge pins RFC 6750 Section 3: a refused request names the resource metadata, and no error value, since the token itself is valid.
func requireBareChallenge(t *testing.T, header, surface string) {
	t.Helper()
	assert.True(t, strings.HasPrefix(header, "Bearer "), "%s: WWW-Authenticate=%q", surface, header)
	assert.Contains(t, header, "resource_metadata=", surface)
	assert.NotContains(t, header, "error=", surface)
}
