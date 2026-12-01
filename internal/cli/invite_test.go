package cli

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/boot"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/mailer"
)

type roleLookup struct{ role invite.Role }

func (l roleLookup) MembershipOf(_ context.Context, orgID, userID uuid.UUID) (*invite.MembershipRef, error) {
	return &invite.MembershipRef{OrgID: orgID, UserID: userID, Role: l.role}, nil
}

type nopInviteMailer struct{}

func (nopInviteMailer) Send(context.Context, mailer.Message) error { return nil }

func inviteSendAs(t *testing.T, role invite.Role) (*fakes.Invite, error) {
	t.Helper()
	sessPath := setSelfhostedEnv(t)
	clearCLIEnv(t)
	store := fakes.NewInvite()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	unexpected := func(_ context.Context, _ string, cause error, _ ...any) *apperror.AppError {
		t.Fatalf("unexpected: %v", cause)
		return nil
	}
	users := user.NewService(fakes.NewUser(), user.GenesisConfig{}, log, unexpected)
	caller, err := users.Create(t.Context(), user.CreateRequest{Email: "admin@example.com", Name: "Admin", Source: user.SourceOIDC})
	if err != nil {
		t.Fatal(err)
	}
	writeRemoteProfile(t, sessPath, defaultProfile, profile{Principal: principalView{
		Source: "genesis", UserID: caller.ID.String(), Email: "admin@example.com", ActiveOrgID: uuid.NewString(),
	}})
	send := invite.NewSendWorkflow(store, roleLookup{role: role}, nopInviteMailer{}, "http://127.0.0.1", log, unexpected)
	svc := invite.NewService(store, send, nil, true, log, unexpected)
	bootServer := func(context.Context, *config.Config, ...boot.Option) (*boot.Server, error) {
		return &boot.Server{Invites: svc, Users: users}, nil
	}
	root := NewRootCmd(bootServer, stubClientBoot)
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"invite", "send", "--email", "new@example.com", "--role", "owner"})
	return store, root.ExecuteContext(context.Background())
}

func TestCLIInvite_AdminOwnerInvite_Refused(t *testing.T) {
	store, err := inviteSendAs(t, invite.RoleAdmin)
	if !invite.IsOwnerRequiredError(err) {
		t.Fatalf("err = %v, want OwnerRequiredError", err)
	}
	if store.Len() != 0 {
		t.Fatalf("stored %d invites, want 0", store.Len())
	}
}

func TestCLIInvite_OwnerOwnerInvite_Sent(t *testing.T) {
	store, err := inviteSendAs(t, invite.RoleOwner)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if store.Len() != 1 {
		t.Fatalf("stored %d invites, want 1", store.Len())
	}
}
