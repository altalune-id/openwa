package boot

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/session"
)

type grantingAuthz struct{ p session.Principal }

func (g grantingAuthz) Authenticate(context.Context, string) (session.Principal, error) {
	return g.p, nil
}

func (g grantingAuthz) Authorize(context.Context, string, string, uuid.UUID, uuid.UUID, uuid.UUID) (session.Principal, error) {
	return g.p, nil
}

func (g grantingAuthz) AuthorizeProject(context.Context, string, string, uuid.UUID, uuid.UUID) (session.Principal, error) {
	return g.p, nil
}

func (g grantingAuthz) AuthorizeScope(context.Context, string, string, uuid.UUID, uuid.UUID) (session.Principal, error) {
	return g.p, nil
}

// SECURITY: every data plane entry point spends the key's bucket, so no path skips the per-key limit.
func TestDataplaneAuthz_EveryEntryPointSpendsTheKeyBucket(t *testing.T) {
	ctx := context.Background()
	id := uuid.Nil
	calls := map[string]func(a dataplaneThrottle) error{
		"Authenticate":     func(a dataplaneThrottle) error { _, err := a.Authenticate(ctx, "k"); return err },
		"Authorize":        func(a dataplaneThrottle) error { _, err := a.Authorize(ctx, "k", "s", id, id, id); return err },
		"AuthorizeProject": func(a dataplaneThrottle) error { _, err := a.AuthorizeProject(ctx, "k", "s", id, id); return err },
		"AuthorizeScope":   func(a dataplaneThrottle) error { _, err := a.AuthorizeScope(ctx, "k", "s", id, id); return err },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			a := dataplaneThrottle{
				next: grantingAuthz{p: session.Principal{KeyID: uuid.New()}},
				spend: authn.Throttled{
					Throttle:  ratelimit.NewThrottle(memory.New(0), nil),
					Principal: ratelimit.Rule{Name: "p", Rate: 1, Per: time.Minute, Burst: 1},
					Org:       ratelimit.Rule{Name: "o", Rate: 1, Per: time.Minute, Burst: 1},
				},
			}
			if err := call(a); err != nil {
				t.Fatalf("first call: %v", err)
			}
			if err := call(a); !ratelimit.IsLimitedError(err) {
				t.Fatalf("second call err = %v, want LimitedError", err)
			}
		})
	}
}

// SECURITY: every data plane entry point gives back the edge charge on success, or a busy good key would trip its IP's failure gate.
func TestDataplaneAuthz_EveryEntryPointRefundsTheEdgeCharge(t *testing.T) {
	id := uuid.Nil
	a := throttledDataplane(grantingAuthz{p: session.Principal{KeyID: uuid.New(), ActiveOrgID: uuid.New()}}, nil)
	calls := map[string]func(ctx context.Context) error{
		"Authenticate":     func(ctx context.Context) error { _, err := a.Authenticate(ctx, "k"); return err },
		"Authorize":        func(ctx context.Context) error { _, err := a.Authorize(ctx, "k", "s", id, id, id); return err },
		"AuthorizeProject": func(ctx context.Context) error { _, err := a.AuthorizeProject(ctx, "k", "s", id, id); return err },
		"AuthorizeScope":   func(ctx context.Context) error { _, err := a.AuthorizeScope(ctx, "k", "s", id, id); return err },
	}
	for name, call := range calls {
		refunded := false
		ctx := ratelimit.WithAttempt(context.Background(), func() { refunded = true })
		if err := call(ctx); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !refunded {
			t.Fatalf("%s did not refund the edge charge", name)
		}
	}
}

// SECURITY: a data plane request that authenticates and then authorizes spends the key's and org's buckets once, not twice.
func TestDataplaneAuthz_SpendsOncePerRequest(t *testing.T) {
	id := uuid.Nil
	a := dataplaneThrottle{
		next: grantingAuthz{p: session.Principal{KeyID: uuid.New(), ActiveOrgID: uuid.New()}},
		spend: authn.Throttled{
			Throttle:  ratelimit.NewThrottle(memory.New(0), nil),
			Principal: ratelimit.Rule{Name: "p", Rate: 1, Per: time.Minute, Burst: 1},
			Org:       ratelimit.Rule{Name: "o", Rate: 1, Per: time.Minute, Burst: 1},
		},
	}
	ctx := ratelimit.WithAttempt(context.Background(), func() {})
	if _, err := a.Authenticate(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Authorize(ctx, "k", "s", id, id, id); err != nil {
		t.Fatalf("the second check in one request must not spend again: %v", err)
	}
	if _, err := a.Authenticate(ratelimit.WithAttempt(context.Background(), func() {}), "k"); !ratelimit.IsLimitedError(err) {
		t.Fatalf("a new request spends again, got %v", err)
	}
}

// SECURITY: a person with no active org is charged the bucket of the org the request names, and a refused charge keeps the edge charge.
func TestDataplaneAuthz_PersonWithoutAnActiveOrgSpendsTheNamedOrg(t *testing.T) {
	org := uuid.New()
	a := dataplaneThrottle{
		next: grantingAuthz{p: session.Principal{UserID: uuid.New()}},
		spend: authn.Throttled{
			Throttle:  ratelimit.NewThrottle(memory.New(0), nil),
			Principal: ratelimit.Rule{Name: "p", Rate: 100, Per: time.Minute, Burst: 100},
			Org:       ratelimit.Rule{Name: "o", Rate: 1, Per: time.Minute, Burst: 1},
		},
	}
	refunded := 0
	ctx := ratelimit.WithAttempt(context.Background(), func() { refunded++ })
	if _, err := a.Authorize(ctx, "k", "s", org, uuid.Nil, uuid.Nil); err != nil || refunded != 1 {
		t.Fatalf("first request admitted and refunded, got %v refunded %d", err, refunded)
	}

	refunded = 0
	ctx = ratelimit.WithAttempt(context.Background(), func() { refunded++ })
	if _, err := a.Authenticate(ctx, "k"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.AuthorizeProject(ctx, "k", "s", org, uuid.Nil); !ratelimit.IsLimitedError(err) {
		t.Fatalf("the named org's bucket is spent, got %v", err)
	}
	if refunded != 0 {
		t.Fatal("a refused org charge keeps the edge charge")
	}
}

func TestNewThrottle_DisabledRefusesNothing(t *testing.T) {
	k := &platform.Kernel{RateLimit: memory.New(0)}
	one := ratelimit.Rule{Name: "one", Rate: 1, Per: time.Hour, Burst: 1}
	off := newThrottle(&config.Config{}, k)
	for range 5 {
		if err := off.Spend(context.Background(), one, "s"); err != nil {
			t.Fatalf("disabled throttle refused: %v", err)
		}
	}
	on := newThrottle(&config.Config{RateLimit: config.RateLimitConfig{Enabled: true}}, k)
	_ = on.Spend(context.Background(), one, "s")
	if err := on.Spend(context.Background(), one, "s"); !ratelimit.IsLimitedError(err) {
		t.Fatalf("enabled throttle must refuse, got %v", err)
	}
}
