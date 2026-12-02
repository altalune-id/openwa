package handlers_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/platform/ratelimit"
)

func TestDevices_ThrottledLinkSaysWaitWith429(t *testing.T) {
	x := newDeviceFixture(t)
	d := x.seed(t, "Sales")
	x.Sessions.LinkErr = &ratelimit.LimitedError{Rule: "device-pair", RetryAfter: time.Minute}
	for _, path := range []string{"/links", "/phone-links"} {
		rec := x.do(t, http.MethodPost, devicesBase+"/"+d.PublicID+path, "phone=%2B62+812+3456", true)
		require.Equal(t, http.StatusTooManyRequests, rec.Code, path)
		require.Contains(t, rec.Body.String(), "devices.error.throttled", path)
	}
}

func TestDevices_NumberThrottleSaysTheNumberIsBusy(t *testing.T) {
	x := newDeviceFixture(t)
	d := x.seed(t, "Sales")
	x.Sessions.LinkErr = &ratelimit.LimitedError{Rule: device.PairPhoneRule().Name, RetryAfter: time.Minute}
	rec := x.do(t, http.MethodPost, devicesBase+"/"+d.PublicID+"/phone-links", "phone=%2B62+812+3456", true)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	require.Contains(t, rec.Body.String(), "devices.error.number_throttled")
}
