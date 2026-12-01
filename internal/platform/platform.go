// Package platform aggregates every cross-cutting primitive the app needs.
package platform

import (
	"errors"
	"io"
	"log/slog"
	"slices"

	"github.com/altalune-id/oidcrp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/mailqueue"
	"altalune.id/openwa/internal/platform/outbox"
	"altalune.id/openwa/internal/platform/queue"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/sealer"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/mailer"
)

// NanoIDFunc mints a URL-safe nanoid of the requested length.
type NanoIDFunc = func(length int) (string, error)

// Kernel is the platform bag consumed by boot.Server and the composition root.
type Kernel struct {
	Pool     db.Pool
	PgConn   *tenant.PgConn
	Log      *slog.Logger
	Reporter *apperror.Reporter
	Sessions session.Store
	Sealer   sealer.Sealer
	Verifier tokens.Verifier
	Mail     mailer.Mailer
	AltAuth  *oidcrp.Client
	// StateSecret is the resolved http.stateSecret every cookie-signing key derives from.
	StateSecret []byte
	Tracer      trace.Tracer
	Meter       metric.Meter
	Notify      []apperror.ReportSink
	Nano        NanoIDFunc
	Caps        capabilities.Capabilities
	Outbox      outbox.Store
	// MailQueue is the durable queue every domain sends mail through.
	MailQueue mailqueue.Store
	// Queue is always non-nil: Disabled(log) when queue.enabled is false.
	Queue *queue.Client
	// RateLimit is the in-process store every rate limit counts in; it is also the janitor worker that sweeps it.
	RateLimit *memory.Store
	// CredentialLimit is the failed-credential gate's own store; it admits new IPs when full, so a flood of forged keys never locks out everyone.
	CredentialLimit *memory.Store

	closers []io.Closer
}

// AddCloser registers a resource for reverse-order shutdown by Close.
func (k *Kernel) AddCloser(c io.Closer) {
	if k == nil || c == nil {
		return
	}
	k.closers = append(k.closers, c)
}

// Close closes every registered resource in reverse-creation order and returns errors.Join of anything that failed.
func (k *Kernel) Close() error {
	if k == nil {
		return nil
	}
	var errs []error
	for _, c := range slices.Backward(k.closers) {
		if err := c.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
