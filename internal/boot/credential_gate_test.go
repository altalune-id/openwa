package boot_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	devicev1 "altalune.id/openwa/gen/go/device/v1"
	"altalune.id/openwa/gen/go/device/v1/devicev1connect"
	"altalune.id/openwa/internal/apikey"
	mcpinternal "altalune.id/openwa/internal/mcp"
)

const gateBurst = 60

// SECURITY: forged credentials from one IP are counted across the control plane and MCP and stop before authentication once the budget runs out.
func TestFailedCredentials_RefusedPerIP(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	const forged = "aaa.bbb.ccc"
	for i := range gateBurst {
		rec := f.connectRPC(t, forged, "/api/device.v1.DeviceService/ListDevices", map[string]any{})
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
	}
	rec := f.call(t, forged, callToolBody(mcpinternal.ToolDeviceList, map[string]any{}))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "MCP shares the IP's budget: %s", rec.Body.String())
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), "RTL001")

	rec = f.connectRPC(t, forged, "/api/device.v1.DeviceService/ListDevices", map[string]any{})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Contains(t, rec.Body.String(), `"code":"resource_exhausted"`)
}

// SECURITY: gRPC-Web answers a refused credential with HTTP 200 and a grpc-status, so the gate must count it from authentication.
func TestFailedCredentials_GRPCWebCounted(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	ts := httptest.NewServer(f.srv.Web)
	t.Cleanup(ts.Close)
	client := devicev1connect.NewDeviceServiceClient(ts.Client(), ts.URL+"/api", connect.WithGRPCWeb())
	var last error
	for range gateBurst + 1 {
		req := connect.NewRequest(&devicev1.ListDevicesRequest{})
		req.Header().Set("Authorization", "Bearer aaa.bbb.ccc")
		_, last = client.ListDevices(t.Context(), req)
	}
	require.Error(t, last)
	assert.NotEqual(t, connect.CodeUnauthenticated, connect.CodeOf(last), "the gate refused before authentication: %v", last)
}

// SECURITY: a junk value in X-API-Key is a credential too, so it spends the IP's budget.
func TestFailedCredentials_XAPIKeyCounted(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	var last *httptest.ResponseRecorder
	for range gateBurst + 1 {
		req := httptest.NewRequest(http.MethodPost, "/api/device.v1.DeviceService/ListDevices", nil)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		req.Header.Set("X-API-Key", "othra_pt_junk")
		last = httptest.NewRecorder()
		f.srv.Web.ServeHTTP(last, req)
	}
	assert.Equal(t, http.StatusTooManyRequests, last.Code, last.Body.String())
}

func TestFailedCredentials_RefusedPerIP_DataPlane(t *testing.T) {
	f := newDataplaneFixture(t, dataplaneOpts{enabled: true})
	var last *httptest.ResponseRecorder
	for range gateBurst + 1 {
		req := httptest.NewRequest(http.MethodGet, f.devicesURL, nil)
		req.Header.Set("Authorization", "Bearer "+apikey.DefaultPrefix+"forged")
		last = serveOn(t, f, req)
	}
	assert.Equal(t, http.StatusTooManyRequests, last.Code, last.Body.String())
	assert.Contains(t, last.Body.String(), `"code":"rate_limited"`)
}

// An operator who turns rate limiting off gets no refusal from the per-IP gate.
func TestRateLimit_DisabledRefusesNothing(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, noRateLimit: true})
	for i := range 2 * gateBurst {
		rec := f.connectRPC(t, "aaa.bbb.ccc", "/api/device.v1.DeviceService/ListDevices", map[string]any{})
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d", i+1)
	}
}

// SECURITY: anonymous data-plane reads from one IP stop at the edge once the budget runs out, before any org or project lookup.
func TestAnonymousReads_RefusedPerIP_DataPlane(t *testing.T) {
	f := newDataplaneFixture(t, dataplaneOpts{enabled: true, publicReads: true})
	const publicReadBurst = 30
	for i := range publicReadBurst {
		rec := serveOn(t, f, httptest.NewRequest(http.MethodGet, "/api/v1/orgs/nope/projects/nope/posts", nil))
		require.NotEqual(t, http.StatusTooManyRequests, rec.Code, "attempt %d", i+1)
	}
	last := serveOn(t, f, httptest.NewRequest(http.MethodGet, f.postsURL, nil))
	assert.Equal(t, http.StatusTooManyRequests, last.Code, last.Body.String())
	assert.Contains(t, last.Body.String(), `"code":"rate_limited"`)
	assert.NotEmpty(t, last.Header().Get("Retry-After"))
}
