package authn

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
)

// Throttled spends a per-principal and a per-org rate-limit bucket after Next authenticates, so one key, person or tenant cannot crowd out the rest.
type Throttled struct {
	Next      Authenticator
	Throttle  *ratelimit.Throttle
	Principal ratelimit.Rule
	Org       ratelimit.Rule
}

// Authenticate implements Authenticator.
func (t Throttled) Authenticate(ctx context.Context, raw string) (session.Principal, error) {
	p, err := t.Next.Authenticate(ctx, raw)
	if err != nil {
		return p, err
	}
	if err := t.Admit(ctx, p); err != nil {
		return session.Principal{}, err
	}
	return p, nil
}

// Admit spends p's buckets and gives back the edge charge; a person with no active org is charged the org bucket when the request binds one. SECURITY: a refused spend keeps the edge charge.
func (t Throttled) Admit(ctx context.Context, p session.Principal) error {
	if err := t.Spend(ctx, p); err != nil {
		return err
	}
	if p.ActiveOrgID == uuid.Nil && ratelimit.DeferOrgCharge(ctx, t.chargeOrg) {
		return nil
	}
	ratelimit.RefundAttempt(ctx)
	return nil
}

func (t Throttled) chargeOrg(ctx context.Context, orgID uuid.UUID) error {
	return t.Throttle.Spend(ctx, t.Org, "org:"+orgID.String())
}

// Spend charges p's principal bucket and, when p names an org, the org's bucket.
func (t Throttled) Spend(ctx context.Context, p session.Principal) error {
	subject := "user:" + p.UserID.String()
	if p.KeyID != uuid.Nil {
		subject = "key:" + p.KeyID.String()
	}
	if err := t.Throttle.Spend(ctx, t.Principal, subject); err != nil {
		return err
	}
	if p.ActiveOrgID == uuid.Nil {
		return nil
	}
	return t.Throttle.Spend(ctx, t.Org, "org:"+p.ActiveOrgID.String())
}
