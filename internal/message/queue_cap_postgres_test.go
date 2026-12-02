package message_test

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

// SECURITY: concurrent sends at one below the cap admit exactly one more, because each send counts under the device row lock.
func TestSend_ConcurrentAtCapMinusOne_AdmitsExactlyCap(t *testing.T) {
	f := newPgFixture(t)
	const capacity = 5
	for range capacity - 1 {
		f.queued(t, "seed")
	}
	uow := tenant.NewUnitOfWork(f.seed.PC)
	var wg, ready sync.WaitGroup
	start := make(chan struct{})
	const racers = 10
	ready.Add(racers)
	for range racers {
		wg.Go(func() {
			err := uow(f.ctx(t), func(ctx context.Context) error {
				ready.Done()
				<-start
				n, err := f.store.LockQueue(ctx, f.device)
				if err != nil {
					return err
				}
				if n >= capacity {
					return &message.QueueFullError{Cap: capacity}
				}
				m, err := message.NewOutbound(f.tc.OrgID, f.tc.ProjectID, f.device, f.chat, fakes.MessagePublicID(), message.SendInput{Text: "race"}, 1<<20)
				if err != nil {
					return err
				}
				return f.store.Save(ctx, m, 0)
			})
			if err != nil && !message.IsQueueFullError(err) {
				t.Errorf("send: %v", err)
			}
		})
	}
	ready.Wait()
	close(start)
	wg.Wait()
	var queued int
	require.NoError(t, uow(f.ctx(t), func(ctx context.Context) error {
		var err error
		queued, err = f.store.LockQueue(ctx, f.device)
		return err
	}))
	require.Equal(t, capacity, queued)
}
