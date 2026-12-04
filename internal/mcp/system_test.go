package mcp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/apikey"
	mcpinternal "altalune.id/openwa/internal/mcp"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/testutil/fakes"
)

// SECURITY: a principal already on the request ctx never survives the MCP guard, so HTTP cannot act as the stdio system principal.
func TestMCPHTTP_NeverActsAsSystem(t *testing.T) {
	store := fakes.NewAPIKey()
	key := seedKey(t, store, authn.ScopeDevicesRead)
	var seen session.Principal
	probe := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = session.PrincipalFrom(r.Context()) })
	guard := mcpinternal.Authenticate(authn.Chain{apikey.NewAuthenticator(store, nil, apikey.Scheme{}, fakes.NewMembers())}, tokens.Resource{}, nil)(probe)
	system := session.System(uuid.New(), uuid.Nil, authn.MintableScopes())

	for name, bearer := range map[string]string{"no bearer": "", "valid key": key} {
		t.Run(name, func(t *testing.T) {
			seen = session.Principal{}
			req := httptest.NewRequestWithContext(session.PrincipalInto(t.Context(), system), http.MethodPost, "/mcp", strings.NewReader(`{}`))
			if bearer != "" {
				req.Header.Set("Authorization", "Bearer "+bearer)
			}
			rec := httptest.NewRecorder()
			guard.ServeHTTP(rec, req)

			if bearer == "" {
				if rec.Code != http.StatusUnauthorized || seen.Source != "" {
					t.Fatalf("no bearer: code %d, handler saw %q; want 401 and no call", rec.Code, seen.Source)
				}
				return
			}
			if seen.Source != session.SourceAPIKey {
				t.Fatalf("valid key: handler saw %q, want %q", seen.Source, session.SourceAPIKey)
			}
		})
	}
}
