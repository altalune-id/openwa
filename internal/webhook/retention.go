package webhook

import (
	"context"
	"log/slog"
	"time"

	"altalune.id/openwa/scheduler"
)

// RetentionJobName is the scheduler name of the nightly webhook retention sweep.
const RetentionJobName = "webhook-retention"

// Retention is how long settled outbox events and delivery logs are kept; the privacy policy states it.
const Retention = 30 * 24 * time.Hour

const (
	retentionHour    = 3
	retentionMinute  = 30
	retentionTimeout = 20 * time.Minute
)

// OutboxPruner deletes the caller's org's settled outbox entries.
type OutboxPruner interface {
	PruneSettled(ctx context.Context, before time.Time) (int64, error)
}

// Scheduler prunes settled outbox events and delivery logs once a night, per org.
type Scheduler struct {
	store  Store
	outbox OutboxPruner
	log    *slog.Logger
	loc    scheduler.LocationFunc
	now    func() time.Time
}

// SchedulerOption configures a Scheduler.
type SchedulerOption func(*Scheduler)

// WithSchedulerClock sets the clock the cutoff is taken from.
func WithSchedulerClock(now func() time.Time) SchedulerOption {
	return func(s *Scheduler) { s.now = now }
}

// NewScheduler binds the retention job to store and outbox, resolving its zone through loc (UTC when nil).
func NewScheduler(store Store, outbox OutboxPruner, log *slog.Logger, loc scheduler.LocationFunc, opts ...SchedulerOption) *Scheduler {
	if loc == nil {
		loc = scheduler.FixedLocation(time.UTC)
	}
	s := &Scheduler{store: store, outbox: outbox, log: log.With("module", "webhook"), loc: loc, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SchedulerJobs implements scheduler.Provider; the runner fans the job out per org with a tenant-bound ctx.
func (s *Scheduler) SchedulerJobs() []scheduler.Job {
	return []scheduler.Job{{
		Name:      RetentionJobName,
		Scope:     scheduler.ScopeTenant,
		Schedule:  scheduler.MustDailyAt(retentionHour, retentionMinute, s.loc(RetentionJobName)),
		Timeout:   retentionTimeout,
		Singleton: true,
		Run:       s.prune,
	}}
}

func (s *Scheduler) prune(ctx context.Context) error {
	before := s.now().UTC().Add(-Retention)
	events, err := s.outbox.PruneSettled(ctx, before)
	if err != nil {
		return err
	}
	attempts, err := s.store.PruneAttempts(ctx, before)
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "webhook: retention pruned", "events", events, "attempts", attempts)
	return nil
}
