package ratelimit

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
)

type attemptKey struct{}

type attempt struct {
	once   sync.Once
	refund func()
	spent  atomic.Bool

	mu  sync.Mutex
	org func(context.Context, uuid.UUID) error
}

// WithAttempt carries the refund for a credential charged at the edge, so the authenticator can give it back once the credential is good.
func WithAttempt(ctx context.Context, refund func()) context.Context {
	return context.WithValue(ctx, attemptKey{}, &attempt{refund: refund})
}

// RefundAttempt gives back the edge charge on ctx, at most once; it does nothing when ctx carries none or is already done. SECURITY: a client that hangs up mid-authentication keeps its charge, since the credential check may still be running for it.
func RefundAttempt(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if a, ok := ctx.Value(attemptKey{}).(*attempt); ok {
		a.once.Do(a.refund)
	}
}

// FirstSpend reports whether this is the first post-authentication spend of the request on ctx; ctx without an edge charge always spends.
func FirstSpend(ctx context.Context) bool {
	a, ok := ctx.Value(attemptKey{}).(*attempt)
	if !ok {
		return true
	}
	return a.spent.CompareAndSwap(false, true)
}

// DeferOrgCharge holds charge until the request binds an org, and the edge refund with it; it reports false when ctx carries no edge charge.
func DeferOrgCharge(ctx context.Context, charge func(context.Context, uuid.UUID) error) bool {
	a, ok := ctx.Value(attemptKey{}).(*attempt)
	if !ok {
		return false
	}
	a.mu.Lock()
	a.org = charge
	a.mu.Unlock()
	return true
}

// ChargeOrg runs the deferred org charge on ctx for the first org the request binds, then gives back the edge charge; a refused charge keeps it.
func ChargeOrg(ctx context.Context, orgID uuid.UUID) error {
	a, ok := ctx.Value(attemptKey{}).(*attempt)
	if !ok {
		return nil
	}
	a.mu.Lock()
	charge := a.org
	a.org = nil
	a.mu.Unlock()
	if charge == nil {
		return nil
	}
	if err := charge(ctx, orgID); err != nil {
		return err
	}
	RefundAttempt(ctx)
	return nil
}

// SettleAttempt gives back the edge charge of a request that held an org charge but bound no org; the edge calls it once the handler returns.
func SettleAttempt(ctx context.Context) {
	a, ok := ctx.Value(attemptKey{}).(*attempt)
	if !ok {
		return
	}
	a.mu.Lock()
	pending := a.org != nil
	a.org = nil
	a.mu.Unlock()
	if pending {
		RefundAttempt(ctx)
	}
}
