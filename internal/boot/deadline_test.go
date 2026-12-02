package boot

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/web"
)

func TestRequestBudget_LongOnlyWhereWhatsAppOrAMediaHostIsAwaited(t *testing.T) {
	project := "/base/api/v1/orgs/acme/projects/p1"
	cases := []struct {
		name   string
		budget func(*http.Request) time.Duration
		method string
		path   string
		want   time.Duration
	}{
		{"data read", dataBudget, http.MethodGet, project + "/posts", requestDeadline},
		{"data message list", dataBudget, http.MethodGet, project + "/devices/dev_1/messages", requestDeadline},
		{"data send", dataBudget, http.MethodPost, project + "/devices/dev_1/messages", longRequestDeadline},
		{"data link", dataBudget, http.MethodPost, project + "/devices/dev_1/links", longRequestDeadline},
		{"data link poll", dataBudget, http.MethodGet, project + "/devices/dev_1/links/current", requestDeadline},
		{"data media", dataBudget, http.MethodGet, project + "/messages/msg_1/media", longRequestDeadline},
		{"control list", controlBudget, http.MethodPost, "/base/api/device.v1.DeviceService/ListDevices", requestDeadline},
		{"control link state", controlBudget, http.MethodPost, "/base/api/device.v1.DeviceService/GetLinkState", requestDeadline},
		{"control send", controlBudget, http.MethodPost, "/base/api/message.v1.MessageService/Send", longRequestDeadline},
		{"control start link", controlBudget, http.MethodPost, "/base/api/device.v1.DeviceService/StartLink", longRequestDeadline},
		{"control phone link", controlBudget, http.MethodPost, "/base/api/device.v1.DeviceService/LinkWithPhone", longRequestDeadline},
		{"data group join", dataBudget, http.MethodPost, project + "/devices/dev_1/groups", longRequestDeadline},
		{"data group info", dataBudget, http.MethodGet, project + "/chats/cht_1/group", longRequestDeadline},
		{"data group leave", dataBudget, http.MethodPost, project + "/chats/cht_1/leave", longRequestDeadline},
		{"data chat list", dataBudget, http.MethodGet, project + "/chats", requestDeadline},
		{"control group join", controlBudget, http.MethodPost, "/base/api/chat.v1.ChatService/JoinGroup", longRequestDeadline},
		{"control group info", controlBudget, http.MethodPost, "/base/api/chat.v1.ChatService/GroupInfo", longRequestDeadline},
		{"control group leave", controlBudget, http.MethodPost, "/base/api/chat.v1.ChatService/LeaveGroup", longRequestDeadline},
	}
	for _, c := range cases {
		if got := c.budget(httptest.NewRequestWithContext(context.Background(), c.method, c.path, nil)); got != c.want {
			t.Errorf("%s: budget = %s, want %s", c.name, got, c.want)
		}
	}
}

// SECURITY: every machine surface bounds its requests, so a saturated pool cannot hold them until the client gives up.
func TestSurfaceChains_MachineSurfacesCarryADeadline(t *testing.T) {
	cfg := &config.Config{}
	kernel := &platform.Kernel{Log: slog.Default()}
	reporter := apperror.NewReporter(slog.Default(), false)
	bundle, loc, err := buildI18nBundle(cfg)
	if err != nil {
		t.Fatal(err)
	}
	chains := surfaceChains(cfg, kernel, slog.Default(), reporter, nil, bundle, loc, nil, time.Time{}, http.NewCrossOriginProtection())
	for name, chain := range map[string][]web.Middleware{"control": chains.Control, "data": chains.Data, "mcp": chains.MCP} {
		h := http.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if _, ok := r.Context().Deadline(); !ok {
				t.Errorf("%s: the request context has no deadline", name)
			}
		}))
		for _, mw := range chain {
			h = mw(h)
		}
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/x", nil))
	}
}
