package limits

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
)

// Service resolves and enforces limits.
type Service struct {
	store   Store
	mode    config.Mode
	contact string
}

// Option configures a Service.
type Option func(*Service)

// WithContact names the address a cloud refusal tells the user to write to.
func WithContact(email string) Option {
	return func(s *Service) { s.contact = email }
}

// NewService binds the service to its store and deployment mode.
func NewService(store Store, mode config.Mode, opts ...Option) *Service {
	s := &Service{store: store, mode: mode}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Lock takes a row lock on each subject, user then org then project, so two concurrent creates serialize. It needs a unit of work on ctx.
func (s *Service) Lock(ctx context.Context, subs ...Subject) error {
	if _, ok := db.CurrentTx(ctx); !ok {
		return &NoUnitOfWorkError{}
	}
	sorted := slices.Clone(subs)
	slices.SortStableFunc(sorted, func(a, b Subject) int { return subjectRank(a.Kind) - subjectRank(b.Kind) })
	if err := s.store.Lock(ctx, sorted); err != nil {
		return fmt.Errorf("limits: lock: %w", err)
	}
	return nil
}

func subjectRank(k SubjectKind) int {
	switch k {
	case SubjectUser:
		return 0
	case SubjectOrg:
		return 1
	default:
		return 2
	}
}

// Check returns a *ReachedError when used is at or past the effective limit for (key, sub).
func (s *Service) Check(ctx context.Context, key Key, sub Subject, used int64) error {
	def, ok := Lookup(key)
	if !ok {
		return &UnknownKeyError{Key: key}
	}
	limit, err := s.effective(ctx, def, sub)
	if err != nil {
		return err
	}
	if limit == Unlimited || used < limit {
		return nil
	}
	re := &ReachedError{Key: key, Max: limit, Reason: ReasonLimit, Hidden: def.Hidden, mode: s.mode, contact: s.contact}
	if sub.Kind == SubjectOrg {
		if re.Name, err = s.store.OrgName(ctx, sub.ID); err != nil {
			return fmt.Errorf("limits: org name: %w", err)
		}
	}
	return re
}

// Effective returns the limit for (key, sub): the override, else the plan row, else the mode's default.
func (s *Service) Effective(ctx context.Context, key Key, sub Subject) (int64, error) {
	def, ok := Lookup(key)
	if !ok {
		return 0, &UnknownKeyError{Key: key}
	}
	return s.effective(ctx, def, sub)
}

func (s *Service) effective(ctx context.Context, def Def, sub Subject) (int64, error) {
	v, ok, err := s.store.Resolve(ctx, def.Key, sub)
	if err != nil {
		return 0, fmt.Errorf("limits: resolve %s: %w", def.Key, err)
	}
	if ok {
		return v, nil
	}
	if s.mode == config.ModeCloud {
		return def.Cloud, nil
	}
	return def.SelfHosted, nil
}

// MemberCounter counts what the membership limits measure.
type MemberCounter interface {
	CountMembers(ctx context.Context, orgID uuid.UUID) (int64, error)
	CountOrgsJoined(ctx context.Context, userID uuid.UUID) (int64, error)
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
}

// CheckJoin locks userID then orgID and refuses a join past the user's org-membership limit or the org's seats; orgName names the org a user refusal shows.
func (s *Service) CheckJoin(ctx context.Context, c MemberCounter, userID, orgID uuid.UUID, orgName string) error {
	user := Subject{Kind: SubjectUser, ID: userID}
	org := Subject{Kind: SubjectOrg, ID: orgID}
	if err := s.Lock(ctx, user, org); err != nil {
		return err
	}
	staff, err := c.IsStaff(ctx, userID)
	if err != nil {
		return err
	}
	if !staff {
		joined, err := c.CountOrgsJoined(ctx, userID)
		if err != nil {
			return err
		}
		if err := s.Check(ctx, UserOrgsJoined, user, joined); err != nil {
			if re, ok := errors.AsType[*ReachedError](err); ok {
				re.Name = orgName
			}
			return err
		}
	}
	members, err := c.CountMembers(ctx, orgID)
	if err != nil {
		return err
	}
	return s.Check(ctx, OrgMembers, org, members)
}

// Validate refuses a key the catalogue does not name, or a subject kind the key does not count against; kind "" means a plan row.
func Validate(key Key, kind SubjectKind) error {
	def, ok := Lookup(key)
	if !ok {
		return &UnknownKeyError{Key: key}
	}
	if kind != "" && kind != def.Subject {
		return &SubjectMismatchError{Key: key, Want: def.Subject, Got: kind}
	}
	return nil
}

// SetPlan sets key's value for every subject on plan; Unlimited stores no ceiling.
func (s *Service) SetPlan(ctx context.Context, plan string, key Key, value int64, by uuid.UUID) error {
	if err := Validate(key, ""); err != nil {
		return err
	}
	return s.store.SetPlan(ctx, plan, key, value, by)
}

// ClearPlan removes plan's row for key, reverting to the mode default.
func (s *Service) ClearPlan(ctx context.Context, plan string, key Key) error {
	if err := Validate(key, ""); err != nil {
		return err
	}
	return s.store.ClearPlan(ctx, plan, key)
}

// SetOverride sets key's value for one subject, ahead of its plan.
func (s *Service) SetOverride(ctx context.Context, sub Subject, key Key, value int64, by uuid.UUID) error {
	if err := Validate(key, sub.Kind); err != nil {
		return err
	}
	return s.store.SetOverride(ctx, sub, key, value, by)
}

// DeleteOverride removes sub's override for key.
func (s *Service) DeleteOverride(ctx context.Context, sub Subject, key Key) error {
	if err := Validate(key, sub.Kind); err != nil {
		return err
	}
	return s.store.DeleteOverride(ctx, sub, key)
}

// ListPlan returns plan's rows.
func (s *Service) ListPlan(ctx context.Context, plan string) ([]PlanEntry, error) {
	return s.store.ListPlan(ctx, plan)
}

// ListOverrides returns every override.
func (s *Service) ListOverrides(ctx context.Context) ([]Override, error) {
	return s.store.ListOverrides(ctx)
}
