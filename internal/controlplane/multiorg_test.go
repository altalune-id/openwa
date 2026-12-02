package controlplane_test

import (
	"context"
	"net/http"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apikeyv1 "altalune.id/openwa/gen/go/apikey/v1"
	orgv1 "altalune.id/openwa/gen/go/org/v1"
	"altalune.id/openwa/gen/go/org/v1/orgv1connect"
	projectv1 "altalune.id/openwa/gen/go/project/v1"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/project"
)

type multiOrgFixture struct {
	h          *harness
	userID     uuid.UUID
	alphaID    uuid.UUID
	alpha      *project.Project
	beta       *project.Project
	gamma      *project.Project
	foreignOrg string
}

func newMultiOrgFixture(t *testing.T, activeAlpha bool) *multiOrgFixture {
	t.Helper()
	userID := uuid.New()
	p := session.Principal{Source: session.SourceToken, UserID: userID, Email: "a@b"}
	alpha, beta, foreign := mustOrg(t, "alpha", userID), mustOrg(t, "beta", userID), mustOrg(t, "gamma", uuid.New())
	if activeAlpha {
		p.ActiveOrgID = alpha.ID
	}
	h := newHarness(t, p)
	for _, o := range []*org.Org{alpha, beta, foreign} {
		h.saveOrgWithOwner(t, o)
	}
	return &multiOrgFixture{
		h: h, userID: userID, alphaID: alpha.ID, foreignOrg: foreign.Slug,
		alpha: h.saveProject(t, alpha.ID, "home"),
		beta:  h.saveProject(t, beta.ID, "books"),
		gamma: h.saveProject(t, foreign.ID, "vault"),
	}
}

func mustOrg(t *testing.T, slug string, ownerID uuid.UUID) *org.Org {
	t.Helper()
	o, err := org.NewOrg(slug, slug+" Org", ownerID)
	require.NoError(t, err)
	return o
}

func (h *harness) saveOrgWithOwner(t *testing.T, o *org.Org) {
	t.Helper()
	require.NoError(t, h.orgs.Save(context.Background(), o))
	m, err := org.NewMembership(o.ID, o.OwnerID, org.RoleOwner)
	require.NoError(t, err)
	require.NoError(t, h.orgs.SaveMembership(context.Background(), m))
}

func (h *harness) saveProject(t *testing.T, orgID uuid.UUID, slug string) *project.Project {
	t.Helper()
	p, err := project.New(orgID, slug, slug)
	require.NoError(t, err)
	require.NoError(t, h.projs.Save(context.Background(), p))
	return p
}

func (h *harness) memberClient() orgv1connect.MemberServiceClient {
	return orgv1connect.NewMemberServiceClient(http.DefaultClient, h.server.URL+"/api")
}

func withBearerReq[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	withBearer(req.Header())
	return req
}

func assertOrgChoiceRequired(t *testing.T, err error) {
	t.Helper()
	require.Equal(t, connect.CodeFailedPrecondition, connectCode(err), "err: %v", err)
	d := appErrorDetail(t, err)
	require.Equal(t, apperror.CodeOrgChoiceRequired, d.GetCode())
	require.Equal(t, "alpha,beta", d.GetMeta()["orgs"])
}

func TestScopeToProject_MultiOrgPersonResolvesByProject(t *testing.T) {
	for name, active := range map[string]bool{"no active org": false, "active org set": true} {
		t.Run(name, func(t *testing.T) {
			f := newMultiOrgFixture(t, active)
			_, err := f.h.apikeyClient().List(context.Background(), withBearerReq(&apikeyv1.ListRequest{ProjectId: f.beta.ID.String()}))
			require.NoError(t, err, "a person in two orgs resolves the project's org from their memberships")
		})
	}
}

func TestScopeToProject_KeyStaysInOwnOrg(t *testing.T) {
	f := newMultiOrgFixture(t, false)
	key := f.h.mintKey(f.alphaID, uuid.Nil, []string{authn.ScopeAPIKeysRead}, nil)
	req := connect.NewRequest(&apikeyv1.ListRequest{ProjectId: f.beta.ID.String()})
	withKey(key)(req.Header())
	_, err := f.h.apikeyClient().List(context.Background(), req)
	require.Equal(t, connect.CodeNotFound, connectCode(err), "a key must never resolve a project outside its own org: %v", err)
}

// SECURITY: a project in an org the person does not belong to reads as absent, with or without an active org.
func TestScopeToProject_RefusesNonMemberOrg(t *testing.T) {
	for name, active := range map[string]bool{"no active org": false, "active org set": true} {
		t.Run(name, func(t *testing.T) {
			f := newMultiOrgFixture(t, active)
			_, err := f.h.apikeyClient().List(context.Background(), withBearerReq(&apikeyv1.ListRequest{ProjectId: f.gamma.ID.String()}))
			require.Equal(t, connect.CodeNotFound, connectCode(err), "err: %v", err)
		})
	}
}

func TestListProjects_TokenInTwoOrgs(t *testing.T) {
	f := newMultiOrgFixture(t, false)
	c := f.h.projectClient()

	_, err := c.ListProjects(context.Background(), withBearerReq(&projectv1.ListProjectsRequest{}))
	assertOrgChoiceRequired(t, err)

	resp, err := c.ListProjects(context.Background(), withBearerReq(&projectv1.ListProjectsRequest{Org: "beta"}))
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetProjects(), 1)
	require.Equal(t, f.beta.ID.String(), resp.Msg.GetProjects()[0].GetId())

	resp, err = c.ListProjects(context.Background(), withBearerReq(&projectv1.ListProjectsRequest{Org: f.alphaID.String()}))
	require.NoError(t, err, "org also takes an id")
	require.Len(t, resp.Msg.GetProjects(), 1)
	require.Equal(t, f.alpha.ID.String(), resp.Msg.GetProjects()[0].GetId())

	_, err = c.ListProjects(context.Background(), withBearerReq(&projectv1.ListProjectsRequest{Org: f.foreignOrg}))
	require.Equal(t, connect.CodeNotFound, connectCode(err), "a non-member org must read as not found: %v", err)
}

func TestListMembers_TokenInTwoOrgs(t *testing.T) {
	f := newMultiOrgFixture(t, false)
	c := f.h.memberClient()

	_, err := c.ListMembers(context.Background(), withBearerReq(&orgv1.ListMembersRequest{}))
	assertOrgChoiceRequired(t, err)

	resp, err := c.ListMembers(context.Background(), withBearerReq(&orgv1.ListMembersRequest{Org: "alpha"}))
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetMembers(), 1)
	require.Equal(t, f.userID.String(), resp.Msg.GetMembers()[0].GetUserId())

	_, err = c.ListMembers(context.Background(), withBearerReq(&orgv1.ListMembersRequest{Org: f.foreignOrg}))
	require.Equal(t, connect.CodeNotFound, connectCode(err), "a non-member org must read as not found: %v", err)
}

func TestListProjects_KeyIgnoresAnotherOrg(t *testing.T) {
	f := newMultiOrgFixture(t, false)
	key := f.h.mintKey(f.alphaID, uuid.Nil, []string{authn.ScopeProjectsRead}, nil)
	req := connect.NewRequest(&projectv1.ListProjectsRequest{Org: "beta"})
	withKey(key)(req.Header())
	_, err := f.h.projectClient().ListProjects(context.Background(), req)
	require.Equal(t, connect.CodeNotFound, connectCode(err), "a key must never list another org: %v", err)
}
