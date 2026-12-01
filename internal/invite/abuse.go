package invite

import (
	"context"
	"time"

	"altalune.id/openwa/internal/platform/ratelimit"
)

// DailyCap is how many invites one org may send in any 24 hours.
const DailyCap = 50

const dailyWindow = 24 * time.Hour

// SentLog counts the org on ctx's audit events of action since a time, with the oldest one's time.
type SentLog interface {
	CountSince(ctx context.Context, action string, since time.Time) (int, time.Time, error)
}

// WithSendCap holds Send to DailyCap per org, counted from the audit log.
func WithSendCap(log SentLog) SendOption {
	return func(w *SendWorkflow) { w.sent = log }
}

// SECURITY: counts invite.sent events, not rows, because a revoke deletes the row and would otherwise refund the budget.
func (w *SendWorkflow) checkDaily(ctx context.Context) error {
	if w.sent == nil {
		return nil
	}
	now := w.clock()
	n, oldest, err := w.sent.CountSince(ctx, "invite.sent", now.Add(-dailyWindow))
	if err != nil {
		return w.unexpected(ctx, "invite.Send: count sent", err)
	}
	if n < DailyCap {
		return nil
	}
	w.log.WarnContext(ctx, "ratelimit: refused", "rule", "invite-daily", "subject", "org")
	return &ratelimit.LimitedError{Rule: "invite-daily", RetryAfter: max(time.Second, oldest.Add(dailyWindow).Sub(now))}
}

// SECURITY: one pending invite per address and org; an expired one gives way, a live one refuses.
func (w *SendWorkflow) checkPending(ctx context.Context, inv *Invite) error {
	pending, err := w.invites.ListPending(ctx, inv.OrgID)
	if err != nil {
		return w.unexpected(ctx, "invite.Send: list pending", err, "org_id", inv.OrgID)
	}
	now := w.clock()
	for _, p := range pending {
		if p.Email != inv.Email {
			continue
		}
		if !p.IsExpired(now) {
			return &AlreadyInvitedError{}
		}
		if err := w.invites.Delete(ctx, p.ID); err != nil {
			return w.unexpected(ctx, "invite.Send: drop expired", err, "invite_id", p.ID)
		}
	}
	return nil
}
