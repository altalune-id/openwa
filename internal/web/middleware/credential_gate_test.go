package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/web/middleware"
)

func gated(authenticates bool, status int, calls *atomic.Int32) http.Handler {
	gate := middleware.CredentialGate{
		Limiter: memory.New(0),
		Rule:    ratelimit.Rule{Name: "auth-fail-ip", Rate: 2, Per: time.Minute, Burst: 2},
		Code:    "resource_exhausted",
	}
	return gate.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if authenticates {
			ratelimit.RefundAttempt(r.Context())
		}
		w.WriteHeader(status)
	}))
}

func call(h http.Handler, ip string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader("{}"))
	req.RemoteAddr = ip + ":1234"
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// SECURITY: forged credentials stop at the gate once an IP has spent its budget, so they never reach the issuer's introspection.
func TestCredentialGate_RefusesAnIPAfterRepeatedFailures(t *testing.T) {
	var calls atomic.Int32
	h := gated(false, http.StatusUnauthorized, &calls)
	for range 2 {
		require.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.1", "Authorization", "Bearer forged").Code)
	}
	rec := call(h, "192.0.2.1", "Authorization", "Bearer forged")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), `"code":"resource_exhausted"`)
	assert.EqualValues(t, 2, calls.Load(), "the refused request never reached authentication")
	assert.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.2", "Authorization", "Bearer forged").Code, "another IP has its own budget")
}

// SECURITY: gRPC and gRPC-Web answer a refused credential with HTTP 200, so failure is what authentication says, not the status code.
func TestCredentialGate_CountsFailuresAnsweredWith200(t *testing.T) {
	var calls atomic.Int32
	h := gated(false, http.StatusOK, &calls)
	for range 2 {
		require.Equal(t, http.StatusOK, call(h, "192.0.2.5", "Authorization", "Bearer forged").Code)
	}
	assert.Equal(t, http.StatusTooManyRequests, call(h, "192.0.2.5", "Authorization", "Bearer forged").Code)
}

// SECURITY: X-API-Key carries credentials too, so a junk value there is charged like one in Authorization.
func TestCredentialGate_ChargesXAPIKey(t *testing.T) {
	var calls atomic.Int32
	h := gated(false, http.StatusUnauthorized, &calls)
	for range 2 {
		call(h, "192.0.2.6", "X-API-Key", "othra_pt_junk")
	}
	assert.Equal(t, http.StatusTooManyRequests, call(h, "192.0.2.6", "X-API-Key", "othra_pt_junk").Code)
}

func TestCredentialGate_SuccessesAreRefunded(t *testing.T) {
	var calls atomic.Int32
	h := gated(true, http.StatusOK, &calls)
	for range 10 {
		require.Equal(t, http.StatusOK, call(h, "192.0.2.3", "Authorization", "Bearer good").Code)
	}
}

// SECURITY: each credentialed request is charged before authentication, so parallel forged requests cannot all slip past a check made before any of them counted.
func TestCredentialGate_ParallelForgeriesAdmitOnlyTheBudget(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	gate := middleware.CredentialGate{
		Limiter: memory.New(0),
		Rule:    ratelimit.Rule{Name: "auth-fail-ip", Rate: 2, Per: time.Minute, Burst: 2},
		Code:    "resource_exhausted",
	}
	h := gate.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		<-release
		w.WriteHeader(http.StatusUnauthorized)
	}))
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { call(h, "192.0.2.7", "Authorization", "Bearer forged") })
	}
	require.Eventually(t, func() bool { return calls.Load() >= 2 }, time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	assert.EqualValues(t, 2, calls.Load())
}

func TestCredentialGate_NoCredentialPassesThrough(t *testing.T) {
	var calls atomic.Int32
	h := gated(false, http.StatusUnauthorized, &calls)
	for range 5 {
		require.Equal(t, http.StatusUnauthorized, call(h, "192.0.2.4").Code)
	}
}

func TestCredentialGate_NilLimiterPassesThrough(t *testing.T) {
	var calls atomic.Int32
	h := middleware.CredentialGate{Rule: ratelimit.Rule{Name: "x", Rate: 1, Per: time.Minute, Burst: 1}}.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	for range 3 {
		call(h, "192.0.2.8", "Authorization", "Bearer x")
	}
	assert.EqualValues(t, 3, calls.Load())
}

// SECURITY: a client that disconnects mid-authentication keeps its charge, or one IP could drain the shared introspection budget by hanging up.
func TestCredentialGate_CancelledRequestKeepsItsCharge(t *testing.T) {
	var calls atomic.Int32
	gate := middleware.CredentialGate{
		Limiter: memory.New(0),
		Rule:    ratelimit.Rule{Name: "auth-fail-ip", Rate: 2, Per: time.Minute, Burst: 2},
		Code:    "resource_exhausted",
	}
	h := gate.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		ratelimit.RefundAttempt(ctx)
		w.WriteHeader(http.StatusOK)
	}))
	for range 2 {
		call(h, "192.0.2.9", "Authorization", "Bearer forged")
	}
	assert.Equal(t, http.StatusTooManyRequests, call(h, "192.0.2.9", "Authorization", "Bearer forged").Code)
}

// SECURITY: a good credential whose request never binds an org gets its deferred charge back when the request ends.
func TestCredentialGate_SettlesADeferredOrgCharge(t *testing.T) {
	gate := middleware.CredentialGate{
		Limiter: memory.New(0),
		Rule:    ratelimit.Rule{Name: "auth-fail-ip", Rate: 2, Per: time.Minute, Burst: 2},
		Code:    "resource_exhausted",
	}
	h := gate.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ratelimit.DeferOrgCharge(r.Context(), func(context.Context, uuid.UUID) error { return nil })
		w.WriteHeader(http.StatusOK)
	}))
	for range 10 {
		require.Equal(t, http.StatusOK, call(h, "192.0.2.9", "Authorization", "Bearer good").Code)
	}
}

// SECURITY: an anonymous flood from one IP stops at the gate before the handler resolves anything in the store.
func TestCredentialGate_ChargesAnonymousRequestsPerIP(t *testing.T) {
	var calls atomic.Int32
	gate := middleware.CredentialGate{
		Limiter:   memory.New(0),
		Rule:      ratelimit.Rule{Name: "auth-fail-ip", Rate: 2, Per: time.Minute, Burst: 2},
		Anonymous: ratelimit.Rule{Name: "public-read-ip", Rate: 3, Per: time.Minute, Burst: 3},
		Code:      "rate_limited",
	}
	h := gate.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	for range 3 {
		require.Equal(t, http.StatusNotFound, call(h, "192.0.2.40").Code)
	}
	rec := call(h, "192.0.2.40")
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), `"code":"rate_limited"`)
	assert.EqualValues(t, 3, calls.Load(), "the refused request never reached the handler")
	assert.Equal(t, http.StatusNotFound, call(h, "192.0.2.41").Code, "another IP has its own budget")
}
