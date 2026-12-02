package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/auth"
)

type stampRecorder struct {
	ids []uuid.UUID
	err error
}

func (s *stampRecorder) stamp(_ context.Context, id uuid.UUID) error {
	s.ids = append(s.ids, id)
	return s.err
}

func signInWorkflows() (*auth.LocalLogin, *auth.OIDCLogin, *auth.UserRef) {
	genesis := auth.Genesis{Email: "admin@example.com", PasswordHash: "root", Name: "Root"}
	local := auth.NewLocalLogin(newFakeUserStore(), genesis, newTestLogger(), noopUnexpected(),
		auth.WithLocalVerifier(exactVerifier),
		auth.WithLocalNotFound(func(err error) bool { return errors.As(err, new(notFoundErr)) }),
	)
	u := &auth.UserRef{ID: uuid.New(), Email: "alice@example.com", Name: "Alice", Source: "oidc"}
	oidc := auth.NewOIDCLogin(
		func(context.Context, auth.EnsureClaims) (*auth.UserRef, bool, error) { return u, false, nil },
		nil, newTestLogger(), noopUnexpected(),
	)
	return local, oidc, u
}

func TestSignIn_StampsLastSignIn(t *testing.T) {
	t.Parallel()
	local, oidc, u := signInWorkflows()

	rec := &stampRecorder{}
	s := auth.NewService(local, oidc, newTestLogger(), noopUnexpected(), auth.WithSignInStamp(rec.stamp))
	p, err := s.LoginLocal(context.Background(), auth.Credentials{Email: "admin@example.com", Password: "root"})
	require.NoError(t, err)
	_, err = s.LoginOIDC(context.Background(), auth.OIDCClaims{Issuer: "https://idp", Subject: "sub", Email: u.Email})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{p.UserID, u.ID}, rec.ids)

	_, err = s.LoginLocal(context.Background(), auth.Credentials{Email: "admin@example.com", Password: "wrong"})
	require.Error(t, err)
	assert.Len(t, rec.ids, 2, "a failed sign-in stamps nothing")

	broken := auth.NewService(nil, oidc, newTestLogger(), noopUnexpected(), auth.WithSignInStamp((&stampRecorder{err: errors.New("db down")}).stamp))
	_, err = broken.LoginOIDC(context.Background(), auth.OIDCClaims{Issuer: "https://idp", Subject: "sub", Email: u.Email})
	require.NoError(t, err, "a failed stamp never blocks sign-in")
}

// SECURITY: the gate runs after every sign-in workflow, so no way of signing in lets a refused user through.
func TestSignIn_GateRefusesEveryWorkflow(t *testing.T) {
	t.Parallel()
	local, oidc, u := signInWorkflows()
	refused := errors.New("suspended")
	rec := &stampRecorder{}
	s := auth.NewService(local, oidc, newTestLogger(), noopUnexpected(),
		auth.WithSignInGate(func(context.Context, uuid.UUID) error { return refused }), auth.WithSignInStamp(rec.stamp))

	_, err := s.LoginLocal(context.Background(), auth.Credentials{Email: "admin@example.com", Password: "root"})
	require.ErrorIs(t, err, refused)
	_, err = s.LoginOIDC(context.Background(), auth.OIDCClaims{Issuer: "https://idp", Subject: "sub", Email: u.Email})
	require.ErrorIs(t, err, refused)
	require.Empty(t, rec.ids, "a refused sign-in is not stamped")
}
