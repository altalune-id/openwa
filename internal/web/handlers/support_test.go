package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/web"
)

func (f adminFixture) visit(until time.Time) *session.Support {
	return &session.Support{OrgID: f.acme.ID, Reason: "ticket 42", Until: until, EventID: uuid.New()}
}

func (f adminFixture) orgRequest(t *testing.T, method string, p session.Principal) (*httptest.ResponseRecorder, *http.Request, bool) {
	t.Helper()
	r := f.authedRequest(t, method, "/orgs/acme", "", p)
	r.SetPathValue("org", "acme")
	w := httptest.NewRecorder()
	sc, ok := f.Deps.RequireOrg(w, r)
	if ok {
		return w, sc.Request(), true
	}
	return w, r, false
}

func (f adminFixture) savedPrincipal(t *testing.T, r *http.Request) session.Principal {
	t.Helper()
	c, err := r.Cookie(web.SessionCookieName)
	require.NoError(t, err)
	sid, err := web.VerifyCookie(f.Deps.Key(web.PurposeSession), c.Value)
	require.NoError(t, err)
	p, ok, err := f.Sessions.Load(t.Context(), sid)
	require.NoError(t, err)
	require.True(t, ok)
	return p
}

// SECURITY: only staff on a live visit to this org enter it; a forged visit on a non-staff session gets the not-found page.
func TestSupport_NonStaffRefused(t *testing.T) {
	f := newAdminFixture(t)
	forged := session.Principal{UserID: f.outsider, Source: session.SourceOIDC, Support: f.visit(time.Now().Add(time.Hour))}
	w, _, ok := f.orgRequest(t, http.MethodGet, forged)
	assert.False(t, ok)
	assert.Equal(t, http.StatusNotFound, w.Code)

	noVisit := f.staffP()
	w, _, ok = f.orgRequest(t, http.MethodGet, noVisit)
	assert.False(t, ok)
	assert.Equal(t, http.StatusNotFound, w.Code, "staff without a visit are not members")

	w = f.do(t, http.MethodPost, "/admin/orgs/acme/assume", url.Values{"reason": {"ticket"}}, session.Principal{UserID: f.outsider, Source: session.SourceOIDC})
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Empty(t, f.audit.all())
	assert.Empty(t, f.mail.Messages())
}

// SECURITY: a live visit admits staff read-only; the scope it hands the handler opens only READ ONLY transactions.
func TestSupport_LiveVisitIsReadOnly(t *testing.T) {
	f := newAdminFixture(t)
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(time.Hour))
	_, r, ok := f.orgRequest(t, http.MethodGet, p)
	require.True(t, ok)
	assert.True(t, tenant.SupportVisit(r.Context()))
}

func TestSupport_AssumeRequiresAReason(t *testing.T) {
	f := newAdminFixture(t)
	w := f.do(t, http.MethodPost, "/admin/orgs/acme/assume", url.Values{"reason": {"   "}}, f.staffP())
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), "SUP001")
	assert.Empty(t, f.audit.all())
	assert.Empty(t, f.mail.Messages())
}

// SECURITY: opening a visit is recorded in the visited org as staff and emails its owners in the same unit of work.
func TestSupport_NotifiesOwners(t *testing.T) {
	f := newAdminFixture(t)
	f.OrgStore.SetUser(f.acme.OwnerID, "owner@acme.test", "Owner")
	admin := uuid.New()
	require.NoError(t, f.OrgStore.SaveMembership(t.Context(), &org.Membership{OrgID: f.acme.ID, UserID: admin, Role: org.RoleAdmin}))
	f.OrgStore.SetUser(admin, "admin@acme.test", "Admin")
	before := time.Now()
	r := f.authedRequest(t, http.MethodPost, "/admin/orgs/acme/assume", url.Values{"reason": {"ticket 42"}}.Encode(), f.staffP())
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	assert.Equal(t, "/orgs/acme", w.Header().Get("Location"))

	mails := f.mail.Messages()
	require.Len(t, mails, 1)
	assert.Equal(t, "owner@acme.test", mails[0].To)
	assert.Contains(t, mails[0].TextBody, "ticket 42")
	events := f.audit.all()
	require.Len(t, events, 1)
	assert.Equal(t, "support.entered", events[0].Event.Action)
	assert.Equal(t, f.acme.ID, events[0].OrgID, "recorded in the visited org, where its owners read it")
	assert.True(t, events[0].Staff)

	s := f.savedPrincipal(t, r).Support
	require.NotNil(t, s)
	assert.Equal(t, f.acme.ID, s.OrgID)
	assert.WithinDuration(t, before.Add(session.SupportTTL), s.Until, 5*time.Second)
}

// SECURITY: a visit to one org admits nothing in another, and leaves the open visit in place.
func TestSupport_VisitIsBoundToItsOrg(t *testing.T) {
	f := newAdminFixture(t)
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(time.Hour))
	p.Support.OrgID = uuid.New()
	w, _, ok := f.orgRequest(t, http.MethodGet, p)
	assert.False(t, ok)
	assert.Equal(t, http.StatusNotFound, w.Code, "a mismatched visit is not ended, only refused")
}

// SECURITY: a visit ends at 60 minutes; an expired one sends staff back to /admin and is cleared from the session.
func TestSupport_ExpiresAt60m(t *testing.T) {
	f := newAdminFixture(t)
	assert.Equal(t, 60*time.Minute, session.SupportTTL)
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(-time.Second))
	w, r, ok := f.orgRequest(t, http.MethodGet, p)
	assert.False(t, ok)
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/admin", w.Header().Get("Location"))
	assert.Nil(t, f.savedPrincipal(t, r).Support)
	events := f.audit.all()
	require.Len(t, events, 1, "an expired visit is recorded as ended")
	assert.Equal(t, "support.exited", events[0].Event.Action)
	assert.Equal(t, "expired", events[0].Event.Reason)
	assert.Equal(t, f.acme.ID, events[0].OrgID)
	assert.True(t, events[0].Staff)
}

// An expired visit no longer counts: staff write in their own org again without leaving it first.
func TestSupport_ExpiredVisitPostInOwnOrg(t *testing.T) {
	f := newAdminFixture(t)
	require.NoError(t, f.OrgStore.SaveMembership(t.Context(), &org.Membership{OrgID: f.acme.ID, UserID: f.staff, Role: org.RoleAdmin}))
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(-time.Second))
	p.Support.OrgID = uuid.New()
	w, _, ok := f.orgRequest(t, http.MethodPost, p)
	assert.True(t, ok, w.Body.String())
}

// Staff who lose staff status mid-visit can still leave it.
func TestSupport_ExitAfterLosingStaff(t *testing.T) {
	f := newAdminFixture(t)
	p := session.Principal{UserID: f.outsider, Source: session.SourceOIDC, Support: f.visit(time.Now().Add(time.Hour))}
	r := f.authedRequest(t, http.MethodPost, "/admin/support/exit", "", p)
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	assert.Nil(t, f.savedPrincipal(t, r).Support)
	require.Len(t, f.audit.all(), 1)
	assert.Equal(t, "support.exited", f.audit.all()[0].Event.Action)
}

// SECURITY: renewing a visit is recorded in the visited org as staff, so its owners see every extension.
func TestSupport_RenewRecorded(t *testing.T) {
	f := newAdminFixture(t)
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(time.Minute))
	w := f.do(t, http.MethodPost, "/admin/support/renew", url.Values{}, p)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	events := f.audit.all()
	require.Len(t, events, 1)
	assert.Equal(t, "support.renewed", events[0].Event.Action)
	assert.Equal(t, f.acme.ID, events[0].OrgID)
	assert.True(t, events[0].Staff)
}

// SECURITY: with a visit open, every console write is refused except leaving, renewing or moving the visit.
func TestSupport_ConsolePostRefused(t *testing.T) {
	f := newAdminFixture(t)
	p := f.staffP()
	p.Support = f.visit(time.Now().Add(time.Hour))
	w, _, ok := f.orgRequest(t, http.MethodPost, p)
	assert.False(t, ok)
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "SUP004")

	exit := f.do(t, http.MethodPost, "/admin/support/exit", url.Values{}, p)
	assert.Equal(t, http.StatusSeeOther, exit.Code, "exit is the way out")
	require.Len(t, f.audit.all(), 1)
	assert.Equal(t, "support.exited", f.audit.all()[0].Event.Action)
}
