package apikey_test

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/ratelimit"
)

func (f *personalFixture) mintOrgKey(t *testing.T, scopes []string) string {
	t.Helper()
	_, plaintext, err := f.svc.MintOrg(f.ctx(t, f.admin), "ci", scopes, apikey.ProjectGrant{All: true}, in(time.Hour))
	require.NoError(t, err)
	return plaintext
}

// SECURITY: an org key acts for its creator, so it stops when the creator leaves the org.
func TestAuthenticate_OrgKeyRefusedAfterCreatorRemoved(t *testing.T) {
	f := newPersonalFixture(t)
	plaintext := f.mintOrgKey(t, []string{authn.ScopeDevicesRead})
	auth := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members)
	_, err := auth.Authenticate(t.Context(), plaintext)
	require.NoError(t, err)

	f.members.Remove(f.orgID, f.admin)
	_, err = auth.Authenticate(t.Context(), plaintext)
	require.True(t, authn.IsUnauthorizedError(err), "a departed creator's org key must be refused, got %v", err)
}

// SECURITY: an org or project key works only while its creator manages the org, whatever its scopes, so a removed admin re-invited as a member revives nothing.
func TestAuthenticate_OrgAndProjectKeysNeedAManagerCreator(t *testing.T) {
	f := newPersonalFixture(t)
	wide := f.mintOrgKey(t, []string{authn.ScopeMembersRead})
	narrow := f.mintOrgKey(t, []string{authn.ScopeDevicesRead})
	projectKey, projectPlain, err := apikey.Scheme{}.Mint(f.orgID, uuid.New(), "ci", []string{authn.ScopeDevicesRead}, nil, in(time.Hour), time.Now().UTC())
	require.NoError(t, err)
	projectKey.CreatedBy = f.admin
	f.store.Seed(projectKey)
	var logs bytes.Buffer
	auth := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members, apikey.WithRefusalLog(slog.New(slog.NewTextHandler(&logs, nil))))
	keys := map[string]string{"wide org key": wide, "narrow org key": narrow, "project key": projectPlain}
	for name, k := range keys {
		_, err := auth.Authenticate(t.Context(), k)
		require.NoError(t, err, "%s works while its creator manages the org", name)
	}

	f.members.SeatMember(f.orgID, f.admin)
	for name, k := range keys {
		_, err := auth.Authenticate(t.Context(), k)
		require.True(t, authn.IsUnauthorizedError(err), "%s: a demoted creator's key must be refused, got %v", name, err)
	}
	require.Contains(t, logs.String(), "key_id="+projectKey.ID.String())
	require.Contains(t, logs.String(), "org_id="+f.orgID.String())
	require.Contains(t, logs.String(), "reason=")

	f.members.Remove(f.orgID, f.admin)
	f.members.SeatMember(f.orgID, f.admin)
	_, err = auth.Authenticate(t.Context(), projectPlain)
	require.True(t, authn.IsUnauthorizedError(err), "a removed admin re-invited as a member revives no project key, got %v", err)

	f.members.SeatManager(f.orgID, f.admin)
	before := f.members.Lookups()
	_, err = auth.Authenticate(t.Context(), projectPlain)
	require.NoError(t, err)
	require.Equal(t, 1, f.members.Lookups()-before, "one membership lookup per request")
}

// SECURITY: a personal token keeps the member rule: an org-level scope needs a manager, anything else a member.
func TestAuthenticate_PersonalTokenKeepsTheMemberRule(t *testing.T) {
	f := newPersonalFixture(t)
	_, personal := f.mint(t, f.alice, apikey.ProjectGrant{All: true})
	auth := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members)
	f.members.SeatMember(f.orgID, f.alice)
	_, err := auth.Authenticate(t.Context(), personal)
	require.NoError(t, err, "a member's personal token works")

	_, wide, err := f.svc.MintPersonal(f.ctx(t, f.admin), "ops", []string{authn.ScopeMembersRead}, apikey.ProjectGrant{All: true}, in(time.Hour))
	require.NoError(t, err)
	f.members.SeatMember(f.orgID, f.admin)
	_, err = auth.Authenticate(t.Context(), wide)
	require.True(t, authn.IsUnauthorizedError(err), "an org-level scope needs a manager behind it, got %v", err)

	f.members.Remove(f.orgID, f.alice)
	_, err = auth.Authenticate(t.Context(), personal)
	require.True(t, authn.IsUnauthorizedError(err), "a departed member's personal token stops, got %v", err)
}

func TestMintKey_WiderThanCreator_APK015(t *testing.T) {
	f := newPersonalFixture(t)
	_, _, err := f.svc.MintPersonal(f.ctx(t, f.alice), "laptop", []string{authn.ScopeMembersRead}, apikey.ProjectGrant{All: true}, in(time.Hour))
	require.True(t, apikey.IsWiderThanCreatorError(err), "got %T: %v", err, err)
}

// NOTE: owner decision 4: a key minted before keys carried a creator keeps its scopes minus the org-level ones.
func TestAuthenticate_CreatorlessKeyLosesOrgLevelScopes(t *testing.T) {
	f := newPersonalFixture(t)
	k, plaintext, err := apikey.Scheme{}.MintOrg(f.orgID, "legacy", []string{authn.ScopeMembersRead, authn.ScopeDevicesRead}, apikey.ProjectGrant{All: true}, nil, time.Now().UTC())
	require.NoError(t, err)
	require.Equal(t, uuid.Nil, k.CreatedBy)
	f.store.Seed(k)

	p, err := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members).Authenticate(t.Context(), plaintext)
	require.NoError(t, err)
	require.Equal(t, []string{authn.ScopeDevicesRead}, p.Scopes)
}

// SECURITY: a key acts for its creator, so suspending the creator stops every key they made, read in the same single lookup as the role.
func TestAuthenticate_KeyRefusedWhileCreatorSuspended(t *testing.T) {
	f := newPersonalFixture(t)
	orgKey := f.mintOrgKey(t, []string{authn.ScopeDevicesRead})
	_, personal := f.mint(t, f.alice, apikey.ProjectGrant{All: true})
	auth := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members)
	for _, k := range []string{orgKey, personal} {
		_, err := auth.Authenticate(t.Context(), k)
		require.NoError(t, err)
	}
	f.members.Suspend(f.admin)
	f.members.Suspend(f.alice)
	for _, k := range []string{orgKey, personal} {
		before := f.members.Lookups()
		_, err := auth.Authenticate(t.Context(), k)
		require.True(t, authn.IsUnauthorizedError(err), "a suspended creator's key must be refused, got %v", err)
		require.Equal(t, 1, f.members.Lookups()-before, "one lookup reads role and suspension together")
	}
}

// SECURITY: a suspended creator's key is not a forged credential, so its masked 401 gives back the per-IP charge; a shared egress IP is not throttled for a suspended tenant's retries.
func TestAuthenticate_SuspendedCreatorKeepsTheIPBudget(t *testing.T) {
	f := newPersonalFixture(t)
	orgKey := f.mintOrgKey(t, []string{authn.ScopeDevicesRead})
	auth := apikey.NewAuthenticator(f.store, nil, apikey.Scheme{}, f.members)
	f.members.Suspend(f.admin)
	refunded := 0
	_, err := auth.Authenticate(ratelimit.WithAttempt(t.Context(), func() { refunded++ }), orgKey)
	require.True(t, authn.IsUnauthorizedError(err))
	require.Equal(t, 1, refunded)

	_, err = auth.Authenticate(ratelimit.WithAttempt(t.Context(), func() { refunded++ }), orgKey+"x")
	require.True(t, authn.IsUnauthorizedError(err))
	require.Equal(t, 1, refunded, "an unknown key keeps its charge")

	departed := newPersonalFixture(t)
	key := departed.mintOrgKey(t, []string{authn.ScopeDevicesRead})
	departed.members.Remove(departed.orgID, departed.admin)
	_, err = apikey.NewAuthenticator(departed.store, nil, apikey.Scheme{}, departed.members).Authenticate(ratelimit.WithAttempt(t.Context(), func() { refunded++ }), key)
	require.True(t, authn.IsUnauthorizedError(err))
	require.Equal(t, 1, refunded, "only a suspension gives the charge back")
}
