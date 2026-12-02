package boot

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/httpclient"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/tenant"
)

func orgCtx(t *testing.T) context.Context {
	return tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New(), ProjectID: uuid.New()})
}

func holdingServer(t *testing.T) (*httptest.Server, *atomic.Int32, func()) {
	t.Helper()
	var inFlight atomic.Int32
	release := make(chan struct{})
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		inFlight.Add(1)
		defer inFlight.Add(-1)
		<-release
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(free)
	return srv, &inFlight, free
}

// SECURITY: each fetch may hold the media limit in memory, so the pool caps how many run and refuses the rest at once instead of queueing them.
func TestMediaFetch_ConcurrencyCapped(t *testing.T) {
	srv, inFlight, free := holdingServer(t)
	f := newMediaFetcher(32, 2, httpclient.WithAllowPrivateHosts(true))
	var wg sync.WaitGroup
	var refused atomic.Int32
	for range 6 {
		wg.Go(func() {
			_, _, err := f.Fetch(orgCtx(t), srv.URL+"/x")
			if ratelimit.IsLimitedError(err) {
				refused.Add(1)
			}
		})
	}
	require.Eventually(t, func() bool { return refused.Load() == 4 && inFlight.Load() == 2 }, 2*time.Second, 5*time.Millisecond)
	time.Sleep(20 * time.Millisecond)
	assert.EqualValues(t, 2, inFlight.Load(), "no more than two fetches run at once")
	free()
	wg.Wait()
}

// SECURITY: one org holds at most one slot, so a single tenant cannot take the whole pool.
func TestMediaFetch_OneSlotPerOrg(t *testing.T) {
	srv, inFlight, free := holdingServer(t)
	f := newMediaFetcher(32, 4, httpclient.WithAllowPrivateHosts(true))
	ctx := orgCtx(t)
	go func() { _, _, _ = f.Fetch(ctx, srv.URL+"/x") }()
	require.Eventually(t, func() bool { return inFlight.Load() == 1 }, time.Second, 5*time.Millisecond)
	_, _, err := f.Fetch(ctx, srv.URL+"/x")
	require.True(t, ratelimit.IsLimitedError(err), "the same org waits its turn, got %v", err)
	go func() { _, _, _ = f.Fetch(orgCtx(t), srv.URL+"/x") }()
	require.Eventually(t, func() bool { return inFlight.Load() == 2 }, time.Second, 5*time.Millisecond, "another org still fetches")
	free()
}

func TestMediaFetch_ReleasesSlotOnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	f := newMediaFetcher(32, 1, httpclient.WithAllowPrivateHosts(true))
	ctx := orgCtx(t)
	_, _, err := f.Fetch(ctx, srv.URL+"/missing")
	require.Error(t, err)
	_, _, err = f.Fetch(ctx, srv.URL+"/ok")
	require.NoError(t, err, "a failed fetch gave its slot and its org back")
}

// SECURITY: a host that holds the response headers back loses the slot after the header deadline.
func TestMediaFetch_SlowHeadersFail(t *testing.T) {
	srv, _, _ := holdingServer(t)
	f := newMediaFetcher(32, 1, httpclient.WithAllowPrivateHosts(true))
	f.headerTimeout = 50 * time.Millisecond
	start := time.Now()
	_, _, err := f.Fetch(orgCtx(t), srv.URL+"/x")
	require.Error(t, err)
	require.Less(t, time.Since(start), time.Second)
}

// SECURITY: a host that trickles the body below the minimum speed loses the slot.
func TestMediaFetch_SlowBodyFails(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "1000")
		_, _ = w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		<-stop
	}))
	t.Cleanup(func() { close(stop); srv.Close() })
	f := newMediaFetcher(1024, 1, httpclient.WithAllowPrivateHosts(true))
	f.speedWindow = 50 * time.Millisecond
	start := time.Now()
	_, _, err := f.Fetch(orgCtx(t), srv.URL+"/x")
	require.Error(t, err)
	require.Less(t, time.Since(start), time.Second)
}
