package cli

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/boot"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
)

// TestCLI_SuspendedLocalPrincipalIsRefused proves a local profile, which outlives a suspension, acts on nothing once its person is suspended.
func TestCLI_SuspendedLocalPrincipalIsRefused(t *testing.T) {
	store := fakes.NewUser()
	unexpected := func(_ context.Context, _ string, cause error, _ ...any) *apperror.AppError {
		t.Fatalf("unexpected: %v", cause)
		return nil
	}
	users := user.NewService(store, user.GenesisConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil)), unexpected)
	u, err := users.Create(t.Context(), user.CreateRequest{Email: "gone@example.com", Name: "Gone", Source: user.SourceOIDC})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := store.SetSuspended(t.Context(), u.ID, &now); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"org", "list"},
		{"org", "create", "--name", "Acme"},
		{"project", "list"},
		{"project", "create", "--name", "Alpha"},
		{"invite", "list"},
		{"invite", "send", "--email", "new@example.com"},
		{"invite", "revoke", u.ID.String()},
	} {
		t.Run(args[0]+" "+args[1], func(t *testing.T) {
			sessPath := setSelfhostedEnv(t)
			clearCLIEnv(t)
			writeRemoteProfile(t, sessPath, defaultProfile, profile{Principal: principalView{
				Source: "oidc", UserID: u.ID.String(), Email: u.Email, ActiveOrgID: u.ID.String(), ActiveProjectID: u.ID.String(),
			}})
			bootServer := func(context.Context, *config.Config, ...boot.Option) (*boot.Server, error) {
				return &boot.Server{Users: users}, nil
			}
			root := NewRootCmd(bootServer, stubClientBoot)
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetArgs(args)
			err := root.ExecuteContext(context.Background())
			if !user.IsSuspendedError(err) {
				t.Fatalf("err = %v, want SuspendedError", err)
			}
			if code := ExitCodeFor(err); code == 0 || code == 1 {
				t.Fatalf("exit code = %d, want a stable refusal code", code)
			}
		})
	}
}
