package authn_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/session"
)

type fixedAuthn struct{ p session.Principal }

func (f fixedAuthn) Authenticate(context.Context, string) (session.Principal, error) { return f.p, nil }

func throttled(next authn.Authenticator, store *memory.Store) authn.Throttled {
	return authn.Throttled{
		Next:      next,
		Throttle:  ratelimit.NewThrottle(store, nil),
		Principal: ratelimit.Rule{Name: "principal", Rate: 2, Per: time.Minute, Burst: 2},
		Org:       ratelimit.Rule{Name: "org", Rate: 3, Per: time.Minute, Burst: 3},
	}
}

func TestThrottled_PrincipalBucketPerKeyOrUser(t *testing.T) {
	store := memory.New(0)
	org := uuid.New()
	key := throttled(fixedAuthn{session.Principal{KeyID: uuid.New(), ActiveOrgID: org}}, store)
	user := throttled(fixedAuthn{session.Principal{UserID: uuid.New()}}, store)
	for range 2 {
		_, err := key.Authenticate(t.Context(), "k")
		require.NoError(t, err)
	}
	_, err := key.Authenticate(t.Context(), "k")
	assert.True(t, ratelimit.IsLimitedError(err), "the key's own bucket ran out, got %v", err)
	_, err = user.Authenticate(t.Context(), "u")
	assert.NoError(t, err, "another principal has its own bucket")
}

func TestThrottled_OrgBucketSharedByItsPrincipals(t *testing.T) {
	store := memory.New(0)
	org := uuid.New()
	for range 3 {
		_, err := throttled(fixedAuthn{session.Principal{KeyID: uuid.New(), ActiveOrgID: org}}, store).Authenticate(t.Context(), "k")
		require.NoError(t, err)
	}
	_, err := throttled(fixedAuthn{session.Principal{KeyID: uuid.New(), ActiveOrgID: org}}, store).Authenticate(t.Context(), "k")
	assert.True(t, ratelimit.IsLimitedError(err), "the org's bucket ran out across keys, got %v", err)
	_, err = throttled(fixedAuthn{session.Principal{KeyID: uuid.New(), ActiveOrgID: uuid.New()}}, store).Authenticate(t.Context(), "k")
	assert.NoError(t, err, "another org is untouched")
}

func TestRefusedError_NilCauseDoesNotPanic(t *testing.T) {
	assert.Equal(t, "authn: refused", (&authn.RefusedError{}).Error())
}

type failingAuthn struct{}

func (failingAuthn) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, &authn.UnauthorizedError{}
}

// SECURITY: only a good credential gives back the edge charge, whatever status the transport answers a bad one with.
func TestThrottled_RefundsTheEdgeChargeOnlyOnSuccess(t *testing.T) {
	store := memory.New(0)
	refunded := 0
	ctx := ratelimit.WithAttempt(t.Context(), func() { refunded++ })
	_, err := throttled(fixedAuthn{session.Principal{KeyID: uuid.New(), ActiveOrgID: uuid.New()}}, store).Authenticate(ctx, "k")
	require.NoError(t, err)
	assert.Equal(t, 1, refunded)

	ctx = ratelimit.WithAttempt(t.Context(), func() { refunded++ })
	_, err = throttled(failingAuthn{}, store).Authenticate(ctx, "k")
	require.Error(t, err)
	assert.Equal(t, 1, refunded, "a refused credential keeps its charge")
}

type refusedAuthn struct{}

func (refusedAuthn) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, &authn.RefusedError{Cause: &authn.UnauthorizedError{}}
}

// SECURITY: an over-limit or suspended holder keeps the edge charge, so it runs out of IP budget before the issuer's introspection.
func TestThrottled_LimitedOrRefusedKeepsTheEdgeCharge(t *testing.T) {
	store := memory.New(0)
	key := session.Principal{KeyID: uuid.New(), ActiveOrgID: uuid.New()}
	th := throttled(fixedAuthn{key}, store)
	for range 2 {
		_, err := th.Authenticate(ratelimit.WithAttempt(t.Context(), func() {}), "k")
		require.NoError(t, err)
	}
	refunded := 0
	_, err := th.Authenticate(ratelimit.WithAttempt(t.Context(), func() { refunded++ }), "k")
	require.True(t, ratelimit.IsLimitedError(err))
	assert.Zero(t, refunded, "a rate-limited holder keeps its charge")

	_, err = throttled(refusedAuthn{}, store).Authenticate(ratelimit.WithAttempt(t.Context(), func() { refunded++ }), "k")
	require.True(t, authn.IsRefusedError(err))
	assert.Zero(t, refunded, "a suspended holder keeps its charge")
}

// SECURITY: a person in several orgs is charged the org bucket once the request binds an org, and refunded only after it.
func TestThrottled_PersonWithoutAnActiveOrgIsChargedOnBind(t *testing.T) {
	store := memory.New(0)
	person := session.Principal{UserID: uuid.New()}
	th := throttled(fixedAuthn{person}, store)
	th.Principal = ratelimit.Rule{Name: "principal", Rate: 100, Per: time.Minute, Burst: 100}
	org := uuid.New()

	for i := range 3 {
		refunded := 0
		ctx := ratelimit.WithAttempt(t.Context(), func() { refunded++ })
		_, err := th.Authenticate(ctx, "k")
		require.NoError(t, err)
		assert.Zero(t, refunded, "no refund before an org is bound")
		require.NoError(t, ratelimit.ChargeOrg(ctx, org), "call %d", i)
		require.NoError(t, ratelimit.ChargeOrg(ctx, uuid.New()), "only the first bound org is charged")
		assert.Equal(t, 1, refunded)
	}
	refunded := 0
	ctx := ratelimit.WithAttempt(t.Context(), func() { refunded++ })
	_, err := th.Authenticate(ctx, "k")
	require.NoError(t, err)
	require.True(t, ratelimit.IsLimitedError(ratelimit.ChargeOrg(ctx, org)), "the org's bucket is spent")
	ratelimit.SettleAttempt(ctx)
	assert.Zero(t, refunded, "a refused org charge keeps the edge charge")

	ctx = ratelimit.WithAttempt(t.Context(), func() { refunded++ })
	_, err = th.Authenticate(ctx, "k")
	require.NoError(t, err)
	ratelimit.SettleAttempt(ctx)
	assert.Equal(t, 1, refunded, "a request that binds no org is refunded when it ends")
}
