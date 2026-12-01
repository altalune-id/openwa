package user

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/tenant"
)

const (
	// PolicyModeSelfhosted binds every user to the singleton org.
	PolicyModeSelfhosted = "selfhosted"
	// PolicyModeCloud routes uninvited users to /signup/complete instead of creating a personal org.
	PolicyModeCloud = "cloud"
)

// Policy carries the deployment-mode inputs OnboardWorkflow needs.
type Policy struct {
	Mode string
}

type orgStore interface {
	SystemOrg(ctx context.Context) (*OrgRef, error)
	ByID(ctx context.Context, id uuid.UUID) (*OrgRef, error)
	Save(ctx context.Context, o *OrgRef) error
	ListForUser(ctx context.Context, userID uuid.UUID) ([]*OrgRef, error)
	MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*MembershipRef, error)
	SaveMembership(ctx context.Context, m *MembershipRef) error
}

type projectStore interface {
	BySlug(ctx context.Context, orgID uuid.UUID, slug string) (*ProjectRef, error)
	Save(ctx context.Context, p *ProjectRef) error
	ListByOrg(ctx context.Context, orgID uuid.UUID) ([]*ProjectRef, error)
}

type inviteStore interface {
	ListByOrg(ctx context.Context, orgID uuid.UUID) ([]*InviteRef, error)
	ListPendingForEmail(ctx context.Context, email string) ([]*InviteRef, error)
	Save(ctx context.Context, inv *InviteRef) error
}

// OrgRef is the projection of the org aggregate consumed by OnboardWorkflow.
type OrgRef struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	OwnerID   uuid.UUID
	CreatedAt time.Time
	System    bool
}

// MembershipRef is the projection of a membership record.
type MembershipRef struct {
	OrgID  uuid.UUID
	UserID uuid.UUID
	Role   string
}

// ProjectRef is the projection of a project record.
type ProjectRef struct {
	ID        uuid.UUID
	OrgID     uuid.UUID
	Slug      string
	Name      string
	CreatedAt time.Time
}

// InviteRef is the projection of an invite record.
type InviteRef struct {
	ID         uuid.UUID
	OrgID      uuid.UUID
	Email      string
	Role       string
	ExpiresAt  time.Time
	AcceptedAt *time.Time
}

// PendingInvite is a live invite for a signed-in email, with the inviting org's name.
type PendingInvite struct {
	ID      uuid.UUID
	OrgName string
	Role    string
}

// OnboardResult reports the org and project the caller should switch into.
type OnboardResult struct {
	OrgID     uuid.UUID
	ProjectID uuid.UUID
}

// OnboardWorkflow resolves the active org (+ project) for a freshly authenticated user.
type OnboardWorkflow struct {
	users      Store
	orgs       orgStore
	projects   projectStore
	invites    inviteStore
	policy     Policy
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	uow        tenant.UnitOfWork
	now        func() time.Time
	joins      JoinLimiter
	counter    limits.MemberCounter
	audit      audit.Recording
}

// WithOnboardAudit records each membership an accepted invite makes.
func WithOnboardAudit(r audit.Recording) OnboardOption {
	return func(w *OnboardWorkflow) { w.audit = r }
}

// JoinLimiter refuses a join past the person's org-membership limit or the org's seats.
type JoinLimiter interface {
	CheckJoin(ctx context.Context, c limits.MemberCounter, userID, orgID uuid.UUID, orgName string) error
}

// OnboardOption configures an OnboardWorkflow.
type OnboardOption func(*OnboardWorkflow)

// WithJoinLimits holds every accepted invite to the join limits.
func WithJoinLimits(l JoinLimiter, c limits.MemberCounter) OnboardOption {
	return func(w *OnboardWorkflow) { w.joins, w.counter = l, c }
}

// NewOnboardWorkflow constructs an OnboardWorkflow with typed dependencies.
func NewOnboardWorkflow(
	users Store,
	orgs orgStore,
	projects projectStore,
	invites inviteStore,
	policy Policy,
	log *slog.Logger,
	unexpected apperror.UnexpectedFunc,
	uow tenant.UnitOfWork,
	opts ...OnboardOption,
) *OnboardWorkflow {
	w := &OnboardWorkflow{
		users:      users,
		orgs:       orgs,
		projects:   projects,
		invites:    invites,
		policy:     policy,
		log:        log,
		unexpected: unexpected,
		uow:        uow,
		now:        func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// Onboard resolves (orgID, projectID) for the given user under the workflow's policy.
func (w *OnboardWorkflow) Onboard(ctx context.Context, userID uuid.UUID, userEmail string) (OnboardResult, error) {
	ctx, span := tracer.Start(ctx, "user.Onboard")
	defer span.End()
	switch w.policy.Mode {
	case PolicyModeSelfhosted:
		return w.onboardSelfhosted(ctx, userID, userEmail)
	case PolicyModeCloud:
		return w.onboardCloud(ctx, userID, userEmail)
	default:
		return OnboardResult{}, fmt.Errorf("user: unknown policy mode %q", w.policy.Mode)
	}
}

func (w *OnboardWorkflow) onboardSelfhosted(ctx context.Context, userID uuid.UUID, userEmail string) (OnboardResult, error) {
	o, err := w.orgs.SystemOrg(ctx)
	if err != nil {
		if IsSingletonOrgMissingError(err) {
			return OnboardResult{}, &SignupRequiredError{UserID: userID.String(), Email: userEmail}
		}
		return OnboardResult{}, w.unexpected(ctx, "user.Onboard: singleton org lookup", err)
	}

	if _, mErr := w.orgs.MembershipOf(tenant.WithOrg(ctx, o.ID), o.ID, userID); mErr == nil {
		projectID, err := w.pickProject(ctx, o.ID)
		if err != nil {
			return OnboardResult{}, err
		}
		return OnboardResult{OrgID: o.ID, ProjectID: projectID}, nil
	}

	inv, err := w.findPendingInvite(ctx, o.ID, userEmail)
	if err != nil {
		return OnboardResult{}, err
	}
	if inv == nil {
		return OnboardResult{}, &NotInvitedError{Email: userEmail}
	}

	if err := w.acceptInvite(ctx, userID, inv); err != nil {
		return OnboardResult{}, err
	}
	projectID, err := w.pickProject(ctx, o.ID)
	if err != nil {
		return OnboardResult{}, err
	}
	return OnboardResult{OrgID: o.ID, ProjectID: projectID}, nil
}

func (w *OnboardWorkflow) onboardCloud(ctx context.Context, userID uuid.UUID, userEmail string) (OnboardResult, error) {
	memberships, err := w.orgs.ListForUser(ctx, userID)
	if err != nil {
		return OnboardResult{}, w.unexpected(ctx, "user.Onboard: list memberships", err)
	}
	if len(memberships) > 0 {
		projectID, err := w.pickProject(ctx, memberships[0].ID)
		if err != nil {
			return OnboardResult{}, err
		}
		return OnboardResult{OrgID: memberships[0].ID, ProjectID: projectID}, nil
	}
	inv, err := w.findAnyPendingInvite(ctx, userEmail)
	if err != nil {
		return OnboardResult{}, err
	}
	if inv == nil {
		return OnboardResult{}, &SignupRequiredError{UserID: userID.String(), Email: userEmail}
	}
	if err := w.acceptInvite(ctx, userID, inv); err != nil {
		if limits.IsReachedError(err) {
			return OnboardResult{}, &SignupRequiredError{UserID: userID.String(), Email: userEmail}
		}
		return OnboardResult{}, err
	}
	projectID, err := w.pickProject(ctx, inv.OrgID)
	if err != nil {
		return OnboardResult{}, err
	}
	return OnboardResult{OrgID: inv.OrgID, ProjectID: projectID}, nil
}

// SECURITY: an existing membership stays untouched; overwriting it would let an invite demote an owner.
func (w *OnboardWorkflow) acceptInvite(ctx context.Context, userID uuid.UUID, inv *InviteRef) error {
	return w.uow(tenant.Into(ctx, tenant.Context{OrgID: inv.OrgID, UserID: userID}), func(ctx context.Context) error {
		_, err := w.orgs.MembershipOf(ctx, inv.OrgID, userID)
		if err != nil && !IsMembershipMissingError(err) {
			return w.unexpected(ctx, "user.Onboard: membership lookup", err)
		}
		if err != nil {
			if err := w.checkJoin(ctx, userID, inv.OrgID); err != nil {
				return err
			}
			m := &MembershipRef{OrgID: inv.OrgID, UserID: userID, Role: inv.Role}
			err := w.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
				if err := w.orgs.SaveMembership(ctx, m); err != nil {
					return audit.Event{}, w.unexpected(ctx, "user.Onboard: save membership", err)
				}
				return audit.Event{Action: "member.joined", TargetKind: "user", TargetID: userID.String(), Detail: map[string]string{"role": inv.Role}}, nil
			})
			if err != nil {
				return err
			}
		}
		now := w.now()
		inv.AcceptedAt = &now
		if err := w.invites.Save(ctx, inv); err != nil {
			return w.unexpected(ctx, "user.Onboard: accept invite", err)
		}
		return nil
	})
}

func (w *OnboardWorkflow) checkJoin(ctx context.Context, userID, orgID uuid.UUID) error {
	if w.joins == nil {
		return nil
	}
	o, err := w.orgs.ByID(ctx, orgID)
	if err != nil {
		return w.unexpected(ctx, "user.Onboard: org lookup", err)
	}
	err = w.joins.CheckJoin(ctx, w.counter, userID, orgID, o.Name)
	if err != nil && !limits.IsReachedError(err) {
		return w.unexpected(ctx, "user.Onboard: join limits", err)
	}
	return err
}

func (w *OnboardWorkflow) findAnyPendingInvite(ctx context.Context, userEmail string) (*InviteRef, error) {
	live, err := w.liveInvites(ctx, userEmail)
	if err != nil || len(live) == 0 {
		return nil, err
	}
	return live[0], nil
}

func (w *OnboardWorkflow) liveInvites(ctx context.Context, userEmail string) ([]*InviteRef, error) {
	e := strings.ToLower(strings.TrimSpace(userEmail))
	list, err := w.invites.ListPendingForEmail(ctx, e)
	if err != nil {
		return nil, w.unexpected(ctx, "user.Onboard: list invites for email", err)
	}
	now := w.now()
	live := make([]*InviteRef, 0, len(list))
	for _, inv := range list {
		if inv.AcceptedAt != nil || now.After(inv.ExpiresAt) {
			continue
		}
		live = append(live, inv)
	}
	return live, nil
}

// SECURITY: the caller is mid-login and holds no tenant scope yet, so bind to the org being joined.
func (w *OnboardWorkflow) pickProject(ctx context.Context, orgID uuid.UUID) (uuid.UUID, error) {
	list, err := w.projects.ListByOrg(tenant.WithOrg(ctx, orgID), orgID)
	if err != nil {
		return uuid.Nil, w.unexpected(ctx, "user.Onboard: list projects", err)
	}
	if len(list) == 0 {
		return uuid.Nil, nil
	}
	return list[0].ID, nil
}

// SECURITY: as pickProject — no tenant scope exists until the org is chosen.
func (w *OnboardWorkflow) findPendingInvite(ctx context.Context, orgID uuid.UUID, userEmail string) (*InviteRef, error) {
	list, err := w.invites.ListByOrg(tenant.WithOrg(ctx, orgID), orgID)
	if err != nil {
		return nil, w.unexpected(ctx, "user.Onboard: list invites", err)
	}
	e := strings.ToLower(strings.TrimSpace(userEmail))
	now := w.now()
	for _, inv := range list {
		if inv.AcceptedAt != nil {
			continue
		}
		if now.After(inv.ExpiresAt) {
			continue
		}
		if strings.EqualFold(inv.Email, e) {
			return inv, nil
		}
	}
	return nil, nil
}

// SlugFromEmail derives a URL-safe slug from an email address, falling back to fallback when empty.
func SlugFromEmail(email, fallback string) string {
	local := email
	if at := strings.IndexByte(email, '@'); at > 0 {
		local = email[:at]
	}
	local = strings.ToLower(strings.TrimSpace(local))
	var b strings.Builder
	for _, r := range local {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '.' || r == '_' || r == '-' || r == '+':
			b.WriteByte('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	if s == "" {
		return fallback
	}
	return s
}

// PendingInvites lists the live invites addressed to email, oldest first.
func (w *OnboardWorkflow) PendingInvites(ctx context.Context, email string) ([]PendingInvite, error) {
	live, err := w.liveInvites(ctx, email)
	if err != nil {
		return nil, err
	}
	out := make([]PendingInvite, 0, len(live))
	for _, inv := range live {
		o, err := w.orgs.ByID(tenant.WithOrg(ctx, inv.OrgID), inv.OrgID)
		if err != nil {
			return nil, w.unexpected(ctx, "user.PendingInvites: org lookup", err, "org_id", inv.OrgID)
		}
		out = append(out, PendingInvite{ID: inv.ID, OrgName: o.Name, Role: inv.Role})
	}
	return out, nil
}

// AcceptPending accepts inviteID for userID when it is a live invite addressed to email.
func (w *OnboardWorkflow) AcceptPending(ctx context.Context, userID uuid.UUID, email string, inviteID uuid.UUID) (OnboardResult, error) {
	live, err := w.liveInvites(ctx, email)
	if err != nil {
		return OnboardResult{}, err
	}
	idx := slices.IndexFunc(live, func(inv *InviteRef) bool { return inv.ID == inviteID })
	if idx < 0 {
		return OnboardResult{}, &NotInvitedError{Email: email}
	}
	inv := live[idx]
	if err := w.acceptInvite(ctx, userID, inv); err != nil {
		return OnboardResult{}, err
	}
	projectID, err := w.pickProject(ctx, inv.OrgID)
	if err != nil {
		return OnboardResult{}, err
	}
	return OnboardResult{OrgID: inv.OrgID, ProjectID: projectID}, nil
}
