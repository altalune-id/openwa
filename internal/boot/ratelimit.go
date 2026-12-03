package boot

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/dataplane"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/web"
	webmw "altalune.id/openwa/internal/web/middleware"
)

func principalRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-principal", Rate: 600, Per: time.Minute, Burst: 120}
}

func orgRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-org", Rate: 3000, Per: time.Minute, Burst: 600}
}

func newThrottle(cfg *config.Config, k *platform.Kernel) *ratelimit.Throttle {
	if !cfg.RateLimit.Enabled {
		return ratelimit.NewThrottle(ratelimit.Disabled(), k.Log)
	}
	if k.RateLimit == nil {
		return nil
	}
	return ratelimit.NewThrottle(k.RateLimit, k.Log)
}

func throttledAuthn(next authn.Authenticator, throttle *ratelimit.Throttle) authn.Authenticator {
	return authn.Throttled{Next: next, Throttle: throttle, Principal: principalRule(), Org: orgRule()}
}

// NOTE: every credentialed request is charged before authentication and refunded on success, so the burst also bounds how many requests one IP may have mid-authentication at once.
func authFailRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "auth-fail-ip", Rate: 20, Per: time.Minute, Burst: 60}
}

func publicReadRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "public-read-ip", Rate: 60, Per: time.Minute, Burst: 30}
}

type credentialJanitor struct{ *memory.Store }

func (c credentialJanitor) Name() string { return "ratelimit.credential-janitor" }

// SECURITY: forged tokens from one IP stop here before the issuer's introspection budget, which every tenant shares.
func credentialGate(cfg *config.Config, kernel *platform.Kernel, code string, anonymous ratelimit.Rule) web.Middleware {
	if !cfg.RateLimit.Enabled || kernel.CredentialLimit == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return webmw.CredentialGate{
		Limiter:   kernel.CredentialLimit,
		Rule:      authFailRule(),
		Anonymous: anonymous,
		Header:    cfg.HTTP.ClientIPHeader,
		Hops:      cfg.HTTP.TrustedProxyHops,
		Code:      code,
		Log:       kernel.Log,
	}.Wrap
}

type dataplaneThrottle struct {
	next  dataplane.Authorizer
	spend authn.Throttled
}

// SECURITY: a person with no active org is charged the org the request names; a refused spend keeps the edge charge.
func (d dataplaneThrottle) after(ctx context.Context, orgID uuid.UUID, p session.Principal, err error) (session.Principal, error) {
	if err != nil {
		return p, err
	}
	if !ratelimit.FirstSpend(ctx) {
		if orgID == uuid.Nil {
			return p, nil
		}
		if err := ratelimit.ChargeOrg(ctx, orgID); err != nil {
			return session.Principal{}, err
		}
		return p, nil
	}
	charged := p
	if charged.ActiveOrgID == uuid.Nil {
		charged.ActiveOrgID = orgID
	}
	if err := d.spend.Admit(ctx, charged); err != nil {
		return session.Principal{}, err
	}
	return p, nil
}

func (d dataplaneThrottle) Authenticate(ctx context.Context, raw string) (session.Principal, error) {
	p, err := d.next.Authenticate(ctx, raw)
	return d.after(ctx, uuid.Nil, p, err)
}

func (d dataplaneThrottle) Authorize(ctx context.Context, raw, scope string, orgID, projectID, resourceID uuid.UUID) (session.Principal, error) {
	p, err := d.next.Authorize(ctx, raw, scope, orgID, projectID, resourceID)
	return d.after(ctx, orgID, p, err)
}

func (d dataplaneThrottle) AuthorizeProject(ctx context.Context, raw, scope string, orgID, projectID uuid.UUID) (session.Principal, error) {
	p, err := d.next.AuthorizeProject(ctx, raw, scope, orgID, projectID)
	return d.after(ctx, orgID, p, err)
}

func (d dataplaneThrottle) AuthorizeScope(ctx context.Context, raw, scope string, orgID, projectID uuid.UUID) (session.Principal, error) {
	p, err := d.next.AuthorizeScope(ctx, raw, scope, orgID, projectID)
	return d.after(ctx, orgID, p, err)
}

func throttledDataplane(next dataplane.Authorizer, throttle *ratelimit.Throttle) dataplane.Authorizer {
	return dataplaneThrottle{next: next, spend: authn.Throttled{Throttle: throttle, Principal: principalRule(), Org: orgRule()}}
}
