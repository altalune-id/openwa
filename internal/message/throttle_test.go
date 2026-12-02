package message_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

func rebuild(t *testing.T, e *env, opts message.Options) {
	t.Helper()
	opts.BaseURL, opts.MaxMediaBytes, opts.RetentionDays, opts.StaleAfter = "https://wa.example.com", 1<<20, 30, 78*time.Second
	opts.Clock = func() time.Time { return e.now }
	e.svc = message.NewService(e.store, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, fakes.UnitOfWork, message.Deps{
		Devices: e.devices, Chats: e.chats, Contacts: e.contacts, Transport: e.transport,
		Media: fakes.MediaStore{Transport: e.transport}, Fetcher: e.fetcher, Waker: e.waker, Webhooks: e.hooks, Tenants: e.tenants,
	}, opts)
}

func keyCtx(ctx context.Context, id uuid.UUID) context.Context {
	return session.PrincipalInto(ctx, session.Principal{KeyID: id})
}

// SECURITY: one org sending in a loop is refused on its own budgets; another org keeps sending.
func TestSend_ThrottleIsPerPrincipalNotGlobal(t *testing.T) {
	e := newEnv(t)
	rebuild(t, e, message.Options{Throttle: ratelimit.NewThrottle(memory.New(0), nil)})
	var last error
	for range message.SendDeviceRule().Burst + 1 {
		_, last = e.svc.Send(keyCtx(e.ctx(t), uuid.New()), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
	other := uuid.New()
	e.devices.Refs[other] = message.DeviceRef{ID: other, Name: "sales-02", Phone: "628123456780", Linked: true}
	otherOrg := tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New(), ProjectID: uuid.New()})
	_, err := e.svc.Send(keyCtx(otherOrg, uuid.New()), other, message.SendInput{To: "628111222333", Text: "hi"})
	require.NoError(t, err, "another org keeps its own budget")
}

// SECURITY: a send that could not go out spends nothing, so an org without a linked number cannot drain the shared budget.
func TestSend_RefusedSendsSpendNothing(t *testing.T) {
	e := newEnv(t)
	spy := &keySpy{Limiter: memory.New(0)}
	rebuild(t, e, message.Options{Throttle: ratelimit.NewThrottle(spy, nil), QueueCap: 1})
	unlinked := uuid.New()
	e.devices.Refs[unlinked] = message.DeviceRef{ID: unlinked, Linked: false}
	_, err := e.svc.Send(e.ctx(t), unlinked, message.SendInput{To: "628111222333", Text: "hi"})
	require.True(t, message.IsDeviceNotLinkedError(err))
	_, err = e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "12", Text: "hi"})
	require.True(t, message.IsInvalidInputError(err))
	require.Empty(t, spy.keys, "neither refusal spent a budget")
	_, err = e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.NoError(t, err)
	spent := len(spy.keys)
	_, err = e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.True(t, message.IsQueueFullError(err))
	require.Len(t, spy.keys, spent, "a full queue spends nothing")
}

// SECURITY: queued rows hold their media bytes, so a full device queue refuses more before memory and storage grow without bound.
func TestSend_RefusedWhenDeviceQueueFull(t *testing.T) {
	e := newEnv(t)
	rebuild(t, e, message.Options{QueueCap: 2})
	for range 2 {
		_, err := e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Text: "hi"})
		require.NoError(t, err)
	}
	_, err := e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.True(t, message.IsQueueFullError(err), "got %v", err)
	require.Len(t, e.store.All(), 2, "the refused send stored nothing")
}

type keySpy struct {
	ratelimit.Limiter
	keys []string
}

func (k *keySpy) Allow(ctx context.Context, key string, r ratelimit.Rule) (ratelimit.Result, error) {
	k.keys = append(k.keys, key)
	return k.Limiter.Allow(ctx, key, r)
}

// SECURITY: a send spends the device's, the org's and the instance's budgets, so no one of them can be dodged by rotating the others.
func TestSend_SpendsDeviceOrgAndGlobalBuckets(t *testing.T) {
	e := newEnv(t)
	spy := &keySpy{Limiter: memory.New(0)}
	rebuild(t, e, message.Options{Throttle: ratelimit.NewThrottle(spy, nil)})
	_, err := e.svc.Send(keyCtx(e.ctx(t), uuid.New()), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.NoError(t, err)
	require.ElementsMatch(t, []string{
		"message-send-device:device:" + e.device.String(),
		"message-send-org:org:" + e.tc.OrgID.String(),
		"message-send-global:global",
	}, spy.keys)
	require.LessOrEqual(t, message.SendDeviceRule().Rate, message.SendOrgRule().Rate)
	require.Less(t, message.SendOrgRule().Rate, message.SendGlobalRule().Rate)
}

// SECURITY: rotating keys on one device still hits the device's own budget.
func TestSend_DeviceBucketIgnoresTheCaller(t *testing.T) {
	e := newEnv(t)
	rebuild(t, e, message.Options{Throttle: ratelimit.NewThrottle(memory.New(0), nil)})
	var last error
	for range message.SendDeviceRule().Burst + 1 {
		_, last = e.svc.Send(keyCtx(e.ctx(t), uuid.New()), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
}

// SECURITY: a full device queue refuses before the media URL is fetched, so a refused send never downloads up to the media limit.
func TestSend_FullQueueRefusesBeforeFetchingMedia(t *testing.T) {
	e := newEnv(t)
	rebuild(t, e, message.Options{QueueCap: 1})
	_, err := e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Text: "hi"})
	require.NoError(t, err)
	before := len(e.fetcher.URLs)
	_, err = e.svc.Send(e.ctx(t), e.device, message.SendInput{To: "628111222333", Media: &message.MediaInput{URL: "https://example.com/a.png"}})
	require.True(t, message.IsQueueFullError(err), "got %v", err)
	require.Len(t, e.fetcher.URLs, before, "no fetch for a refused send")
}
