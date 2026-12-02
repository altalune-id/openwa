package webhook_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/webhook"
	"altalune.id/openwa/scheduler"
)

type pruneSpy struct{ before time.Time }

func (p *pruneSpy) PruneSettled(_ context.Context, before time.Time) (int64, error) {
	p.before = before
	return 0, nil
}

type attemptSpy struct {
	webhook.Store
	before time.Time
}

func (a *attemptSpy) PruneAttempts(_ context.Context, before time.Time) (int64, error) {
	a.before = before
	return 0, nil
}

func TestRetention_PrunesEventsAndLogsAt30Days(t *testing.T) {
	now := time.Date(2026, 11, 30, 3, 30, 0, 0, time.UTC)
	outbox, attempts := &pruneSpy{}, &attemptSpy{}
	s := webhook.NewScheduler(attempts, outbox, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, webhook.WithSchedulerClock(func() time.Time { return now }))
	jobs := s.SchedulerJobs()
	require.Len(t, jobs, 1)
	require.Equal(t, scheduler.ScopeTenant, jobs[0].Scope)
	require.NoError(t, jobs[0].Run(t.Context()))
	require.Equal(t, now.Add(-30*24*time.Hour), outbox.before)
	require.Equal(t, now.Add(-30*24*time.Hour), attempts.before)
}
