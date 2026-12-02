package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web/handlers"
)

type suspendCall struct {
	Caller, Target uuid.UUID
	Suspend        bool
}

type fakeSuspender struct {
	mu    sync.Mutex
	calls []suspendCall
	err   error
}

func (s *fakeSuspender) record(ctx context.Context, id uuid.UUID, suspend bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, suspendCall{Caller: session.PrincipalFrom(ctx).UserID, Target: id, Suspend: suspend})
	return s.err
}

func (s *fakeSuspender) Suspend(ctx context.Context, id uuid.UUID) error {
	return s.record(ctx, id, true)
}

func (s *fakeSuspender) Unsuspend(ctx context.Context, id uuid.UUID) error {
	return s.record(ctx, id, false)
}

type auditedEvent struct {
	OrgID uuid.UUID
	Event audit.Event
	Staff bool
}

type auditSink struct {
	mu     sync.Mutex
	events []auditedEvent
}

func (a *auditSink) Do(ctx context.Context, write func(ctx context.Context) (audit.Event, error)) error {
	e, err := write(ctx)
	if err != nil {
		return err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, auditedEvent{OrgID: tc.OrgID, Event: e, Staff: audit.IsStaff(ctx)})
	return nil
}

func (a *auditSink) all() []auditedEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]auditedEvent(nil), a.events...)
}

func (a *auditSink) actions() []string {
	var out []string
	for _, e := range a.all() {
		out = append(out, e.Event.Action)
	}
	return out
}

type adminFixture struct {
	*handlerFixture
	staff, outsider uuid.UUID
	sys, acme       *org.Org
	suspender       *fakeSuspender
	audit           *auditSink
	limits          *fakes.Limits
	mail            *fakes.MailQueue
	mux             *http.ServeMux
}

func newAdminFixture(t *testing.T) adminFixture {
	t.Helper()
	f := newFixture(t)
	caps := capabilities.Capabilities{SupportAccess: true, OrgCreation: true}
	f.Orgs = org.NewService(f.OrgStore, caps, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork)
	f.Deps.Orgs = f.Orgs
	sink := &auditSink{}
	f.Deps.Audit = sink
	ctx := context.Background()
	staff, outsider := uuid.New(), uuid.New()
	sys := &org.Org{ID: uuid.New(), Slug: "ops", Name: "Ops", System: true, OwnerID: staff, CreatedAt: time.Now()}
	require.NoError(t, f.OrgStore.Save(ctx, sys))
	require.NoError(t, f.OrgStore.SaveMembership(ctx, &org.Membership{OrgID: sys.ID, UserID: staff, Role: org.RoleOwner}))
	acme, err := f.Orgs.Create(ctx, org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: uuid.New()})
	require.NoError(t, err)
	a := adminFixture{handlerFixture: f, staff: staff, outsider: outsider, sys: sys, acme: acme,
		suspender: &fakeSuspender{}, audit: sink, limits: fakes.NewLimits(), mail: &fakes.MailQueue{}, mux: http.NewServeMux()}
	handlers.NewAdminHandler(f.Deps, handlers.AdminDeps{
		Directory: f.UserStore,
		Limits:    a.limits,
		Suspender: a.suspender,
		Mail:      a.mail,
	}).Register(a.mux)
	return a
}

func (f adminFixture) do(t *testing.T, method, target string, form url.Values, p session.Principal) *httptest.ResponseRecorder {
	t.Helper()
	body := ""
	if form != nil {
		body = form.Encode()
	}
	r := f.authedRequest(t, method, target, body, p)
	r = r.WithContext(i18n.TranslatorInto(r.Context(), i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.EnUS)))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	return w
}

func (f adminFixture) staffP() session.Principal {
	return session.Principal{UserID: f.staff, Email: "ops@example.com", Source: session.SourceOIDC}
}

func adminRoutes() [][2]string {
	return [][2]string{
		{http.MethodGet, "/admin"},
		{http.MethodGet, "/admin/users"},
		{http.MethodGet, "/admin/orgs/acme"},
		{http.MethodGet, "/admin/limits"},
		{http.MethodPost, "/admin/limits"},
		{http.MethodPost, "/admin/limits/overrides"},
		{http.MethodPost, "/admin/limits/overrides/delete"},
		{http.MethodPost, "/admin/users/" + uuid.NewString() + "/suspend"},
		{http.MethodPost, "/admin/users/" + uuid.NewString() + "/unsuspend"},
		{http.MethodPost, "/admin/orgs/acme/assume"},
		{http.MethodPost, "/admin/support/renew"},
		{http.MethodPost, "/admin/support/exit"},
	}
}

func TestAdmin_NotFoundForNonStaff(t *testing.T) {
	f := newAdminFixture(t)
	form := url.Values{"key": {"org.projects"}, "value": {"1"}, "subject": {"acme"}}
	for _, rt := range adminRoutes() {
		t.Run(rt[0]+" "+rt[1], func(t *testing.T) {
			outsider := session.Principal{UserID: f.outsider, Source: session.SourceOIDC}
			recs, calls := len(f.audit.all()), len(f.suspender.calls)
			w := f.do(t, rt[0], rt[1], form, outsider)
			assert.Equal(t, http.StatusNotFound, w.Code, "non-staff learn nothing about /admin")
			assert.Len(t, f.audit.all(), recs, "a refused caller writes nothing")
			assert.Len(t, f.suspender.calls, calls)

			w = f.do(t, rt[0], rt[1], form, f.staffP())
			assert.NotEqual(t, http.StatusNotFound, w.Code, "staff reach the route")
		})
	}
}

func TestAdmin_StaffPagesRender(t *testing.T) {
	f := newAdminFixture(t)
	_, err := f.Projects.Create(tenant.Into(context.Background(), tenant.Context{OrgID: f.acme.ID, UserID: f.acme.OwnerID}), f.acme.ID, "alpha", "Alpha Project")
	require.NoError(t, err)
	for _, path := range []string{"/admin", "/admin/users", "/admin/orgs/acme", "/admin/limits"} {
		w := f.do(t, http.MethodGet, path, nil, f.staffP())
		assert.Equal(t, http.StatusOK, w.Code, "%s: %s", path, w.Body.String())
	}
	w := f.do(t, http.MethodGet, "/admin/orgs/acme", nil, f.staffP())
	assert.Contains(t, w.Body.String(), "Alpha Project", "one org's projects")
}

func TestAdminLimits_SetClearDelete(t *testing.T) {
	f := newAdminFixture(t)
	ctx := context.Background()
	staff := f.staffP()
	w := f.do(t, http.MethodPost, "/admin/limits", url.Values{"key": {"org.projects"}, "value": {"7"}}, staff)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	plan, err := f.limits.ListPlan(ctx, limits.DefaultPlan)
	require.NoError(t, err)
	assert.Equal(t, []limits.PlanEntry{{Plan: limits.DefaultPlan, Key: limits.OrgProjects, Value: 7}}, plan)
	w = f.do(t, http.MethodPost, "/admin/limits", url.Values{"key": {"org.projects"}, "value": {""}}, staff)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	plan, err = f.limits.ListPlan(ctx, limits.DefaultPlan)
	require.NoError(t, err)
	assert.Empty(t, plan, "an empty value clears the plan row")
	w = f.do(t, http.MethodPost, "/admin/limits/overrides", url.Values{"key": {"org.projects"}, "subject": {"acme"}, "value": {"unlimited"}}, staff)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	ovs, err := f.limits.ListOverrides(ctx)
	require.NoError(t, err)
	assert.Equal(t, []limits.Override{{Subject: limits.Subject{Kind: limits.SubjectOrg, ID: f.acme.ID}, Key: limits.OrgProjects, Value: limits.Unlimited}}, ovs)
	w = f.do(t, http.MethodPost, "/admin/limits/overrides/delete",
		url.Values{"key": {"org.projects"}, "kind": {"org"}, "id": {f.acme.ID.String()}}, staff)
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	ovs, err = f.limits.ListOverrides(ctx)
	require.NoError(t, err)
	assert.Empty(t, ovs)
	assert.Equal(t, []string{"limit.plan_set", "limit.plan_cleared", "limit.override_set", "limit.override_deleted"}, f.audit.actions())
	for _, e := range f.audit.all() {
		assert.Equal(t, f.sys.ID, e.OrgID, "limit changes are recorded under the system org")
		assert.True(t, e.Staff, "an /admin write names its operator as staff")
	}
	t.Run("refusals", func(t *testing.T) {
		for name, form := range map[string]url.Values{
			"unknown key":      {"key": {"no.such"}, "value": {"1"}},
			"bad value":        {"key": {"org.projects"}, "value": {"lots"}},
			"negative value":   {"key": {"org.projects"}, "value": {"-5"}},
			"unknown org slug": {"key": {"org.projects"}, "subject": {"nope"}, "value": {"1"}},
		} {
			path := "/admin/limits"
			if form.Has("subject") {
				path = "/admin/limits/overrides"
			}
			w := f.do(t, http.MethodPost, path, form, staff)
			assert.Equal(t, http.StatusBadRequest, w.Code, name)
		}
		assert.Len(t, f.audit.all(), 4, "a refused change records nothing")
	})
}

func TestAdmin_SuspendAndUnsuspend(t *testing.T) {
	f := newAdminFixture(t)
	target := uuid.New()
	w := f.do(t, http.MethodPost, "/admin/users/"+target.String()+"/suspend", url.Values{}, f.staffP())
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	assert.Equal(t, "/admin/users", w.Header().Get("Location"))
	w = f.do(t, http.MethodPost, "/admin/users/"+target.String()+"/unsuspend", url.Values{}, f.staffP())
	require.Equal(t, http.StatusSeeOther, w.Code, w.Body.String())
	assert.Equal(t, []suspendCall{{f.staff, target, true}, {f.staff, target, false}}, f.suspender.calls,
		"the service sees the staff caller, which it checks again")
	t.Run("staff are protected", func(t *testing.T) {
		f.suspender.err = &user.StaffProtectedError{}
		w := f.do(t, http.MethodPost, "/admin/users/"+f.staff.String()+"/suspend", url.Values{}, f.staffP())
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "USR009")
	})
	t.Run("bad id", func(t *testing.T) {
		w := f.do(t, http.MethodPost, "/admin/users/nope/suspend", url.Values{}, f.staffP())
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

// SECURITY: a signed-out visitor gets the same 404 as a member, so /admin does not reveal itself with a login redirect.
func TestAdmin_SignedOutGets404(t *testing.T) {
	f := newAdminFixture(t)
	for _, rt := range adminRoutes() {
		r := httptest.NewRequest(rt[0], rt[1], nil)
		w := httptest.NewRecorder()
		f.mux.ServeHTTP(w, r)
		assert.Equal(t, http.StatusNotFound, w.Code, rt[0]+" "+rt[1])
	}
}
