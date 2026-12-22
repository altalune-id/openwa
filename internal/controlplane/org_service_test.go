package controlplane_test

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orgv1 "altalune.id/openwa/gen/go/org/v1"
	"altalune.id/openwa/gen/go/org/v1/orgv1connect"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
)

func TestOrgService_ListOrgs(t *testing.T) {
	userID := uuid.New()
	h := newHarness(t, session.Principal{Source: session.SourceToken, UserID: userID, Email: "a@b"})
	zeta, alpha := mustOrg(t, "zeta", userID), mustOrg(t, "alpha", uuid.New())
	foreign := mustOrg(t, "foreign", uuid.New())
	for _, o := range []*org.Org{zeta, alpha, foreign} {
		h.saveOrgWithOwner(t, o)
	}
	m, err := org.NewMembership(alpha.ID, userID, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, h.orgs.SaveMembership(context.Background(), m))
	c := orgv1connect.NewOrgServiceClient(http.DefaultClient, h.server.URL+"/api")

	resp, err := c.ListOrgs(context.Background(), withBearerReq(&orgv1.ListOrgsRequest{}))
	require.NoError(t, err)
	got := resp.Msg.GetOrgs()
	require.Len(t, got, 2)
	require.Equal(t, "alpha", got[0].GetSlug())
	require.False(t, got[0].GetManager(), "a plain member is not a manager")
	require.Equal(t, alpha.ID.String(), got[0].GetId())
	require.Equal(t, "zeta", got[1].GetSlug())
	require.True(t, got[1].GetManager())

	key := h.mintKey(zeta.ID, uuid.Nil, []string{authn.ScopeProjectsRead}, nil)
	req := connect.NewRequest(&orgv1.ListOrgsRequest{})
	withKey(key)(req.Header())
	resp, err = c.ListOrgs(context.Background(), req)
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetOrgs(), 1, "a key sees only its own org")
	require.Equal(t, "zeta", resp.Msg.GetOrgs()[0].GetSlug())
	require.False(t, resp.Msg.GetOrgs()[0].GetManager(), "a key is never a manager")
}
