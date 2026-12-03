package boot

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
)

func TestCredentialGate_KeysOnTheConfiguredClientIPHeader(t *testing.T) {
	cfg := config.Defaults()
	cfg.RateLimit.Enabled = true
	cfg.HTTP.ClientIPHeader = "X-Real-Ip"
	kernel := &platform.Kernel{CredentialLimit: memory.New(0), Log: slog.New(slog.DiscardHandler)}
	one := ratelimit.Rule{Name: "public-read-ip", Rate: 1, Per: time.Minute, Burst: 1}
	h := credentialGate(cfg, kernel, "rate_limited", one)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func(realIP string) int {
		req := httptest.NewRequest(http.MethodGet, "/v1/x", nil)
		req.RemoteAddr = "10.0.0.1:1234"
		req.Header.Set("X-Real-Ip", realIP)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	require.Equal(t, http.StatusNoContent, call("203.0.113.1"))
	assert.Equal(t, http.StatusNoContent, call("203.0.113.2"), "another client behind the same edge has its own bucket")
	assert.Equal(t, http.StatusTooManyRequests, call("203.0.113.1"))
}
