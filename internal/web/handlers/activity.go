package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/web"
	"altalune.id/openwa/internal/web/templates"
)

const activityPageSize = 50

type activityLister interface {
	List(ctx context.Context, f audit.Filter) ([]audit.Entry, error)
}

// ActivityHandler owns /orgs/{org}/activity.
type ActivityHandler struct {
	Deps
	Audit activityLister
}

// NewActivityHandler wires the handler.
func NewActivityHandler(d Deps, orgs *org.Service, rec activityLister) *ActivityHandler {
	d.Orgs = orgs
	return &ActivityHandler{Deps: d, Audit: rec}
}

// Register wires the activity route onto the mux.
func (h *ActivityHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /orgs/{org}/activity", h.GetList)
}

// GetList renders the org's audit entries, newest first. SECURITY: a member who is not an owner or admin gets the same 404 as a missing page.
func (h *ActivityHandler) GetList(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	r = sc.req
	manager, err := h.Orgs.IsManager(r.Context(), sc.org.ID, sc.principal.UserID)
	if err != nil {
		h.LogErr("web activity: manager check", err)
		h.ErrorPageKey(w, r, http.StatusInternalServerError, "error.load_failed", err)
		return
	}
	if !manager {
		h.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", nil)
		return
	}
	filter := audit.Filter{Limit: activityPageSize}
	if raw := r.URL.Query().Get("before"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			h.ErrorPageKey(w, r, http.StatusBadRequest, "error.bad_request", err)
			return
		}
		filter.Before = t
	}
	if raw := r.URL.Query().Get("before_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			h.ErrorPageKey(w, r, http.StatusBadRequest, "error.bad_request", err)
			return
		}
		filter.BeforeID = id
	}
	entries, err := h.Audit.List(r.Context(), filter)
	if err != nil {
		h.LogErr("web activity: list", err)
		h.ErrorPageKey(w, r, http.StatusInternalServerError, "error.load_failed", err)
		return
	}
	v := templates.ActivityView{Rows: activityRows(i18n.TranslatorFrom(r.Context()), entries)}
	if len(entries) == activityPageSize {
		last := entries[len(entries)-1]
		q := url.Values{"before": {last.OccurredAt.UTC().Format(time.RFC3339Nano)}, "before_id": {last.ID.String()}}
		v.NextHref = web.Path(h.Cfg.HTTP.BasePath, "/orgs/"+sc.org.Slug+"/activity") + "?" + q.Encode()
	}
	Render(w, r, templates.ActivityLayout(h.LayoutForOrg(r, pageTitle(r, "activity.title"), sc.org.Slug, "activity"), v))
}

//i18n:use activity.action.*
//i18n:use activity.target.*
//i18n:use activity.limit.*
//i18n:use activity.limit_unlimited

func activityRows(tr *i18n.Translator, entries []audit.Entry) []templates.ActivityRow {
	out := make([]templates.ActivityRow, 0, len(entries))
	for _, e := range entries {
		row := templates.ActivityRow{
			Actor:      e.ActorEmail,
			ActorKind:  string(e.ActorKind),
			Action:     translatedOr(tr, "activity.action."+e.Action, e.Action),
			Target:     activityTarget(tr, e),
			Reason:     e.Reason,
			OccurredAt: e.OccurredAt,
		}
		if k := e.Detail["key"]; k != "" {
			row.LimitKey, row.LimitValue = activityLimitKey(k), activityLimitValue(e.Detail["value"])
		}
		out = append(out, row)
	}
	return out
}

// SECURITY: never falls back to TargetID, so a raw id never reaches the page.
func activityTarget(tr *i18n.Translator, e audit.Entry) string {
	if e.Detail["key"] != "" {
		return ""
	}
	for _, k := range []string{"email", "name", "to_name", "url"} {
		if v := e.Detail[k]; v != "" {
			return v
		}
	}
	if e.TargetKind == "" {
		return ""
	}
	return translatedOr(tr, "activity.target."+e.TargetKind, e.TargetKind)
}

func activityLimitKey(key string) string {
	return "activity.limit." + strings.ReplaceAll(key, ".", "_")
}

func activityLimitValue(v string) string {
	if v == strconv.FormatInt(limits.Unlimited, 10) {
		return "unlimited"
	}
	return v
}

func translatedOr(tr *i18n.Translator, key, fallback string) string {
	if v := tr.T(key); v != key {
		return v
	}
	return fallback
}
