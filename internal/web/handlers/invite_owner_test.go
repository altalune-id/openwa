package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/web/handlers"
)

type inviteMembers struct{ orgs *org.Service }

func (m inviteMembers) MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*invite.MembershipRef, error) {
	mem, err := m.orgs.MembershipOf(ctx, orgID, userID)
	if err != nil {
		return nil, err
	}
	return &invite.MembershipRef{OrgID: mem.OrgID, UserID: mem.UserID, Role: invite.Role(mem.Role)}, nil
}

func inviteMux(t *testing.T, f *handlerFixture) (*http.ServeMux, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	ownerID, adminID := uuid.New(), uuid.New()
	o, err := f.Orgs.Create(ctx, org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: ownerID})
	require.NoError(t, err)
	_, err = f.Orgs.AddMember(tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: ownerID}), o.ID, adminID, org.RoleAdmin)
	require.NoError(t, err)

	send := invite.NewSendWorkflow(f.InvStore, inviteMembers{orgs: f.Orgs}, nopMailer{}, "http://localhost", discardLogger(), passthroughUnexpected())
	invites := invite.NewService(f.InvStore, send, nil, true, discardLogger(), passthroughUnexpected())
	f.Deps.Caps.InvitesEnabled = true
	mux := http.NewServeMux()
	handlers.NewInviteHandler(f.Deps, f.Orgs, invites).Register(mux)
	return mux, ownerID, adminID
}

func TestInvitePost_AdminOwnerInvite_Forbidden(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, _, adminID := inviteMux(t, f)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/orgs/acme/invites", "email=b@c.co&role=owner", session.Principal{UserID: adminID}))
	require.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	require.Zero(t, f.InvStore.Len(), "a refused owner invite must not be stored")
}

func TestInvitePost_OwnerOwnerInvite_Sent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, ownerID, _ := inviteMux(t, f)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/orgs/acme/invites", "email=b@c.co&role=owner", session.Principal{UserID: ownerID}))
	require.Equal(t, http.StatusSeeOther, rec.Code, "body=%s", rec.Body.String())
	require.Equal(t, 1, f.InvStore.Len())
}

func TestInvitesPage_AdminSeesNoOwnerOption(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, _, adminID := inviteMux(t, f)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/orgs/acme/invites", "", session.Principal{UserID: adminID}))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `<option value="admin">`)
	require.NotContains(t, rec.Body.String(), `<option value="owner">`)
}

func TestInvitesPage_OwnerSeesOwnerOption(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, ownerID, _ := inviteMux(t, f)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/orgs/acme/invites", "", session.Principal{UserID: ownerID}))
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `<option value="owner">`)
}
