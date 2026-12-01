package device_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/whatsapp"
)

func throttledFixture(t *testing.T) *svcFixture {
	t.Helper()
	f := newSvcFixture(t)
	unexpected := func(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
		return apperror.New("GEN900", msg, codes.Internal).WithCause(cause)
	}
	f.svc = device.NewService(f.store, slog.New(slog.NewTextHandler(io.Discard, nil)), unexpected, fakes.UnitOfWork, f.sessions, "62",
		device.WithThrottle(ratelimit.NewThrottle(memory.New(0), nil)))
	return f
}

func asPrincipal(ctx context.Context, keyID uuid.UUID) context.Context {
	return session.PrincipalInto(ctx, session.Principal{KeyID: keyID})
}

// SECURITY: pairing codes go out over WhatsApp, so a caller asking for them in a loop is refused before WhatsApp flags the number.
func TestLinkWithPhone_ThrottledPerPrincipal(t *testing.T) {
	f := throttledFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Phone")
	require.NoError(t, err)
	alice, bob := asPrincipal(f.ctx(t), uuid.New()), asPrincipal(f.ctx(t), uuid.New())

	var last error
	for i := range device.PairRule().Burst + 1 {
		_, last = f.svc.LinkWithPhone(alice, d.ID, "+62 812 000"+string(rune('0'+i)))
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
	_, err = f.svc.LinkWithPhone(bob, d.ID, "+62 812 9999")
	require.NoError(t, err, "another principal keeps its own budget")
}

func TestStartLink_ThrottledPerPrincipal(t *testing.T) {
	f := throttledFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Phone")
	require.NoError(t, err)
	alice := asPrincipal(f.ctx(t), uuid.New())
	var last error
	for range device.LinkRule().Burst + 1 {
		_, last = f.svc.StartLink(alice, d.ID)
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
	require.Less(t, device.PairRule().Burst, device.LinkRule().Burst, "the pairing code rule is the tighter one")
}

// SECURITY: the pairing-code budget follows the target phone number, so new keys, new devices or delete-and-recreate cannot reset it.
func TestLinkWithPhone_PhoneBucketSurvivesNewKeysAndDevices(t *testing.T) {
	f := throttledFixture(t)
	var last error
	for i := range device.PairPhoneRule().Burst + 1 {
		d, err := f.svc.Create(f.ctx(t), "Phone "+string(rune('A'+i)))
		require.NoError(t, err)
		number := "+62 812-3456"
		if i%2 == 1 {
			number = "0812 3456"
		}
		_, last = f.svc.LinkWithPhone(asPrincipal(f.ctx(t), uuid.New()), d.ID, number)
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
}

// SECURITY: link starts are also counted per org, so rotating callers and devices cannot multiply the budget.
func TestStartLink_OrgBucketAcrossCallersAndDevices(t *testing.T) {
	f := throttledFixture(t)
	a, err := f.svc.Create(f.ctx(t), "A")
	require.NoError(t, err)
	b, err := f.svc.Create(f.ctx(t), "B")
	require.NoError(t, err)
	var last error
	for i := range device.LinkOrgRule().Burst + 1 {
		id := a.ID
		if i%2 == 1 {
			id = b.ID
		}
		_, last = f.svc.StartLink(asPrincipal(f.ctx(t), uuid.New()), id)
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
}

// SECURITY: device creation is counted per org, so delete-and-recreate churn spends the same budget.
func TestCreate_OrgBucketCatchesDeleteAndRecreate(t *testing.T) {
	f := throttledFixture(t)
	var last error
	for range device.CreateOrgRule().Burst + 1 {
		var d *device.Device
		d, last = f.svc.Create(f.ctx(t), "Churn")
		if last != nil {
			break
		}
		require.NoError(t, f.svc.Delete(f.ctx(t), d.ID))
	}
	require.True(t, ratelimit.IsLimitedError(last), "got %v", last)
}

// SECURITY: an invalid number is refused before any pairing budget is spent, and a number's own refusal never names who used its budget.
func TestLinkWithPhone_InvalidNumberSpendsNothingAndPhoneRefusalIsAnonymous(t *testing.T) {
	f := throttledFixture(t)
	d, err := f.svc.Create(f.ctx(t), "Phone")
	require.NoError(t, err)
	_, err = f.svc.LinkWithPhone(asPrincipal(f.ctx(t), uuid.New()), d.ID, "not a number")
	require.True(t, whatsapp.IsInvalidPhoneError(err), "got %v", err)

	var last error
	for i := range device.PairPhoneRule().Burst + 1 {
		other, err := f.svc.Create(f.ctx(t), "Other "+string(rune('A'+i)))
		require.NoError(t, err)
		_, last = f.svc.LinkWithPhone(asPrincipal(f.ctx(t), uuid.New()), other.ID, "+62 812-3456")
	}
	le, ok := ratelimit.AsLimitedError(last)
	require.True(t, ok, "got %v", last)
	require.Equal(t, device.PairPhoneRule().Name, le.Rule)
	ae, _ := apperror.AsAppError(last)
	require.Equal(t, "This number had too many pairing attempts. Try again later.", ae.Message())
}
