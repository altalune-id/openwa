package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/web/handlers"
)

const limitBlocked = "data-limit-blocked"

func getPage(t *testing.T, mux *http.ServeMux, f *handlerFixture, path string, p session.Principal) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, path, "", p))
	require.Equal(t, http.StatusOK, rec.Code, path)
	return rec.Body.String()
}

func limitedOrgs(t *testing.T, f *handlerFixture) *fakes.Limits {
	t.Helper()
	lim := fakes.NewLimits()
	f.Cfg.Mode = config.ModeCloud
	f.Orgs = org.NewService(f.OrgStore, f.Deps.Caps, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork,
		org.WithLimits(limits.NewService(lim, config.ModeCloud)))
	f.Deps.Orgs = f.Orgs
	return lim
}

func TestNewOrgHiddenAtLimitOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	limitedOrgs(t, f)
	uid := uuid.New()
	_, err := f.Orgs.Create(context.Background(), org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: uid})
	require.NoError(t, err)
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, f.Orgs).Register(mux)

	body := getPage(t, mux, f, "/orgs", session.Principal{UserID: uid})
	assert.NotContains(t, body, limitBlocked, "a limit of one stays silent")
	assert.NotContains(t, body, `href="/orgs/new"`)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/orgs/new", "", session.Principal{UserID: uid}))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/orgs", rec.Header().Get("Location"))
}

func TestNewOrgDisabledAtLimitAboveOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	lim := limitedOrgs(t, f)
	uid := uuid.New()
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectUser, ID: uid}, limits.UserOrgsCreated, 2, uuid.Nil))
	for _, slug := range []string{"acme", "beta"} {
		_, err := f.Orgs.Create(context.Background(), org.CreateRequest{Slug: slug, Name: slug, OwnerID: uid})
		require.NoError(t, err)
	}
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, f.Orgs).Register(mux)

	body := getPage(t, mux, f, "/orgs", session.Principal{UserID: uid})
	assert.Contains(t, body, limitBlocked)
	assertDescribedBy(t, body, "org-create-blocked")
	assert.Contains(t, body, "You can create 2 organizations on the Free plan.")
	assert.NotContains(t, body, `href="/orgs/new"`)
}

func TestNewOrgShownBelowLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	limitedOrgs(t, f)
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, f.Orgs).Register(mux)

	body := getPage(t, mux, f, "/orgs", session.Principal{UserID: uuid.New()})
	assert.NotContains(t, body, limitBlocked)
	assert.Contains(t, body, `href="/orgs/new"`)
}

func seatsMux(t *testing.T, f *handlerFixture, maxSeats int64) (*http.ServeMux, session.Principal) {
	t.Helper()
	f.Cfg.Mode = config.ModeCloud
	f.Deps.Caps.InvitesEnabled = true
	uid := uuid.New()
	o, err := f.Orgs.Create(context.Background(), org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: uid})
	require.NoError(t, err)
	lim := fakes.NewLimits()
	lim.SetOrgName(o.ID, "Acme")
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectOrg, ID: o.ID}, limits.OrgMembers, maxSeats, uuid.Nil))
	svc := limits.NewService(lim, config.ModeCloud)
	send := invite.NewSendWorkflow(f.InvStore, inviteMembers{orgs: f.Orgs}, nopMailer{}, "http://localhost", discardLogger(), passthroughUnexpected(),
		invite.WithSendLimits(svc, f.Orgs), invite.WithSendUnitOfWork(fakes.UnitOfWork))
	invites := invite.NewService(f.InvStore, send, nil, true, discardLogger(), passthroughUnexpected())
	mux := http.NewServeMux()
	handlers.NewInviteHandler(f.Deps, f.Orgs, invites).Register(mux)
	return mux, session.Principal{UserID: uid, ActiveOrgID: o.ID}
}

func TestInvitesPage_SeatCounter(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, p := seatsMux(t, f, 5)
	body := getPage(t, mux, f, "/orgs/acme/invites", p)
	assert.Contains(t, body, `data-seats="1/5/0"`)
	assert.NotContains(t, body, limitBlocked)
	assert.Contains(t, body, `name="email"`)
}

func TestInvitesPage_BlockedAtSeats(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, p := seatsMux(t, f, 1)
	body := getPage(t, mux, f, "/orgs/acme/invites", p)
	assert.Contains(t, body, limitBlocked)
	assert.Contains(t, body, "Acme has 1 seat, and it is taken (0 pending).")
	assert.NotContains(t, body, `name="email"`, "a full org offers no invite form")
}

func TestDevicesPage_NewDeviceBlockedAtCap(t *testing.T) {
	t.Parallel()
	x := newDeviceFixture(t)
	lim := fakes.NewLimits()
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectProject, ID: x.project}, limits.ProjectDevices, 1, uuid.Nil))
	x.Devices = device.NewService(x.Store, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, x.Sessions, "",
		device.WithLimits(limits.NewService(lim, config.ModeCloud)))
	x.Mux = http.NewServeMux()
	handlers.NewDeviceHandler(x.Deps, x.Projects, x.Devices, nil).Register(x.Mux)

	body := x.do(t, http.MethodGet, devicesBase, "", false).Body.String()
	assert.NotContains(t, body, limitBlocked)

	d := x.seed(t, "Sales")
	x.Sessions.Statuses[d.ID] = device.SessionStatus{State: device.SessionConnected, Phone: "628111"}
	body = x.do(t, http.MethodGet, devicesBase, "", false).Body.String()
	assert.Contains(t, body, limitBlocked)
	assertDescribedBy(t, body, "device-create-blocked")
	assert.Contains(t, body, "This project can have 1 number. Remove it to add another.")
	assert.NotContains(t, body, `href="`+devicesBase+`/new"`)
}

func TestNewProjectDisabledAtLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	uid := uuid.New()
	o, err := f.Orgs.Create(context.Background(), org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: uid})
	require.NoError(t, err)
	lim := fakes.NewLimits()
	lim.SetOrgName(o.ID, "Acme")
	require.NoError(t, lim.SetOverride(context.Background(), limits.Subject{Kind: limits.SubjectOrg, ID: o.ID}, limits.OrgProjects, 1, uuid.Nil))
	f.Projects = project.NewService(f.ProjStore, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork,
		project.WithLimits(limits.NewService(lim, config.ModeCloud)))
	f.Deps.Projects = f.Projects
	mux := http.NewServeMux()
	handlers.NewHomeHandler(f.Deps, f.Orgs, f.Projects).Register(mux)
	p := session.Principal{UserID: uid, ActiveOrgID: o.ID}

	body := getPage(t, mux, f, "/orgs/acme", p)
	assert.NotContains(t, body, limitBlocked)
	assert.Contains(t, body, `href="/orgs/acme/projects/new"`)

	_, err = f.Projects.Create(setTenant(context.Background(), o.ID, uid), o.ID, "alpha", "Alpha")
	require.NoError(t, err)
	body = getPage(t, mux, f, "/orgs/acme", p)
	assert.Contains(t, body, limitBlocked)
	assertDescribedBy(t, body, "project-create-blocked")
	assert.Contains(t, body, "Acme can have 1 project on the Free plan.")
	assert.NotContains(t, body, `href="/orgs/acme/projects/new"`)
}

func assertDescribedBy(t *testing.T, body, id string) {
	t.Helper()
	assert.Contains(t, body, `aria-describedby="`+id+`"`, "the disabled button points at its reason")
	assert.Contains(t, body, `id="`+id+`"`, "the reason carries the id the button points at")
}
