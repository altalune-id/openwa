package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/auth"
)

var errSuspended = errors.New("suspended")

// SECURITY: a refused person never reaches onboarding, so a suspended sign-in accepts no pending invite.
func TestOIDCLogin_GateRunsBeforeOnboard(t *testing.T) {
	t.Parallel()
	onboarded := false
	o := auth.NewOIDCLogin(
		func(_ context.Context, _ auth.EnsureClaims) (*auth.UserRef, bool, error) {
			return &auth.UserRef{ID: uuid.New(), Email: "a@b.co"}, false, nil
		},
		func(_ context.Context, _ auth.OnboardRequest) (auth.OnboardResult, error) {
			onboarded = true
			return auth.OnboardResult{}, nil
		},
		newTestLogger(),
		noopUnexpected(),
		auth.WithOIDCGate(func(context.Context, uuid.UUID) error { return errSuspended }),
	)
	_, err := o.Execute(context.Background(), auth.OIDCClaims{Issuer: "iss", Subject: "sub", Email: "a@b.co", EmailVerified: true})
	if !errors.Is(err, errSuspended) {
		t.Fatalf("err = %v, want the gate's refusal", err)
	}
	if onboarded {
		t.Fatal("onboarding ran for a refused person")
	}
}
