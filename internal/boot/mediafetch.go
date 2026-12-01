package boot

import (
	"context"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/httpclient"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/tenant"
)

const (
	mediaFetchTimeout = 30 * time.Second
	// NOTE: bounds how many fetches run at once; peak memory is still up to slots times whatsApp.mediaMaxBytes.
	mediaFetchSlots    = 16
	mediaHeaderTimeout = 10 * time.Second
	mediaSpeedWindow   = 5 * time.Second
	mediaMinSpeed      = 64 << 10
	mediaBusyRetry     = 5 * time.Second
)

// SECURITY: built on httpclient.New, whose dial filter refuses private and loopback addresses.
type httpFetcher struct {
	client        *http.Client
	max           int64
	slots         chan struct{}
	headerTimeout time.Duration
	speedWindow   time.Duration

	mu   sync.Mutex
	orgs map[uuid.UUID]bool
}

var _ message.MediaFetcher = (*httpFetcher)(nil)

func newMediaFetcher(maxBytes int64, slots int, opts ...httpclient.Option) *httpFetcher {
	opts = append([]httpclient.Option{httpclient.WithTimeout(mediaFetchTimeout)}, opts...)
	return &httpFetcher{
		client: httpclient.New(opts...), max: maxBytes, slots: make(chan struct{}, max(1, slots)),
		headerTimeout: mediaHeaderTimeout, speedWindow: mediaSpeedWindow, orgs: map[uuid.UUID]bool{},
	}
}

// SECURITY: a busy pool or an org already fetching is refused at once, so waiting callers cannot pile up behind slow hosts.
func (f *httpFetcher) acquire(ctx context.Context) (func(), error) {
	busy := &ratelimit.LimitedError{Rule: "media-fetch", RetryAfter: mediaBusyRetry}
	org := uuid.Nil
	if tc, err := tenant.From(ctx); err == nil {
		org = tc.OrgID
	}
	f.mu.Lock()
	if f.orgs[org] {
		f.mu.Unlock()
		return nil, busy
	}
	select {
	case f.slots <- struct{}{}:
	default:
		f.mu.Unlock()
		return nil, busy
	}
	f.orgs[org] = true
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		delete(f.orgs, org)
		f.mu.Unlock()
		<-f.slots
	}, nil
}

func (f *httpFetcher) Fetch(ctx context.Context, rawURL string) (body []byte, mimeType string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "not an http(s) URL"}
	}
	release, err := f.acquire(ctx)
	if err != nil {
		return nil, "", err
	}
	defer release()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, http.NoBody)
	if err != nil {
		return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "bad request"}
	}
	headers := time.AfterFunc(f.headerTimeout, cancel)
	resp, err := f.client.Do(req)
	headers.Stop()
	if err != nil {
		if httpclient.IsPrivateAddressError(err) {
			return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "private address refused"}
		}
		return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "download failed"}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "HTTP " + resp.Status}
	}
	guard := newSpeedGuard(resp.Body, cancel, f.speedWindow)
	defer guard.stop()
	body, err = io.ReadAll(io.LimitReader(guard, f.max+1))
	if err != nil {
		return nil, "", &message.MediaFetchError{URL: rawURL, Reason: "read failed or too slow"}
	}
	if int64(len(body)) > f.max {
		return nil, "", &message.MediaTooLargeError{Size: int64(len(body)), Max: f.max}
	}
	mimeType, _, parseErr := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if parseErr != nil || mimeType == "" {
		mimeType, _, _ = mime.ParseMediaType(http.DetectContentType(body))
	}
	return body, mimeType, nil
}

// SECURITY: cancels the fetch when a window passes with less than mediaMinSpeed worth of bytes read, so a trickling host cannot hold a slot.
type speedGuard struct {
	r      io.Reader
	cancel func()
	window time.Duration

	mu    sync.Mutex
	n     int64
	timer *time.Timer
}

func newSpeedGuard(r io.Reader, cancel func(), window time.Duration) *speedGuard {
	g := &speedGuard{r: r, cancel: cancel, window: window}
	g.mu.Lock()
	g.timer = time.AfterFunc(window, g.check)
	g.mu.Unlock()
	return g
}

func (g *speedGuard) check() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if float64(g.n) < mediaMinSpeed*g.window.Seconds() {
		g.cancel()
		return
	}
	g.n = 0
	g.timer.Reset(g.window)
}

func (g *speedGuard) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	g.mu.Lock()
	g.n += int64(n)
	g.mu.Unlock()
	return n, err
}

func (g *speedGuard) stop() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.timer.Stop()
}
