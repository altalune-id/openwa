package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web/handlers"
)

type stubSignupInvites struct {
	pending  []user.PendingInvite
	result   user.OnboardResult
	accepted []string
	err      error
}

func (s *stubSignupInvites) PendingInvites(context.Context, string) ([]user.PendingInvite, error) {
	return s.pending, nil
}

func (s *stubSignupInvites) AcceptPending(_ context.Context, userID uuid.UUID, email string, inviteID uuid.UUID) (user.OnboardResult, error) {
	if s.err != nil {
		return user.OnboardResult{}, s.err
	}
	for _, p := range s.pending {
		if p.ID == inviteID {
			s.accepted = append(s.accepted, userID.String()+"|"+email+"|"+inviteID.String())
			return s.result, nil
		}
	}
	return user.OnboardResult{}, &user.NotInvitedError{Email: email}
}

func signupInvitesMux(t *testing.T, f *handlerFixture, invites *stubSignupInvites) (*http.ServeMux, session.Principal) {
	t.Helper()
	f.Cfg.Mode = config.ModeCloud
	u, err := f.Users.Create(context.Background(), user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)
	mux := http.NewServeMux()
	handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects, invites).Register(mux)
	return mux, session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}
}

func TestSignupComplete_ListsPendingInvites(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inviteID := uuid.New()
	mux, p := signupInvitesMux(t, f, &stubSignupInvites{pending: []user.PendingInvite{{ID: inviteID, OrgName: "Acme Corp", Role: "admin"}}})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", p))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "Acme Corp")
	require.Contains(t, body, `name="invite_id" value="`+inviteID.String()+`"`)
	acceptAt, nameAt := strings.Index(body, `name="invite_id"`), strings.Index(body, `name="workspace_name"`)
	require.Less(t, acceptAt, nameAt, "the invite's Accept comes before creating a new workspace")
}

func TestSignupComplete_NoInvitesShowsOnlyTheWorkspaceForm(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, p := signupInvitesMux(t, f, &stubSignupInvites{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", p))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), `name="invite_id"`)
	require.Contains(t, rec.Body.String(), `name="workspace_name"`)
}

func TestSignupComplete_AcceptInviteJoinsItsOrg(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inviteID, orgID := uuid.New(), uuid.New()
	invites := &stubSignupInvites{
		pending: []user.PendingInvite{{ID: inviteID, OrgName: "Acme Corp", Role: "member"}},
		result:  user.OnboardResult{OrgID: orgID},
	}
	mux, p := signupInvitesMux(t, f, invites)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", "invite_id="+inviteID.String(), p))
	require.Equal(t, http.StatusSeeOther, rec.Code, "body=%s", rec.Body.String())
	require.Equal(t, "/", rec.Header().Get("Location"))
	require.Equal(t, []string{p.UserID.String() + "|alice@example.com|" + inviteID.String()}, invites.accepted,
		"the invite is accepted for the signed-in email, never one the form names")
	orgs, err := f.Orgs.List(context.Background(), p.UserID)
	require.NoError(t, err)
	require.Empty(t, orgs, "accepting an invite must not also create a workspace")
}

func TestSignupComplete_AcceptUnknownInviteRerenders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, p := signupInvitesMux(t, f, &stubSignupInvites{})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", "invite_id="+uuid.NewString(), p))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	require.Contains(t, rec.Body.String(), "signup.error.invite_unavailable")
}

func TestSignupComplete_AcceptAtLimitShowsTheReason(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	inviteID := uuid.New()
	invites := &stubSignupInvites{
		pending: []user.PendingInvite{{ID: inviteID, OrgName: "Acme Corp", Role: "member"}},
		err:     &limits.ReachedError{Key: limits.UserOrgsJoined, Max: 5, Name: "Acme Corp"},
	}
	mux, p := signupInvitesMux(t, f, invites)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", "invite_id="+inviteID.String(), p))
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Contains(t, rec.Body.String(), "You&#39;re already in 5 organizations, the most allowed. Leave one to join Acme Corp.")
}
