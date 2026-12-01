package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web"
	"altalune.id/openwa/internal/web/templates"
)

// OrgScope is the org an org-scoped route acts on, with a request already carrying the tenant scope.
type OrgScope struct {
	principal session.Principal
	sid       string
	org       *org.Org
	req       *http.Request
}

// ProjectScope is the org and project a project-scoped route acts on, with a request already carrying both scopes.
type ProjectScope struct {
	principal session.Principal
	sid       string
	org       *org.Org
	project   *project.Project
	req       *http.Request
}

// RequireOrg resolves the org the path names, gating membership before anything reads its rows. SECURITY: the slug is attacker-supplied and RLS cannot gate it, so this membership check is the only thing separating one org's members from another's rows.
func (d Deps) RequireOrg(w http.ResponseWriter, r *http.Request) (OrgScope, bool) {
	return d.RequireOrgFrom(w, r, func(r *http.Request) string { return r.PathValue("org") })
}

// RequireOrgFrom is RequireOrg for a route that names its org elsewhere, such as a form field; slug is read only once the caller is signed in.
func (d Deps) RequireOrgFrom(w http.ResponseWriter, r *http.Request, slug func(*http.Request) string) (OrgScope, bool) {
	p, sid, ok := d.RequireSignedIn(w, r)
	if !ok {
		return OrgScope{}, false
	}
	o, r, ok := d.OrgScopeFor(w, r, p, slug(r))
	if !ok {
		return OrgScope{}, false
	}
	return OrgScope{principal: p, sid: sid, org: o, req: r}, true
}

// RequireSignedIn loads the caller's session, redirecting to login when there is none.
func (d Deps) RequireSignedIn(w http.ResponseWriter, r *http.Request) (session.Principal, string, bool) {
	p, sid, ok := d.loadSession(r)
	if !ok || p.UserID == uuid.Nil {
		http.Redirect(w, r, ResolveReturnTo(d.Cfg.HTTP.BasePath, "/login"), http.StatusSeeOther)
		return session.Principal{}, "", false
	}
	if d.Users != nil {
		if err := d.requireActive(r, p.UserID); err != nil {
			d.refuseInactive(w, r, err)
			return session.Principal{}, "", false
		}
	}
	if p.Support != nil && p.Support.Live(p.Support.OrgID, time.Now()) && !readMethod(r) && !supportWriteAllowed(r) {
		d.refuseReadOnly(w, r)
		return session.Principal{}, "", false
	}
	return p, sid, true
}

func readMethod(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// SECURITY: leaving is the only write a signed-in route allows while a visit is open; renewing and moving a visit go through RequireStaff.
func supportWriteAllowed(r *http.Request) bool {
	return r.Pattern == "POST /admin/support/exit"
}

//i18n:use support.read_only_title
//i18n:use support.read_only_body

func (d Deps) refuseReadOnly(w http.ResponseWriter, r *http.Request) {
	d.ErrorPage(w, r, http.StatusForbidden, pageTitle(r, "support.read_only_title"), pageTitle(r, "support.read_only_body"), &tenant.ReadOnlyError{})
}

// SECURITY: a non-member enters an org only on a live support visit to that org, only while still staff, and only to read.
func (d Deps) admitSupport(w http.ResponseWriter, r *http.Request, p session.Principal, o *org.Org, cause error) bool {
	if p.Support == nil || p.Support.OrgID != o.ID {
		d.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", cause)
		return false
	}
	if !p.Support.Live(o.ID, time.Now()) {
		d.endSupport(w, r)
		return false
	}
	staff, err := d.Orgs.IsStaff(r.Context(), p.UserID)
	if err != nil || !staff {
		d.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", cause)
		return false
	}
	if !readMethod(r) {
		d.refuseReadOnly(w, r)
		return false
	}
	return true
}

func (d Deps) endSupport(w http.ResponseWriter, r *http.Request) {
	if p, sid, ok := d.LoadSession(r); ok && p.Support != nil {
		if err := d.exitVisit(r.Context(), p, "expired"); err != nil {
			d.LogErr("support: record expired visit", err)
		}
		p.Support = nil
		if err := d.UpdateSession(r, sid, p); err != nil {
			d.LogErr("support: clear expired visit", err)
		}
	}
	http.Redirect(w, r, ResolveReturnTo(d.Cfg.HTTP.BasePath, "/admin"), http.StatusSeeOther)
}

// SECURITY: a suspended user keeps the session, so an unsuspend restores it, but reaches no page that needs one.
func (d Deps) refuseInactive(w http.ResponseWriter, r *http.Request, err error) {
	if user.IsNotFoundError(err) {
		http.Redirect(w, r, ResolveReturnTo(d.Cfg.HTTP.BasePath, "/login"), http.StatusSeeOther)
		return
	}
	if !user.IsSuspendedError(err) {
		d.LogErr("web session: suspension check", err)
		d.ErrorPageKey(w, r, http.StatusServiceUnavailable, "error.load_failed", err)
		return
	}
	d.renderSuspended(w, r, err)
}

func (d Deps) renderSuspended(w http.ResponseWriter, r *http.Request, err error) {
	base := d.errorBase(r, "")
	base.Title = base.Tr("user.suspended_title")
	msg := ""
	if contact := d.Cfg.Compliance.ContactEmail; contact != "" {
		msg = base.Tr("user.suspended_message", "Contact", contact)
	}
	if web.IsHTMXRequest(r) {
		d.ErrorPage(w, r, http.StatusForbidden, base.Title, msg, err)
		return
	}
	RenderStatus(w, r, http.StatusForbidden, templates.SuspendedLayout(base, msg))
}

// MemberOrgScopes returns an OrgScope for every org the caller belongs to. SECURITY: org.Service.List joins the caller's memberships, so every org here is one the caller is a member of right now.
func (d Deps) MemberOrgScopes(r *http.Request, p session.Principal, sid string) ([]OrgScope, error) {
	orgs, err := d.Orgs.List(r.Context(), p.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]OrgScope, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, OrgScope{principal: p, sid: sid, org: o, req: orgScopedRequest(r, p, o)})
	}
	return out, nil
}

func orgScopedRequest(r *http.Request, p session.Principal, o *org.Org) *http.Request {
	return r.WithContext(orgScopedCtx(r.Context(), p, o))
}

func orgScopedCtx(ctx context.Context, p session.Principal, o *org.Org) context.Context {
	return tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: p.UserID})
}

// RequireProject resolves the org and project the path names, gating org membership before the project is looked up. SECURITY: membership is org-level by design, so this admits ANY project in an org the caller belongs to — see ../../../docs/multitenancy/request-scope.md.
func (d Deps) RequireProject(w http.ResponseWriter, r *http.Request) (ProjectScope, bool) {
	sc, ok := d.RequireOrg(w, r)
	if !ok {
		return ProjectScope{}, false
	}
	proj, req, ok := d.ProjectScopeFor(w, sc.req, sc.org.ID, sc.req.PathValue("project"))
	if !ok {
		return ProjectScope{}, false
	}
	return ProjectScope{principal: sc.principal, sid: sc.sid, org: sc.org, project: proj, req: req}, true
}

func (d Deps) rememberProject(sc ProjectScope) {
	if tenant.SupportVisit(sc.req.Context()) {
		return
	}
	p := sc.principal
	if p.ActiveOrgID == sc.org.ID && p.ActiveProjectID == sc.project.ID && p.LastProjectID == sc.project.ID {
		return
	}
	updated := p
	updated.ActiveOrgID, updated.ActiveProjectID, updated.LastProjectID = sc.org.ID, sc.project.ID, sc.project.ID
	if d.Users != nil && p.LastProjectID != sc.project.ID {
		if err := d.Users.SetLastProject(sc.req.Context(), p.UserID, sc.project.ID); err != nil {
			d.LogErr("web project: remember last project", err)
		}
	}
	if err := d.UpdateSession(sc.req, sc.sid, updated); err != nil {
		d.LogErr("web project: update session", err)
	}
}

// SECURITY: the remembered project counts only when the store finds it inside one of orgs, the caller's current memberships, so a stale or foreign id never names a target.
func (d Deps) lastProject(ctx context.Context, p session.Principal, orgs []*org.Org) (*org.Org, *project.Project) {
	if p.LastProjectID == uuid.Nil || d.Projects == nil {
		return nil, nil
	}
	for _, o := range orgs {
		pr, err := d.Projects.ByID(orgScopedCtx(ctx, p, o), p.LastProjectID)
		if err != nil {
			if !project.IsNotFoundError(err) {
				d.LogErr("web project: last project", err)
			}
			continue
		}
		if pr.OrgID == o.ID {
			return o, pr
		}
	}
	return nil, nil
}

// SECURITY: project configuration writes need an org owner or admin; a failed lookup refuses.
func (d Deps) canManageProject(sc ProjectScope) bool {
	return d.isManager(sc.req, sc.org, sc.principal)
}

func (d Deps) isManager(r *http.Request, o *org.Org, p session.Principal) bool {
	ok, err := d.Orgs.IsManager(r.Context(), o.ID, p.UserID)
	return err == nil && ok
}

//i18n:use common.managers_only
func (d Deps) requireManager(w http.ResponseWriter, sc ProjectScope) bool {
	return d.requireManagerOf(w, sc.req, sc.org, sc.principal)
}

func (d Deps) requireOrgManager(w http.ResponseWriter, sc OrgScope) bool {
	return d.requireManagerOf(w, sc.req, sc.org, sc.principal)
}

// SECURITY: the one manager gate for console writes; a failed lookup refuses.
func (d Deps) requireManagerOf(w http.ResponseWriter, r *http.Request, o *org.Org, p session.Principal) bool {
	if d.isManager(r, o, p) {
		return true
	}
	d.ErrorPageKey(w, r, http.StatusForbidden, "error.managers_only", nil)
	return false
}
