package invite_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

type sentLog struct {
	n      int
	oldest time.Time
	since  time.Time
}

func (s *sentLog) CountSince(_ context.Context, action string, since time.Time) (int, time.Time, error) {
	if action != "invite.sent" {
		return 0, time.Time{}, nil
	}
	s.since = since
	return s.n, s.oldest, nil
}

// SECURITY: the daily cap counts invite.sent events, so revoking an invite (which deletes its row) frees no budget.
func TestInviteSend_DailyCapCountsSentEvents(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	log := &sentLog{n: invite.DailyCap, oldest: now.Add(-23 * time.Hour)}
	wf := invite.NewSendWorkflow(fakes.NewInvite(), nil, &recordingMailer{}, "", newTestLogger(), noopUnexpected(nil),
		invite.WithTokenGen(fixedTokenGen("t")), invite.WithClock(func() time.Time { return now }), invite.WithSendCap(log))
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: uuid.New(), UserID: uuid.New()})

	_, err := wf.Execute(ctx, invite.SendRequest{Email: "a@b.co", Role: invite.RoleMember})
	le, ok := ratelimit.AsLimitedError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, time.Hour, le.RetryAfter, "the oldest send in the window ages out in an hour")
	assert.Equal(t, now.Add(-24*time.Hour), log.since)

	log.n = invite.DailyCap - 1
	_, err = wf.Execute(ctx, invite.SendRequest{Email: "a@b.co", Role: invite.RoleMember})
	require.NoError(t, err)
}

// SECURITY: one pending invite per address and org, so send and revoke loops cannot mail-bomb one person.
func TestInviteSend_OnePendingPerEmail(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	store := fakes.NewInvite()
	clock := now
	wf := invite.NewSendWorkflow(store, nil, &recordingMailer{}, "", newTestLogger(), noopUnexpected(nil),
		invite.WithTokenGen(fixedTokenGen("t")), invite.WithClock(func() time.Time { return clock }))
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: uuid.New(), UserID: uuid.New()})

	_, err := wf.Execute(ctx, invite.SendRequest{Email: "A@b.co", Role: invite.RoleMember, TTL: time.Hour})
	require.NoError(t, err)
	_, err = wf.Execute(ctx, invite.SendRequest{Email: "a@B.co", Role: invite.RoleMember, TTL: time.Hour})
	require.True(t, invite.IsAlreadyInvitedError(err), "got %v", err)
	require.Equal(t, 1, store.Len())

	clock = now.Add(2 * time.Hour)
	_, err = wf.Execute(ctx, invite.SendRequest{Email: "a@b.co", Role: invite.RoleMember, TTL: time.Hour})
	require.NoError(t, err, "an expired invite gives way to a fresh one")
	require.Equal(t, 1, store.Len(), "the expired invite is replaced, not kept")
}
