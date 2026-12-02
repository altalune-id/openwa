package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/auth"
	"altalune.id/openwa/internal/password"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web/handlers"
)

// TestLocalSignIn_SuspendedSeesTheSuspendedPage proves a refused sign-in names the suspension, not a generic failure.
func TestLocalSignIn_SuspendedSeesTheSuspendedPage(t *testing.T) {
	f := newFixture(t)
	f.Cfg.Compliance.ContactEmail = "help@example.com"
	hash, err := password.Hash("secret12")
	require.NoError(t, err)
	local := auth.NewLocalLogin(&authUserStore{store: f.UserStore}, auth.Genesis{Email: "root@example.com", PasswordHash: hash, Name: "Root"},
		discardLogger(), passthroughUnexpected(), auth.WithLocalNotFound(user.IsNotFoundError))
	authSvc := auth.NewService(local, nil, discardLogger(), passthroughUnexpected(),
		auth.WithSignInGate(func(context.Context, uuid.UUID) error { return &user.SuspendedError{Contact: "help@example.com"} }))
	mux := http.NewServeMux()
	handlers.NewAuthHandler(f.Deps, authSvc, f.Users, f.Orgs, f.Projects, nil, nil).Register(mux)

	body := "email=" + url.QueryEscape("root@example.com") + "&password=secret12"
	r := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "data-suspended")
}
