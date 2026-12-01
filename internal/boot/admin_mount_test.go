package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/user"
)

func adminGET(t *testing.T, srv interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
}, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

// TestAdmin_NotFoundForNonStaff boots a cloud server and proves /admin answers staff only, with a 404 to everyone else.
func TestAdmin_NotFoundForNonStaff(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud)
	ctx := context.Background()
	member, err := srv.Users.Create(ctx, user.CreateRequest{Email: "plain@example.com", Name: "Plain", Source: user.SourceOIDC})
	require.NoError(t, err)
	staff, err := srv.Users.Create(ctx, user.CreateRequest{Email: "ops@example.com", Name: "Ops", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = srv.Orgs.BootstrapSingleton(ctx, "ops", "Ops", staff.ID)
	require.NoError(t, err)

	assert.Equal(t, http.StatusNotFound, adminGET(t, srv.Web, probeCookie(t, srv, session.Principal{UserID: member.ID, Source: session.SourceOIDC})).Code)
	assert.Equal(t, http.StatusOK, adminGET(t, srv.Web, probeCookie(t, srv, session.Principal{UserID: staff.ID, Source: session.SourceOIDC})).Code)
}

// TestAdmin_NotMountedSelfHosted proves a self-hosted deployment registers no /admin route at all.
func TestAdmin_NotMountedSelfHosted(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeSelfhosted)
	assert.False(t, slices.ContainsFunc(srv.Routes, func(r string) bool { return strings.HasSuffix(r, " /admin") || strings.Contains(r, " /admin/") }),
		"self-hosted mounts no /admin route: %v", srv.Routes)
}
