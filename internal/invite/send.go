package invite

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/mailer"
	"altalune.id/openwa/nanoid"
)

// DefaultTTL is applied when SendRequest.TTL is zero.
const DefaultTTL = 7 * 24 * time.Hour

// TokenGenFunc mints a fresh raw token and its stored hash.
type TokenGenFunc = func() (raw, hash string, err error)

// SendRequest is the input to SendWorkflow.Execute.
type SendRequest struct {
	Email string
	Role  Role
	TTL   time.Duration
}

type memberLookup interface {
	MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*MembershipRef, error)
}

// SendWorkflow issues an invite: mints a token, persists the aggregate, and emails the raw token in an accept URL.
type SendWorkflow struct {
	invites    Store
	members    memberLookup
	uow        tenant.UnitOfWork
	limits     Limiter
	counter    MemberCounter
	audit      audit.Recording
	mailer     mailer.Mailer
	baseURL    string
	tokenGen   TokenGenFunc
	clock      func() time.Time
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	sent       SentLog
}

// SendOption configures a SendWorkflow.
type SendOption func(*SendWorkflow)

// WithTokenGen overrides the token generator (defaults to nanoid.NewInviteToken).
func WithTokenGen(gen TokenGenFunc) SendOption {
	return func(w *SendWorkflow) { w.tokenGen = gen }
}

// WithClock overrides the workflow clock (defaults to time.Now UTC).
func WithClock(clock func() time.Time) SendOption {
	return func(w *SendWorkflow) { w.clock = clock }
}

// NewSendWorkflow wires the workflow.
func NewSendWorkflow(invites Store, members memberLookup, mail mailer.Mailer, baseURL string, log *slog.Logger, unexpected apperror.UnexpectedFunc, opts ...SendOption) *SendWorkflow {
	w := &SendWorkflow{
		invites:    invites,
		members:    members,
		uow:        passthrough,
		mailer:     mail,
		baseURL:    strings.TrimRight(baseURL, "/"),
		tokenGen:   nanoid.NewInviteToken,
		clock:      func() time.Time { return time.Now().UTC() },
		log:        log,
		unexpected: unexpected,
	}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// Execute mints an invite, persists it, and emails the raw token.
func (w *SendWorkflow) Execute(ctx context.Context, req SendRequest) (*Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.Send.Execute")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
	)

	if !req.Role.IsValid() {
		return nil, &InvalidRoleError{Role: string(req.Role)}
	}
	if err := w.requireOwnerFor(ctx, tc, req.Role); err != nil {
		return nil, err
	}
	if _, err := normalizeEmail(req.Email); err != nil {
		return nil, err
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	raw, _, err := w.tokenGen()
	if err != nil {
		span.RecordError(err)
		return nil, w.unexpected(ctx, "invite.Send: tokenGen", fmt.Errorf("invite.Send: tokenGen: %w", err))
	}
	inv, err := New(NewParams{
		OrgID: tc.OrgID,
		Email: req.Email,
		Role:  req.Role,
		TTL:   ttl,
		Token: raw,
		Now:   w.clock(),
	})
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	err = w.uow(ctx, func(ctx context.Context) error {
		if err := w.checkSeats(ctx, tc.OrgID); err != nil {
			return err
		}
		if err := w.checkDaily(ctx); err != nil {
			return err
		}
		if err := w.checkPending(ctx, inv); err != nil {
			return err
		}
		return w.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
			if err := w.invites.Save(ctx, inv); err != nil {
				span.RecordError(err)
				return audit.Event{}, w.unexpected(ctx, "invite.Send: save", fmt.Errorf("invite.Send: save: %w", err),
					"invite_id", inv.ID)
			}
			return audit.Event{Action: "invite.sent", TargetKind: "invite", TargetID: inv.ID.String(), Detail: map[string]string{"email": inv.Email, "role": string(inv.Role)}}, nil
		})
	})
	if err != nil {
		return nil, err
	}

	msg := mailer.Message{
		To:      inv.Email,
		Subject: "You've been invited",
		TextBody: fmt.Sprintf(
			"Accept your invite:\n\n%s/invites/accept?token=%s\n\nExpires at %s.",
			w.baseURL, raw, inv.ExpiresAt.Format(time.RFC3339),
		),
	}
	if err := w.mailer.Send(ctx, msg); err != nil {
		span.RecordError(err)
		return nil, w.unexpected(ctx, "invite.Send: mail", fmt.Errorf("invite.Send: mail: %w", err),
			"invite_id", inv.ID)
	}
	span.SetAttributes(attribute.String("invite.id", inv.ID.String()))
	return inv, nil
}

// SECURITY: every surface sends through Execute, so this is the one place an owner invite is checked against the caller's own role.
func (w *SendWorkflow) requireOwnerFor(ctx context.Context, tc tenant.Context, role Role) error {
	if role != RoleOwner {
		return nil
	}
	m, err := w.members.MembershipOf(ctx, tc.OrgID, tc.UserID)
	if IsMembershipMissingError(err) {
		return &OwnerRequiredError{}
	}
	if err != nil {
		return w.unexpected(ctx, "invite.Send: caller membership", err, "org_id", tc.OrgID)
	}
	if m.Role != RoleOwner {
		return &OwnerRequiredError{}
	}
	return nil
}
