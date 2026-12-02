package ratelimit

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

// Throttle spends rate-limit budget and logs every refusal; a nil Throttle spends nothing.
type Throttle struct {
	lim Limiter
	log *slog.Logger
}

// NewThrottle wraps lim, logging refusals to log.
func NewThrottle(lim Limiter, log *slog.Logger) *Throttle {
	if log == nil {
		log = slog.Default()
	}
	return &Throttle{lim: lim, log: log}
}

// Spend counts one call of r for subject and returns *LimitedError once the budget is gone.
func (t *Throttle) Spend(ctx context.Context, r Rule, subject string) error {
	if t == nil {
		return nil
	}
	res, err := t.lim.Allow(ctx, Key(r, subject), r)
	if err != nil {
		return err
	}
	if res.Allowed {
		return nil
	}
	t.log.WarnContext(ctx, "ratelimit: refused", "rule", r.Name, "subject", subject, "retry_after", res.RetryAfter.String())
	return &LimitedError{Rule: r.Name, RetryAfter: res.RetryAfter}
}

// PrincipalSubject names who is calling: the API key, else the signed-in person, else the tenant's user.
func PrincipalSubject(ctx context.Context) string {
	p := session.PrincipalFrom(ctx)
	switch {
	case p.KeyID != uuid.Nil:
		return "key:" + p.KeyID.String()
	case p.UserID != uuid.Nil:
		return "user:" + p.UserID.String()
	}
	if tc, err := tenant.From(ctx); err == nil && tc.UserID != uuid.Nil {
		return "user:" + tc.UserID.String()
	}
	return "anonymous"
}
