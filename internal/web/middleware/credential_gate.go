package middleware

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/web"
)

// CredentialGate charges every request that carries a credential one call per client IP before authentication runs, and the authenticator refunds it when the credential is good. SECURITY: failure is decided by authentication, not the status code, because gRPC and gRPC-Web answer a refused credential with HTTP 200.
type CredentialGate struct {
	Limiter ratelimit.Limiter
	Rule    ratelimit.Rule
	// Anonymous charges each request without a credential against the client IP; the zero Rule lets them through.
	Anonymous ratelimit.Rule
	Header    string
	Hops      int
	Code      string
	Log       *slog.Logger
}

// Wrap guards next; a nil Limiter passes every request through.
func (g CredentialGate) Wrap(next http.Handler) http.Handler {
	if g.Limiter == nil {
		return next
	}
	log := g.Log
	if log == nil {
		log = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rule := g.Rule
		anonymous := authn.CredentialFromHeader(r.Header) == ""
		if anonymous {
			if g.Anonymous.Name == "" {
				next.ServeHTTP(w, r)
				return
			}
			rule = g.Anonymous
		}
		ctx := r.Context()
		subject := ratelimit.IPSubject(web.ClientIP(r, g.Header, g.Hops))
		key := ratelimit.Key(rule, subject)
		res, err := g.Limiter.Allow(ctx, key, rule)
		if err != nil {
			log.ErrorContext(ctx, "ratelimit: credential gate", "rule", rule.Name, "err", err)
			next.ServeHTTP(w, r)
			return
		}
		if !res.Allowed {
			log.WarnContext(ctx, "ratelimit: refused", "rule", rule.Name, "subject", subject, "retry_after", res.RetryAfter.String())
			g.refuse(w, &ratelimit.LimitedError{Rule: rule.Name, RetryAfter: res.RetryAfter})
			return
		}
		if anonymous {
			next.ServeHTTP(w, r)
			return
		}
		refund := func() {
			if ctx.Err() != nil {
				return
			}
			if err := g.Limiter.Refund(context.WithoutCancel(ctx), key, g.Rule); err != nil {
				log.ErrorContext(ctx, "ratelimit: refund credential", "rule", g.Rule.Name, "err", err)
			}
		}
		actx := ratelimit.WithAttempt(ctx, refund)
		next.ServeHTTP(w, r.WithContext(actx))
		ratelimit.SettleAttempt(actx)
	})
}

func (g CredentialGate) refuse(w http.ResponseWriter, le *ratelimit.LimitedError) {
	w.Header().Set("Retry-After", strconv.Itoa(le.RetryAfterSeconds()))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]string{"code": g.Code, "message": le.ToAppError().Message()})
}
