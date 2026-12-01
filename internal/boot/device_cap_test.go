package boot_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: every surface that adds a device row must refuse at the project's device limit; one unguarded path makes the limit decorative.
func TestDeviceCap_EveryCreatePath(t *testing.T) {
	cfg := newSmokeCfg(t)
	cfg.API.Enabled = true
	cfg.API.KeyPrefix = apikey.DefaultPrefix
	f := newDataplaneFixtureFor(t, cfg, dataplaneOpts{enabled: true})
	tc, err := tenant.From(f.orgCtx)
	require.NoError(t, err)
	projCtx := tenant.WithProject(f.orgCtx, f.project)
	require.NoError(t, f.srv.Limits.SetOverride(t.Context(), limits.Subject{Kind: limits.SubjectProject, ID: f.project}, limits.ProjectDevices, 1, uuid.Nil))
	_, err = f.srv.Devices.Create(projCtx, "Only Device")
	require.NoError(t, err)
	_, key, err := f.srv.APIKeys.Mint(projCtx, "device-writer", []string{authn.ScopeDevicesWrite, authn.ScopeDevicesRead}, nil, soon())
	require.NoError(t, err)

	cookie := probeCookie(t, f.srv, session.Principal{UserID: tc.UserID, ActiveOrgID: tc.OrgID, ActiveProjectID: f.project})
	consolePath := "/orgs/dp-org/projects/dp-project/devices"
	console := func(form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, consolePath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		f.srv.Web.ServeHTTP(rec, req)
		return rec
	}
	withKey := func(method, path, contentType, body string, extra map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", contentType)
		for k, v := range extra {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		f.srv.Web.ServeHTTP(rec, req)
		return rec
	}

	paths := map[string]func() *httptest.ResponseRecorder{
		"console named create":    func() *httptest.ResponseRecorder { return console(url.Values{"name": {"Second"}}) },
		"console create and pair": func() *httptest.ResponseRecorder { return console(url.Values{}) },
		"control plane CreateDevice": func() *httptest.ResponseRecorder {
			return withKey(http.MethodPost, "/api/device.v1.DeviceService/CreateDevice", "application/json",
				`{"projectId":"`+f.project.String()+`","name":"Second"}`, map[string]string{"Connect-Protocol-Version": "1"})
		},
		"data plane POST devices": func() *httptest.ResponseRecorder {
			return withKey(http.MethodPost, f.devicesURL, "application/json", `{"name":"Second"}`, nil)
		},
	}
	for name, call := range paths {
		t.Run(name, func(t *testing.T) {
			rec := call()
			require.Contains(t, rec.Body.String(), "This project can have 1 number", "status=%d body=%s", rec.Code, rec.Body.String())
			require.GreaterOrEqual(t, rec.Code, 400, "body=%s", rec.Body.String())
			views, err := f.srv.Devices.List(projCtx)
			require.NoError(t, err)
			require.Len(t, views, 1, "a refused create must add no device")
		})
	}
}
