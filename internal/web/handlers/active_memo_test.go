package handlers_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web/handlers"
)

// TestConsoleRequest_OneUserLookup proves LoadSession and RequireSignedIn share one suspension lookup per request.
func TestConsoleRequest_OneUserLookup(t *testing.T) {
	f := newFixture(t)
	u, err := f.Users.Create(t.Context(), user.CreateRequest{Email: "one@example.com", Name: "One", Source: user.SourceOIDC})
	require.NoError(t, err)
	r := f.authedRequest(t, http.MethodGet, "/", "", session.Principal{UserID: u.ID})
	before := f.UserStore.ByIDCalls
	h := handlers.ActiveMemo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _, ok := f.Deps.RequireSignedIn(w, r)
		require.True(t, ok)
		_, _, ok = f.Deps.LoadSession(r)
		require.True(t, ok)
		_, _, ok = f.Deps.LoadSession(r)
		require.True(t, ok)
	}))
	h.ServeHTTP(httptest.NewRecorder(), r)
	assert.Equal(t, 1, f.UserStore.ByIDCalls-before)
}

// TestRequireSignedIn_LookupFailureIs503 proves a failed suspension lookup is an outage, not a sign-out.
func TestRequireSignedIn_LookupFailureIs503(t *testing.T) {
	f := newFixture(t)
	u, err := f.Users.Create(t.Context(), user.CreateRequest{Email: "two@example.com", Name: "Two", Source: user.SourceOIDC})
	require.NoError(t, err)
	r := f.authedRequest(t, http.MethodGet, "/", "", session.Principal{UserID: u.ID})
	f.UserStore.ByIDErr = errors.New("connection refused")
	f.UserStore.StickyError = true
	w := httptest.NewRecorder()
	_, _, ok := f.Deps.RequireSignedIn(w, r)
	assert.False(t, ok)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}
