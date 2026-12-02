package invite

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/tenant"
)

// Limiter locks a subject's row and refuses a create past its limit.
type Limiter interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
	Effective(ctx context.Context, key limits.Key, sub limits.Subject) (int64, error)
	CheckJoin(ctx context.Context, c limits.MemberCounter, userID, orgID uuid.UUID, orgName string) error
}

// MemberCounter counts what the membership limits measure.
type MemberCounter = limits.MemberCounter

// Seats is an org's seat use: members plus pending unexpired invites against the org.members limit.
type Seats struct {
	Used    int64
	Max     int64
	Pending int64
}

// Unlimited reports whether the org has no seat limit.
func (s Seats) Unlimited() bool { return s.Max == limits.Unlimited }

// WithSendUnitOfWork saves each invite in a unit of work, under the org's seat lock.
func WithSendUnitOfWork(uow tenant.UnitOfWork) SendOption {
	return func(w *SendWorkflow) { w.uow = uow }
}

// WithSendLimits holds Send to the org's seats: members plus pending unexpired invites.
func WithSendLimits(l Limiter, c MemberCounter) SendOption {
	return func(w *SendWorkflow) { w.limits, w.counter = l, c }
}

// WithAcceptLimits holds Accept to the acceptor's org-membership limit and the org's seats.
func WithAcceptLimits(l Limiter, c MemberCounter) AcceptOption {
	return func(w *AcceptWorkflow) { w.limits, w.counter = l, c }
}

func passthrough(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

func (w *SendWorkflow) checkSeats(ctx context.Context, orgID uuid.UUID) error {
	if w.limits == nil {
		return nil
	}
	sub := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := w.limits.Lock(ctx, sub); err != nil {
		return w.unexpected(ctx, "invite.Send: limit lock", err, "org_id", orgID)
	}
	members, err := w.counter.CountMembers(ctx, orgID)
	if err != nil {
		return w.unexpected(ctx, "invite.Send: count members", err, "org_id", orgID)
	}
	pending, err := w.invites.ListPending(ctx, orgID)
	if err != nil {
		return w.unexpected(ctx, "invite.Send: count pending", err, "org_id", orgID)
	}
	open := countUnexpired(pending, w.clock())
	err = w.limits.Check(ctx, limits.OrgMembers, sub, members+open)
	if re, ok := errors.AsType[*limits.ReachedError](err); ok {
		re.Pending = open
	}
	return err
}

// Seats reports orgID's seat use for the invites page; Max is limits.Unlimited when no limit applies.
func (w *SendWorkflow) Seats(ctx context.Context, orgID uuid.UUID) (Seats, error) {
	if w.limits == nil {
		return Seats{Max: limits.Unlimited}, nil
	}
	sub := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	maxSeats, err := w.limits.Effective(ctx, limits.OrgMembers, sub)
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: limit", err, "org_id", orgID)
	}
	members, err := w.counter.CountMembers(ctx, orgID)
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: count members", err, "org_id", orgID)
	}
	pending, err := w.invites.ListPending(ctx, orgID)
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: count pending", err, "org_id", orgID)
	}
	open := countUnexpired(pending, w.clock())
	return Seats{Used: members + open, Max: maxSeats, Pending: open}, nil
}

func countUnexpired(invites []*Invite, now time.Time) int64 {
	var n int64
	for _, inv := range invites {
		if inv.UsedAt == nil && inv.ExpiresAt.After(now) {
			n++
		}
	}
	return n
}

// WithSendAudit records each sent invite in the unit of work that saves it.
func WithSendAudit(r audit.Recording) SendOption {
	return func(w *SendWorkflow) { w.audit = r }
}

// WithAcceptAudit records each new membership an accepted invite makes.
func WithAcceptAudit(r audit.Recording) AcceptOption {
	return func(w *AcceptWorkflow) { w.audit = r }
}
