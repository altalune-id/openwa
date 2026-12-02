package boot_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/user"
)

// SECURITY: each write the owner can be asked about later lands in the org's audit log, in the same transaction as the write.
func TestAudit_RecordsEveryAuditedWrite(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	ctx := session.PrincipalInto(f.orgCtx, session.Principal{UserID: f.ownerID, Email: tokenEmail, ActiveOrgID: f.orgID})
	projCtx := tenant.WithProject(ctx, uuid.MustParse(f.projectID))

	k, _, err := f.srv.APIKeys.MintOrg(ctx, "audited", []string{authn.ScopeDevicesRead}, apikey.ProjectGrant{All: true}, soon())
	require.NoError(t, err)
	require.NoError(t, f.srv.APIKeys.Revoke(ctx, k.ID))

	inv, err := f.srv.Invites.Send(ctx, invite.SendRequest{Email: "audit-invitee@example.com", Role: invite.RoleMember})
	require.NoError(t, err)
	require.NoError(t, f.srv.Invites.Revoke(ctx, inv.ID))

	_, err = f.srv.Orgs.Rename(ctx, f.orgID, "Renamed Org")
	require.NoError(t, err)
	joiner, err := f.srv.Users.Create(ctx, user.CreateRequest{Email: "audit-joiner@example.com", Name: "Joiner", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(ctx, f.orgID, joiner.ID, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.srv.Orgs.RemoveMember(ctx, f.orgID, joiner.ID))

	ep, _, err := f.srv.Webhooks.Create(projCtx, "https://example.com/hook", "audit", []events.Type{events.MessageReceived}, "")
	require.NoError(t, err)
	_, err = f.srv.Webhooks.Rotate(projCtx, ep.ID)
	require.NoError(t, err)
	require.NoError(t, f.srv.Webhooks.Delete(projCtx, ep.ID))

	entries, err := f.srv.Audit.List(ctx, audit.Filter{Limit: 100})
	require.NoError(t, err)
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Action] = true
		require.Equal(t, f.orgID, e.OrgID)
	}
	for _, want := range []string{
		"apikey.created", "apikey.revoked", "invite.sent", "invite.revoked", "org.renamed",
		"member.added", "member.removed", "webhook.created", "webhook.secret_rotated", "webhook.deleted",
	} {
		require.True(t, got[want], "audit log misses %s; got %v", want, got)
	}
}

// SECURITY: an invite accepted at onboarding names the person who joined, not the system, though no session exists yet.
func TestAudit_OnboardingInviteAcceptNamesTheJoiner(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	ctx := session.PrincipalInto(f.orgCtx, session.Principal{UserID: f.ownerID, Email: tokenEmail, ActiveOrgID: f.orgID})
	_, err := f.srv.Invites.Send(ctx, invite.SendRequest{Email: "onboard-joiner@example.com", Role: invite.RoleMember})
	require.NoError(t, err)
	joiner, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "onboard-joiner@example.com", Name: "Joiner", Source: user.SourceOIDC})
	require.NoError(t, err)

	_, err = f.srv.Onboard.Onboard(t.Context(), joiner.ID, joiner.Email)
	require.NoError(t, err)

	entries, err := f.srv.Audit.List(ctx, audit.Filter{Limit: 100})
	require.NoError(t, err)
	var joined *audit.Entry
	for i := range entries {
		if entries[i].Action == "member.joined" {
			joined = &entries[i]
		}
	}
	require.NotNil(t, joined, "onboarding with a pending invite records member.joined")
	require.Equal(t, audit.ActorUser, joined.ActorKind)
	require.Equal(t, joiner.ID, joined.ActorID)
}
