package device_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/testutil/fakes"
)

func newCappedFixture(t *testing.T) (*svcFixture, *fakes.Limits) {
	t.Helper()
	f := newSvcFixture(t)
	lim := fakes.NewLimits()
	f.svc = device.NewService(f.store, slog.New(slog.NewTextHandler(io.Discard, nil)), failUnexpected(t), fakes.UnitOfWork, f.sessions, "62",
		device.WithLimits(limits.NewService(lim, config.ModeCloud)))
	return f, lim
}

func requireDeviceCap(t *testing.T, err error) {
	t.Helper()
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want *limits.ReachedError, got %T: %v", err, err)
	require.Equal(t, limits.ProjectDevices, re.Key)
	require.True(t, re.Hidden)
}

func TestDeviceCreate_RefusedAtProjectCap(t *testing.T) {
	f, lim := newCappedFixture(t)
	for _, name := range []string{"One", "Two", "Three"} {
		_, err := f.svc.Create(f.ctx(t), name)
		require.NoError(t, err)
	}
	_, err := f.svc.Create(f.ctx(t), "Four")
	requireDeviceCap(t, err)
	require.Equal(t, []limits.Subject{{Kind: limits.SubjectProject, ID: f.tc.ProjectID}}, lim.Locked[len(lim.Locked)-1])
}

func TestCreateDefault_ReusesUnpairedAtCap(t *testing.T) {
	f, _ := newCappedFixture(t)
	now := time.Now().UTC()
	f.seedNamed(t, "Sales", now, device.SessionStatus{Phone: "62811"})
	f.seedNamed(t, "Support", now, device.SessionStatus{Phone: "62822"})
	unpaired := f.seedNamed(t, device.DefaultName, now, device.SessionStatus{})

	d, reused, err := f.svc.CreateDefault(f.ctx(t))
	require.NoError(t, err, "reusing an unpaired device adds no row, so the cap does not apply")
	require.True(t, reused)
	require.Equal(t, unpaired.ID, d.ID)
}

func TestCreateDefault_RefusedAtCapWithNothingToReuse(t *testing.T) {
	f, _ := newCappedFixture(t)
	now := time.Now().UTC()
	for _, n := range []string{"A", "B", "C"} {
		f.seedNamed(t, n, now, device.SessionStatus{Phone: "628" + n})
	}
	_, _, err := f.svc.CreateDefault(f.ctx(t))
	requireDeviceCap(t, err)
}

func failUnexpected(t *testing.T) apperror.UnexpectedFunc {
	t.Helper()
	return func(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
		t.Errorf("unexpected: %s: %v", msg, cause)
		return apperror.New("GEN900", msg, codes.Internal).WithCause(cause)
	}
}

func TestDeviceCreateAllowed(t *testing.T) {
	f, _ := newCappedFixture(t)
	now := time.Now().UTC()
	f.seedNamed(t, "Sales", now, device.SessionStatus{Phone: "62811"})
	f.seedNamed(t, "Support", now, device.SessionStatus{Phone: "62822"})
	require.NoError(t, f.svc.CreateAllowed(f.ctx(t)), "under the cap")

	unpaired := f.seedNamed(t, device.DefaultName, now, device.SessionStatus{})
	require.NoError(t, f.svc.CreateAllowed(f.ctx(t)), "at the cap with an unpaired default to reuse")

	unpaired.Name = "Renamed"
	f.store.Seed(unpaired)
	requireDeviceCap(t, f.svc.CreateAllowed(f.ctx(t)))
}
