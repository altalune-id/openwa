package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/chat"
	"altalune.id/openwa/internal/contact"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/whatsapp"
)

const (
	sentinel       = "SENTINEL-628999000111"
	bodySentinel   = "SENTINEL-BODY-7731"
	phoneSentinel  = "628777000222"
	urlSentinel    = "SENTINEL-HOOK-TOKEN"
	webhookURLHost = "hooks.example.com"
)

type visitFixture struct {
	srv interface {
		ServeHTTP(http.ResponseWriter, *http.Request)
	}
	staff, owner session.Principal
	cookieFor    func(p session.Principal) *http.Cookie
	logs         interface{ String() string }
	reset        func()
	pages        []string
}

func newVisitFixture(t *testing.T) visitFixture {
	t.Helper()
	srv, logBuf := newScopeProbeServer(t, config.ModeCloud)
	ctx := context.Background()
	owner, err := srv.Users.Create(ctx, user.CreateRequest{Email: "probe-owner@example.com", Name: "Probe Owner", Source: user.SourceOIDC})
	require.NoError(t, err)
	o, err := srv.Orgs.Create(ctx, org.CreateRequest{Slug: "probe-org", Name: "Probe Org", OwnerID: owner.ID})
	require.NoError(t, err)
	orgCtx := tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: owner.ID})
	p, err := srv.Projects.Create(orgCtx, o.ID, "probe-project", "Probe Project")
	require.NoError(t, err)
	projCtx := tenant.WithProject(orgCtx, p.ID)
	d, err := srv.Devices.Create(projCtx, "Sentinel Phone")
	require.NoError(t, err)
	_, err = srv.Chats.EnsureForJID(projCtx, d.ID, "628999000111@s.whatsapp.net", "", chat.KindDM, sentinel)
	require.NoError(t, err)
	require.NoError(t, srv.Contacts.UpsertFromMessage(projCtx, d.ID, contact.SenderInput{JID: "628999000111@s.whatsapp.net", Phone: "628999000111", PushName: sentinel}))
	c, err := srv.Chats.EnsureForJID(projCtx, d.ID, "628999000111@s.whatsapp.net", "", chat.KindDM, "")
	require.NoError(t, err)
	require.NoError(t, srv.Messages.Recorder().RecordInbound(ctx, message.Ref{DeviceID: d.ID, OrgID: o.ID, ProjectID: p.ID}, message.InboundInput{
		WAID: "SENTINELWAID1", ChatJID: "628999000111@s.whatsapp.net", SenderJID: "628999000111@s.whatsapp.net", SenderPhone: "628999000111",
		PushName: sentinel, Timestamp: time.Now(), Type: "text", Body: bodySentinel,
	}))
	sess := whatsapp.NewSession(d.ID, o.ID, p.ID, whatsapp.EngineWhatsmeow)
	sess.JID, sess.Phone, sess.PushName, sess.State = phoneSentinel+"@s.whatsapp.net", phoneSentinel, sentinel, whatsapp.StateDisconnected
	require.NoError(t, whatsapp.NewStore(srv.Cfg.DB, srv.Platform.Pool, srv.Platform.PgConn).Save(projCtx, sess, 0))
	st, err := srv.WhatsApp.StatusByDevices(projCtx, []uuid.UUID{d.ID})
	require.NoError(t, err)
	require.Equal(t, phoneSentinel, st[d.ID].Phone, "the device carries the sentinel number")
	hook, _, err := srv.Webhooks.Create(projCtx, "https://"+webhookURLHost+"/in/"+urlSentinel+"?token="+urlSentinel, "", []events.Type{events.PostPublished}, "")
	require.NoError(t, err)
	require.NoError(t, tenant.NewUnitOfWork(srv.Platform.PgConn)(projCtx, func(ctx context.Context) error {
		return srv.Webhooks.Enqueue(ctx, events.PostPublished, events.PostPublishedV1{ID: uuid.New(), Slug: "s", Title: bodySentinel})
	}))
	deliveries, err := srv.Webhooks.Deliveries(projCtx, hook.ID, 10)
	require.NoError(t, err)
	require.Len(t, deliveries, 1)
	base := "/orgs/probe-org/projects/probe-project"
	pages := []string{
		base + "/inbox/chats/" + c.PublicID,
		base + "/inbox/chats/" + c.PublicID + "/messages",
		base + "/devices",
		base + "/devices/" + d.PublicID,
		base + "/webhooks",
		base + "/webhooks/" + hook.ID.String(),
		base + "/webhooks/" + hook.ID.String() + "/deliveries/" + deliveries[0].ID.String(),
	}

	staffUser, err := srv.Users.Create(ctx, user.CreateRequest{Email: "ops@example.com", Name: "Ops", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = srv.Orgs.BootstrapSingleton(ctx, "ops", "Ops", staffUser.ID)
	require.NoError(t, err)
	staff := session.Principal{UserID: staffUser.ID, Email: staffUser.Email, Source: session.SourceOIDC,
		Support: &session.Support{OrgID: o.ID, Reason: "ticket", Until: time.Now().Add(time.Hour), EventID: uuid.New()}}
	ownerP := session.Principal{UserID: owner.ID, Email: owner.Email, ActiveOrgID: o.ID, ActiveProjectID: p.ID, Source: session.SourceOIDC}
	return visitFixture{
		srv: srv.Web, staff: staff, owner: ownerP,
		cookieFor: func(p session.Principal) *http.Cookie { return probeCookie(t, srv, p) },
		logs:      logBuf, reset: logBuf.Reset, pages: pages,
	}
}

func (f visitFixture) get(t *testing.T, path string, p session.Principal) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(f.cookieFor(p))
	rec := httptest.NewRecorder()
	f.srv.ServeHTTP(rec, req)
	return rec
}

// SECURITY: every console GET route answers in a read-only visit without a 5xx, so no GET handler writes.
func TestSupport_EveryConsoleGetRouteReadOnly(t *testing.T) {
	f := newVisitFixture(t)
	for _, rt := range probeRoutes() {
		if rt.method != http.MethodGet {
			continue
		}
		t.Run(rt.path, func(t *testing.T) {
			f.reset()
			rec := f.get(t, rt.path, f.staff)
			require.Less(t, rec.Code, 500, "%s returned %d\nbody=%s\nlog=%s", rt.path, rec.Code, rec.Body.String(), f.logs.String())
			require.NotContains(t, f.logs.String(), "read-only transaction", rt.path)
		})
	}
}

// SECURITY: chat names and phone numbers are hidden from staff on a visit and still shown to the owner.
func TestSupport_SentinelHiddenFromStaffVisibleToOwner(t *testing.T) {
	f := newVisitFixture(t)
	for _, path := range []string{
		"/orgs/probe-org/projects/probe-project/inbox",
		"/orgs/probe-org/projects/probe-project/inbox/chats",
		"/orgs/probe-org/projects/probe-project/contacts",
	} {
		owner := f.get(t, path, f.owner)
		require.Equal(t, http.StatusOK, owner.Code, path)
		assert.True(t, strings.Contains(owner.Body.String(), sentinel) || strings.Contains(owner.Body.String(), "628999000111"), "the owner sees the data on %s", path)

		staff := f.get(t, path, f.staff)
		require.Equal(t, http.StatusOK, staff.Code, "%s: %s", path, staff.Body.String())
		assert.NotContains(t, staff.Body.String(), sentinel, path)
		assert.NotContains(t, staff.Body.String(), "628999000111", path)
		if !strings.HasSuffix(path, "/chats") {
			assert.Contains(t, staff.Body.String(), "data-support-banner", "full pages show the visit banner: %s", path)
		}
	}
}

// SECURITY: a message body, a device number and a webhook URL's path and query stay hidden from staff on the thread, device and webhook pages; the owner still sees them.
func TestSupport_DetailPagesHideSentinels(t *testing.T) {
	f := newVisitFixture(t)
	for _, path := range f.pages {
		owner := f.get(t, path, f.owner)
		require.Equal(t, http.StatusOK, owner.Code, path)
		staff := f.get(t, path, f.staff)
		require.Equal(t, http.StatusOK, staff.Code, "%s: %s", path, staff.Body.String())
		for _, s := range []string{sentinel, bodySentinel, phoneSentinel, urlSentinel, "628999000111"} {
			assert.NotContains(t, staff.Body.String(), s, path)
		}
	}
	owner := strings.Join([]string{
		f.get(t, f.pages[0], f.owner).Body.String(),
		f.get(t, f.pages[3], f.owner).Body.String(),
		f.get(t, f.pages[5], f.owner).Body.String(),
	}, "")
	for _, s := range []string{bodySentinel, phoneSentinel, urlSentinel} {
		assert.Contains(t, owner, s, "the owner sees %s", s)
	}
	assert.Contains(t, f.get(t, f.pages[5], f.staff).Body.String(), webhookURLHost, "staff still see where the endpoint points")
}

var perRequest = regexp.MustCompile(`nonce="[^"]*"|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// SECURITY: a visitor's chat search returns the same page whatever the query, so a name prefix answers nothing.
func TestSupport_SearchIsNoOracle(t *testing.T) {
	f := newVisitFixture(t)
	base := "/orgs/probe-org/projects/probe-project"
	for _, path := range []string{base + "/inbox/chats", base + "/contacts"} {
		hit := f.get(t, path+"?q=SENTINEL", f.staff)
		miss := f.get(t, path+"?q=zzzz", f.staff)
		require.Equal(t, http.StatusOK, hit.Code, path)
		norm := func(s string) string {
			return perRequest.ReplaceAllString(strings.ReplaceAll(s, "SENTINEL", "zzzz"), "")
		}
		require.Equal(t, norm(hit.Body.String()), norm(miss.Body.String()), path)
	}
}
