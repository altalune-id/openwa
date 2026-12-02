package handlers

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web"
	"altalune.id/openwa/internal/web/templates"
)

type adminDirectory interface {
	AdminListOrgs(ctx context.Context) ([]user.AdminOrg, error)
	AdminListUsers(ctx context.Context) ([]user.AdminUser, error)
	ByEmail(ctx context.Context, email string) (*user.User, error)
}

type adminSuspender interface {
	Suspend(ctx context.Context, userID uuid.UUID) error
	Unsuspend(ctx context.Context, userID uuid.UUID) error
}

// AdminDeps is what /admin needs beyond Deps.
type AdminDeps struct {
	Directory adminDirectory
	Limits    limits.Store
	Suspender adminSuspender
	// Mail queues the owners' notice in the same transaction as the visit's audit entry.
	Mail supportMail
}

// AdminHandler owns /admin, the platform staff console.
type AdminHandler struct {
	Deps
	AdminDeps
}

// NewAdminHandler wires the handler.
func NewAdminHandler(d Deps, a AdminDeps) *AdminHandler {
	return &AdminHandler{Deps: d, AdminDeps: a}
}

// Register wires the /admin routes onto the mux.
func (h *AdminHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /admin", h.GetOrgs)
	mux.HandleFunc("GET /admin/users", h.GetUsers)
	mux.HandleFunc("GET /admin/orgs/{org}", h.GetOrg)
	mux.HandleFunc("POST /admin/orgs/{org}/assume", h.PostAssume)
	mux.HandleFunc("POST /admin/support/renew", h.PostRenew)
	mux.HandleFunc("POST /admin/support/exit", h.PostExit)
	mux.HandleFunc("GET /admin/limits", h.GetLimits)
	mux.HandleFunc("POST /admin/limits", h.PostPlanLimit)
	mux.HandleFunc("POST /admin/limits/overrides", h.PostOverride)
	mux.HandleFunc("POST /admin/limits/overrides/delete", h.PostDeleteOverride)
	mux.HandleFunc("POST /admin/users/{user}/suspend", h.PostSuspend)
	mux.HandleFunc("POST /admin/users/{user}/unsuspend", h.PostUnsuspend)
}

// PostSuspend stops a user from signing in or acting anywhere.
func (h *AdminHandler) PostSuspend(w http.ResponseWriter, r *http.Request) {
	h.setSuspended(w, r, h.Suspender.Suspend)
}

// PostUnsuspend lets a suspended user back in.
func (h *AdminHandler) PostUnsuspend(w http.ResponseWriter, r *http.Request) {
	h.setSuspended(w, r, h.Suspender.Unsuspend)
}

// SECURITY: the service checks staff again from the principal on ctx and refuses to suspend staff or the caller.
func (h *AdminHandler) setSuspended(w http.ResponseWriter, r *http.Request, apply func(ctx context.Context, userID uuid.UUID) error) {
	p, _, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("user"))
	if err != nil {
		h.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", err)
		return
	}
	err = apply(session.PrincipalInto(r.Context(), p), id)
	switch {
	case err == nil:
		http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/admin/users"), http.StatusSeeOther)
	case user.IsStaffProtectedError(err):
		h.ErrorPage(w, r, http.StatusConflict, pageTitle(r, "error.forbidden_title"), (&user.StaffProtectedError{}).ToAppError().Message(), err)
	case user.IsNotFoundError(err):
		h.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", err)
	default:
		h.failed(w, r, "suspend", err)
	}
}

func (h *AdminHandler) layout(r *http.Request) web.LayoutData {
	return h.Layout(r, pageTitle(r, "admin.title"), web.ActiveNav{})
}

func (h *AdminHandler) failed(w http.ResponseWriter, r *http.Request, msg string, err error) {
	h.LogErr("web admin: "+msg, err)
	h.ErrorPageKey(w, r, http.StatusInternalServerError, "error.load_failed", err)
}

// GetOrgs lists every org with its counts.
func (h *AdminHandler) GetOrgs(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.RequireStaff(w, r); !ok {
		return
	}
	orgs, err := h.Directory.AdminListOrgs(r.Context())
	if err != nil {
		h.failed(w, r, "list orgs", err)
		return
	}
	rows := make([]templates.AdminOrgRow, 0, len(orgs))
	for _, o := range orgs {
		rows = append(rows, templates.AdminOrgRow{Slug: o.Slug, Name: o.Name, Plan: o.Plan, Members: o.MemberCount,
			Projects: o.ProjectCount, Devices: o.DeviceCount, CreatedAt: o.CreatedAt, LastActive: o.LastActive})
	}
	Render(w, r, templates.AdminOrgsLayout(h.layout(r), rows))
}

// GetUsers lists every user with sign-in and suspension state.
func (h *AdminHandler) GetUsers(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.RequireStaff(w, r); !ok {
		return
	}
	users, err := h.Directory.AdminListUsers(r.Context())
	if err != nil {
		h.failed(w, r, "list users", err)
		return
	}
	rows := make([]templates.AdminUserRow, 0, len(users))
	for _, u := range users {
		rows = append(rows, templates.AdminUserRow{ID: u.ID.String(), Email: u.Email, Name: u.Name, CreatedAt: u.CreatedAt,
			LastSignIn: u.LastSignInAt, Suspended: u.SuspendedAt, Orgs: u.OrgCount})
	}
	Render(w, r, templates.AdminUsersLayout(h.layout(r), rows))
}

// GetOrg shows one org's projects.
func (h *AdminHandler) GetOrg(w http.ResponseWriter, r *http.Request) {
	p, _, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	o, err := h.Orgs.BySlug(r.Context(), r.PathValue("org"))
	if err != nil {
		h.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", err)
		return
	}
	projects, err := h.Projects.List(tenant.Into(r.Context(), tenant.Context{OrgID: o.ID, UserID: p.UserID}), o.ID)
	if err != nil {
		h.failed(w, r, "list projects", err)
		return
	}
	v := templates.AdminOrgView{Slug: o.Slug, Name: o.Name}
	for _, pr := range projects {
		v.Projects = append(v.Projects, pr.Name)
	}
	Render(w, r, templates.AdminOrgLayout(h.layout(r), v))
}

// GetLimits shows the plan limits and every override.
func (h *AdminHandler) GetLimits(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := h.RequireStaff(w, r); !ok {
		return
	}
	ctx := r.Context()
	plan, err := h.Limits.ListPlan(ctx, limits.DefaultPlan)
	if err != nil {
		h.failed(w, r, "list plan limits", err)
		return
	}
	overrides, err := h.Limits.ListOverrides(ctx)
	if err != nil {
		h.failed(w, r, "list overrides", err)
		return
	}
	tr := i18n.TranslatorFrom(ctx)
	v := templates.AdminLimitsView{Plan: limits.DefaultPlan}
	for _, def := range limits.Catalogue() {
		row := templates.AdminLimitRow{Key: string(def.Key), Subject: string(def.Subject), Default: formatLimit(tr, h.defaultFor(def))}
		if i := slices.IndexFunc(plan, func(e limits.PlanEntry) bool { return e.Key == def.Key }); i >= 0 {
			row.Value = formatLimit(tr, plan[i].Value)
		}
		v.Rows = append(v.Rows, row)
	}
	for _, o := range overrides {
		v.Overrides = append(v.Overrides, templates.AdminOverrideRow{Key: string(o.Key), Kind: string(o.Subject.Kind),
			ID: o.Subject.ID.String(), Subject: h.subjectName(ctx, o.Subject), Value: formatLimit(tr, o.Value)})
	}
	Render(w, r, templates.AdminLimitsLayout(h.layout(r), v))
}

func (h *AdminHandler) defaultFor(def limits.Def) int64 {
	if h.Cfg.Mode == config.ModeCloud {
		return def.Cloud
	}
	return def.SelfHosted
}

func (h *AdminHandler) subjectName(ctx context.Context, sub limits.Subject) string {
	if sub.Kind == limits.SubjectOrg {
		if o, err := h.Orgs.ByID(ctx, sub.ID); err == nil {
			return o.Slug
		}
	}
	return sub.ID.String()
}

//i18n:use admin_limits.unlimited

func formatLimit(tr *i18n.Translator, v int64) string {
	if v == limits.Unlimited {
		return tr.T("admin_limits.unlimited")
	}
	return strconv.FormatInt(v, 10)
}

func parseLimit(raw string) (int64, bool) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "unlimited" {
		return limits.Unlimited, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	return v, err == nil && v >= 0
}

//i18n:use admin_limits.error_value
//i18n:use admin_limits.error_key
//i18n:use admin_limits.error_subject

func (h *AdminHandler) badLimit(w http.ResponseWriter, r *http.Request, key string, args ...any) {
	h.ErrorPage(w, r, http.StatusBadRequest, pageTitle(r, "error.bad_request_title"), i18n.TranslatorFrom(r.Context()).T(key, args...))
}

func (h *AdminHandler) limitDef(w http.ResponseWriter, r *http.Request) (limits.Def, bool) {
	key := r.PostFormValue("key")
	def, ok := limits.Lookup(limits.Key(key))
	if !ok {
		h.badLimit(w, r, "admin_limits.error_key", "Key", key)
	}
	return def, ok
}

// PostPlanLimit sets the default plan's value for a key, or clears it when the value is empty.
func (h *AdminHandler) PostPlanLimit(w http.ResponseWriter, r *http.Request) {
	p, _, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	def, ok := h.limitDef(w, r)
	if !ok {
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("value"))
	if raw == "" {
		e := audit.Event{Action: "limit.plan_cleared", TargetKind: "plan", TargetID: limits.DefaultPlan,
			Detail: map[string]string{"plan": limits.DefaultPlan, "key": string(def.Key)}}
		h.auditedLimit(w, r, p, e, func(ctx context.Context) error { return h.Limits.ClearPlan(ctx, limits.DefaultPlan, def.Key) })
		return
	}
	v, ok := parseLimit(raw)
	if !ok {
		h.badLimit(w, r, "admin_limits.error_value")
		return
	}
	e := audit.Event{Action: "limit.plan_set", TargetKind: "plan", TargetID: limits.DefaultPlan,
		Detail: map[string]string{"plan": limits.DefaultPlan, "key": string(def.Key), "value": strconv.FormatInt(v, 10)}}
	h.auditedLimit(w, r, p, e, func(ctx context.Context) error {
		return h.Limits.SetPlan(ctx, limits.DefaultPlan, def.Key, v, p.UserID)
	})
}

// PostOverride gives one org, user or project its own value for a key.
func (h *AdminHandler) PostOverride(w http.ResponseWriter, r *http.Request) {
	p, _, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	def, ok := h.limitDef(w, r)
	if !ok {
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("subject"))
	sub, name, ok := h.resolveSubject(r.Context(), def.Subject, raw)
	if !ok {
		h.badLimit(w, r, "admin_limits.error_subject", "Kind", string(def.Subject), "Subject", raw)
		return
	}
	v, ok := parseLimit(r.PostFormValue("value"))
	if !ok {
		h.badLimit(w, r, "admin_limits.error_value")
		return
	}
	e := audit.Event{Action: "limit.override_set", TargetKind: string(sub.Kind), TargetID: sub.ID.String(),
		Detail: map[string]string{"name": name, "subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(def.Key), "value": strconv.FormatInt(v, 10)}}
	h.auditedLimit(w, r, p, e, func(ctx context.Context) error { return h.Limits.SetOverride(ctx, sub, def.Key, v, p.UserID) })
}

// NOTE: a project override names the project by id and is not checked against the projects table.
func (h *AdminHandler) resolveSubject(ctx context.Context, kind limits.SubjectKind, raw string) (limits.Subject, string, bool) {
	switch kind {
	case limits.SubjectOrg:
		o, err := h.Orgs.BySlug(ctx, raw)
		if err != nil {
			return limits.Subject{}, "", false
		}
		return limits.Subject{Kind: kind, ID: o.ID}, o.Name, true
	case limits.SubjectUser:
		u, err := h.Directory.ByEmail(ctx, strings.ToLower(raw))
		if err != nil {
			return limits.Subject{}, "", false
		}
		return limits.Subject{Kind: kind, ID: u.ID}, u.Email, true
	case limits.SubjectProject:
		id, err := uuid.Parse(raw)
		if err != nil {
			return limits.Subject{}, "", false
		}
		return limits.Subject{Kind: kind, ID: id}, id.String(), true
	}
	return limits.Subject{}, "", false
}

// PostDeleteOverride removes one override, reverting the subject to its plan.
func (h *AdminHandler) PostDeleteOverride(w http.ResponseWriter, r *http.Request) {
	p, _, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	def, ok := h.limitDef(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PostFormValue("id"))
	if err != nil || limits.SubjectKind(r.PostFormValue("kind")) != def.Subject {
		h.badLimit(w, r, "admin_limits.error_subject", "Kind", string(def.Subject), "Subject", r.PostFormValue("id"))
		return
	}
	sub := limits.Subject{Kind: def.Subject, ID: id}
	e := audit.Event{Action: "limit.override_deleted", TargetKind: string(sub.Kind), TargetID: sub.ID.String(),
		Detail: map[string]string{"subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(def.Key)}}
	h.auditedLimit(w, r, p, e, func(ctx context.Context) error { return h.Limits.DeleteOverride(ctx, sub, def.Key) })
}

// SECURITY: every limit change and its event commit together in the system org, so no change goes unrecorded.
func (h *AdminHandler) auditedLimit(w http.ResponseWriter, r *http.Request, p session.Principal, e audit.Event, write func(ctx context.Context) error) {
	sys, err := h.Orgs.SystemOrg(r.Context())
	if err != nil {
		h.failed(w, r, "system org", err)
		return
	}
	ctx := audit.AsStaff(session.PrincipalInto(tenant.Into(r.Context(), tenant.Context{OrgID: sys.ID, UserID: p.UserID}), p))
	err = h.Audit.Do(ctx, func(ctx context.Context) (audit.Event, error) { return e, write(ctx) })
	if err != nil {
		h.failed(w, r, "change limit", err)
		return
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/admin/limits"), http.StatusSeeOther)
}

// RequireStaff loads the caller's session and admits platform staff only. SECURITY: anyone else, signed out included, gets a 404, so /admin reveals nothing.
func (d Deps) RequireStaff(w http.ResponseWriter, r *http.Request) (session.Principal, string, bool) {
	p, sid, ok := d.LoadSession(r)
	if !ok || p.UserID == uuid.Nil {
		d.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", nil)
		return session.Principal{}, "", false
	}
	staff, err := d.Orgs.IsStaff(r.Context(), p.UserID)
	if err != nil || !staff {
		d.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", err)
		return session.Principal{}, "", false
	}
	return p, sid, true
}
