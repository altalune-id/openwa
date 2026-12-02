package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"altalune.id/openwa/internal/apperror"
	mcpinternal "altalune.id/openwa/internal/mcp"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tokens"
)

type refusingAuth struct{ err error }

func (a refusingAuth) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, a.err
}

// SECURITY: a valid credential whose holder is refused is told why with a 403 and no challenge, so the client neither drops its token nor loops through sign-in.
func TestAuthenticate_RefusedHolderGetsTheReason(t *testing.T) {
	why := apperror.New(apperror.CodeUserSuspended, "This account is suspended. Contact help@example.com.", codes.PermissionDenied)
	guard := mcpinternal.Authenticate(refusingAuth{err: &authn.RefusedError{Cause: why}}, tokens.Resource{MetadataURL: "https://x/meta"}, nil)
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), apperror.CodeUserSuspended) || !strings.Contains(rec.Body.String(), "Contact help@example.com") {
		t.Fatalf("body = %s, want the suspension code and message", rec.Body.String())
	}
	if ch := rec.Header().Get("WWW-Authenticate"); ch != "" {
		t.Fatalf("challenge = %q, want none: a challenge sends MCP clients back to sign-in in a loop", ch)
	}
}
