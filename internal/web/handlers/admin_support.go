package handlers

import (
	"cmp"
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/web"
	"altalune.id/openwa/mailer"
)

const supportReasonMax = 500

type supportMail interface {
	Enqueue(ctx context.Context, m mailer.Message) (uuid.UUID, error)
}

//i18n:use support.reason_required

// PostAssume opens a read-only, counts-only support visit to the org, ending any open one first.
func (h *AdminHandler) PostAssume(w http.ResponseWriter, r *http.Request) {
	p, sid, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	o, err := h.Orgs.BySlug(r.Context(), r.PathValue("org"))
	if err != nil {
		h.ErrorPageKey(w, r, http.StatusNotFound, "error.not_found", err)
		return
	}
	member, err := h.isMember(r, p, o)
	if err != nil {
		h.failed(w, r, "check membership", err)
		return
	}
	if member {
		http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/orgs/"+o.Slug), http.StatusSeeOther)
		return
	}
	reason := strings.TrimSpace(r.PostFormValue("reason"))
	if reason == "" {
		h.ErrorPage(w, r, http.StatusBadRequest, pageTitle(r, "error.bad_request_title"), pageTitle(r, "support.reason_required"), &tenant.SupportReasonRequiredError{})
		return
	}
	reason = truncateRunes(reason, supportReasonMax)
	if err := h.exitVisit(r.Context(), p, ""); err != nil {
		h.failed(w, r, "exit previous visit", err)
		return
	}
	now := time.Now()
	p.Support = &session.Support{OrgID: o.ID, Reason: reason, Until: now.Add(session.SupportTTL), EventID: uuid.New()}
	err = h.inOrg(r.Context(), p, o.ID, func(ctx context.Context) (audit.Event, error) {
		if err := h.notifyOwners(ctx, o, p, now); err != nil {
			return audit.Event{}, err
		}
		return audit.Event{Action: "support.entered", TargetKind: "org", TargetID: o.ID.String(), Reason: reason}, nil
	})
	if err != nil {
		h.failed(w, r, "record support visit", err)
		return
	}
	if err := h.UpdateSession(r, sid, p); err != nil {
		h.failed(w, r, "save support visit", err)
		return
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/orgs/"+o.Slug), http.StatusSeeOther)
}

// PostRenew extends the open visit by another SupportTTL.
func (h *AdminHandler) PostRenew(w http.ResponseWriter, r *http.Request) {
	p, sid, ok := h.RequireStaff(w, r)
	if !ok {
		return
	}
	now := time.Now()
	if p.Support == nil || !p.Support.Live(p.Support.OrgID, now) {
		h.endSupport(w, r)
		return
	}
	p.Support.Until = now.Add(session.SupportTTL)
	err := h.inOrg(r.Context(), p, p.Support.OrgID, func(context.Context) (audit.Event, error) {
		return audit.Event{Action: "support.renewed", TargetKind: "org", TargetID: p.Support.OrgID.String(), Reason: p.Support.Reason}, nil
	})
	if err != nil {
		h.failed(w, r, "record support renewal", err)
		return
	}
	if err := h.UpdateSession(r, sid, p); err != nil {
		h.failed(w, r, "renew support visit", err)
		return
	}
	dest := web.Path(h.Cfg.HTTP.BasePath, cmp.Or(SanitizeReturnTo(r.PostFormValue("return_to")), "/admin"))
	http.Redirect(w, r, dest, http.StatusSeeOther) //nolint:gosec // G710: SanitizeReturnTo keeps only a same-origin path, else /admin
}

// PostExit ends the open visit and records it. NOTE: a session holding a visit needs only to be signed in, so staff who lost the role can still leave.
func (h *AdminHandler) PostExit(w http.ResponseWriter, r *http.Request) {
	gate := h.RequireStaff
	if p, _, ok := h.LoadSession(r); ok && p.Support != nil {
		gate = h.RequireSignedIn
	}
	p, sid, ok := gate(w, r)
	if !ok {
		return
	}
	if err := h.exitVisit(r.Context(), p, ""); err != nil {
		h.failed(w, r, "exit support visit", err)
		return
	}
	p.Support = nil
	if err := h.UpdateSession(r, sid, p); err != nil {
		h.failed(w, r, "save support exit", err)
		return
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/admin"), http.StatusSeeOther)
}

func (h *AdminHandler) isMember(r *http.Request, p session.Principal, o *org.Org) (bool, error) {
	_, err := h.Orgs.MembershipOf(orgScopedRequest(r, p, o).Context(), o.ID, p.UserID)
	if err == nil {
		return true, nil
	}
	if org.IsMembershipMissingError(err) || org.IsNotFoundError(err) {
		return false, nil
	}
	return false, err
}

// SECURITY: the visit's audit entry is written in the visited org, where its owners read it, and is marked as staff.
func (d Deps) inOrg(ctx context.Context, p session.Principal, orgID uuid.UUID, write func(ctx context.Context) (audit.Event, error)) error {
	ctx = audit.AsStaff(session.PrincipalInto(tenant.Into(ctx, tenant.Context{OrgID: orgID, UserID: p.UserID}), p))
	return d.Audit.Do(ctx, write)
}

func (d Deps) exitVisit(ctx context.Context, p session.Principal, reason string) error {
	if p.Support == nil {
		return nil
	}
	reason = cmp.Or(reason, p.Support.Reason)
	return d.inOrg(ctx, p, p.Support.OrgID, func(context.Context) (audit.Event, error) {
		return audit.Event{Action: "support.exited", TargetKind: "org", TargetID: p.Support.OrgID.String(), Reason: reason}, nil
	})
}

//i18n:use support.mail_subject
//i18n:use support.mail_body

func (h *AdminHandler) notifyOwners(ctx context.Context, o *org.Org, p session.Principal, at time.Time) error {
	if h.Mail == nil {
		return nil
	}
	members, err := h.Orgs.ListMemberProfiles(ctx, o.ID)
	if err != nil {
		return err
	}
	brand := cmp.Or(h.Cfg.Brand.Name, "GOpenWA")
	activity := strings.TrimRight(h.Cfg.HTTP.BaseURL, "/") + web.Path(h.Cfg.HTTP.BasePath, "/orgs/"+o.Slug+"/activity")
	for _, m := range members {
		if m.System || m.Role != org.RoleOwner || m.Email == "" {
			continue
		}
		tr := h.mailTranslator(m.Locale)
		msg := mailer.Message{
			To:      m.Email,
			Subject: tr.T("support.mail_subject", "Brand", brand, "Org", o.Name),
			TextBody: tr.T("support.mail_body", "Brand", brand, "Staff", p.Email, "Org", o.Name, "At", at.UTC().Format("2006-01-02 15:04 UTC"),
				"Reason", p.Support.Reason, "Activity", activity, "Contact", h.Cfg.Compliance.ContactEmail),
		}
		if _, err := h.Mail.Enqueue(ctx, msg); err != nil {
			return err
		}
	}
	return nil
}

//nolint:gochecknoglobals // the embedded locale bundle, built once and read-only.
var mailBundle = sync.OnceValue(func() *i18n.Bundle { return i18n.NewEmbeddedBundle(i18n.EnUS) })

func (h *AdminHandler) mailTranslator(locale string) *i18n.Translator {
	bundle := h.I18n
	if bundle == nil {
		bundle = mailBundle()
	}
	loc, err := bundle.Parse(locale)
	if err != nil {
		loc = i18n.EnUS
	}
	return bundle.For(loc)
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// SECURITY: the banner and the visited org's switcher entry show only while the visit is live; the visit itself is re-checked on every request by OrgScopeFor.
func (d Deps) applySupport(ctx context.Context, base *web.LayoutData, p session.Principal, pinned uuid.UUID) {
	s := p.Support
	if s == nil || !s.Live(s.OrgID, time.Now()) || d.Orgs == nil {
		return
	}
	o, err := d.Orgs.ByID(ctx, s.OrgID)
	if err != nil {
		d.LogErr("layout: support org", err)
		return
	}
	base.Support = &web.SupportBanner{OrgName: o.Name, OrgSlug: o.Slug, Reason: s.Reason, Until: s.Until}
	if pinned == o.ID {
		base.ActiveOrg = &web.ActiveOrg{ID: o.ID.String(), Slug: o.Slug, Name: o.Name}
	}
}
