package user

import (
	"context"
	"time"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

// StaffDirectory names platform staff and the system org that holds their audit rows.
type StaffDirectory interface {
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
	SystemOrgID(ctx context.Context) (uuid.UUID, error)
}

type suspension struct {
	staff   StaffDirectory
	audit   audit.Recording
	contact string
}

// WithSuspension lets staff suspend users, recording each change under the system org; contact is shown to a suspended user.
func WithSuspension(staff StaffDirectory, rec audit.Recording, contact string) ServiceOption {
	return func(s *Service) { s.suspension = &suspension{staff: staff, audit: rec, contact: contact} }
}

// Suspend stops userID from signing in or acting anywhere. SECURITY: only staff may call it, and staff, the caller included, cannot be suspended.
func (s *Service) Suspend(ctx context.Context, userID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "user.Suspend")
	defer span.End()
	at := s.now()
	return s.setSuspended(ctx, userID, &at, "user.suspended")
}

// Unsuspend lets userID sign in and act again. SECURITY: only staff may call it.
func (s *Service) Unsuspend(ctx context.Context, userID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "user.Unsuspend")
	defer span.End()
	return s.setSuspended(ctx, userID, nil, "user.unsuspended")
}

// RequireActive refuses a suspended user with *SuspendedError.
func (s *Service) RequireActive(ctx context.Context, userID uuid.UUID) error {
	suspended, err := s.IsSuspended(ctx, userID)
	if err != nil {
		return err
	}
	if suspended {
		return &SuspendedError{Contact: s.contact()}
	}
	return nil
}

// IsSuspended reports whether userID is suspended.
func (s *Service) IsSuspended(ctx context.Context, userID uuid.UUID) (bool, error) {
	u, err := s.store.ByID(ctx, userID)
	if err != nil {
		if IsNotFoundError(err) {
			return false, err
		}
		return false, s.unexpected(ctx, "user.IsSuspended", err, "user_id", userID.String())
	}
	return u.SuspendedAt != nil, nil
}

// StampSignIn records that userID signed in now.
func (s *Service) StampSignIn(ctx context.Context, userID uuid.UUID) error {
	return s.store.StampSignIn(ctx, userID, s.now())
}

func (s *Service) contact() string {
	if s.suspension == nil {
		return ""
	}
	return s.suspension.contact
}

func (s *Service) setSuspended(ctx context.Context, userID uuid.UUID, at *time.Time, action string) error {
	sp := s.suspension
	if sp == nil {
		return &NotFoundError{ID: userID.String()}
	}
	caller := session.PrincipalFrom(ctx).UserID
	if caller == uuid.Nil {
		return &NotFoundError{ID: userID.String()}
	}
	sysID, err := sp.staff.SystemOrgID(ctx)
	if err != nil {
		return s.unexpected(ctx, "user.setSuspended: system org", err)
	}
	// SECURITY: both staff checks run in the write's unit of work, so a demotion between check and write cannot slip through.
	return sp.audit.Do(audit.AsStaff(tenant.Into(ctx, tenant.Context{OrgID: sysID, UserID: caller})), func(ctx context.Context) (audit.Event, error) {
		staff, err := s.isStaff(ctx, caller)
		if err != nil {
			return audit.Event{}, err
		}
		if !staff {
			return audit.Event{}, &NotFoundError{ID: userID.String()}
		}
		target, err := s.store.ByID(ctx, userID)
		if err != nil {
			if IsNotFoundError(err) {
				return audit.Event{}, err
			}
			return audit.Event{}, s.unexpected(ctx, "user.setSuspended: load", err, "user_id", userID.String())
		}
		if at != nil {
			protected, err := s.isStaff(ctx, userID)
			if err != nil {
				return audit.Event{}, err
			}
			if protected {
				return audit.Event{}, &StaffProtectedError{}
			}
		}
		if err := s.store.SetSuspended(ctx, userID, at); err != nil {
			return audit.Event{}, s.unexpected(ctx, "user.setSuspended: save", err, "user_id", userID.String())
		}
		return audit.Event{Action: action, TargetKind: "user", TargetID: userID.String(), Detail: map[string]string{"email": target.Email}}, nil
	})
}

func (s *Service) isStaff(ctx context.Context, userID uuid.UUID) (bool, error) {
	if userID == uuid.Nil {
		return false, nil
	}
	staff, err := s.suspension.staff.IsStaff(ctx, userID)
	if err != nil {
		return false, s.unexpected(ctx, "user.isStaff", err, "user_id", userID.String())
	}
	return staff, nil
}
