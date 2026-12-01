package device

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/phone"
	"altalune.id/openwa/internal/platform/publicid"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/whatsapp"
)

//nolint:gochecknoglobals // OTel tracer is a package-level fixture, not runtime state.
var tracer = otel.Tracer("altalune.id/openwa/internal/device")

// Service is the devices driving port.
type Service struct {
	store      Store
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	uow        tenant.UnitOfWork
	sessions   Sessions
	defaultCC  string
	limits     Limiter
	throttle   *ratelimit.Throttle
}

// Limiter locks a subject's row and refuses a create past its limit.
type Limiter interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}

// Option configures a Service.
type Option func(*Service)

// WithLimits holds every new device to the project's device limit.
func WithLimits(l Limiter) Option {
	return func(s *Service) { s.limits = l }
}

// WithThrottle holds link and pairing-code requests to a per-caller, per-device rate.
func WithThrottle(t *ratelimit.Throttle) Option {
	return func(s *Service) { s.throttle = t }
}

// LinkRule limits QR link starts per caller and device.
func LinkRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "device-link", Rate: 10, Per: 10 * time.Minute, Burst: 5}
}

// PairRule limits pairing codes per caller and device, tighter than LinkRule because WhatsApp sends each code to a phone.
func PairRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "device-pair", Rate: 3, Per: time.Hour, Burst: 3}
}

// PairPhoneRule limits pairing codes per target phone number across every org, key and device, so churn cannot reset it.
func PairPhoneRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "device-pair-phone", Rate: 3, Per: time.Hour, Burst: 3}
}

// LinkOrgRule limits link starts and pairing codes per org, whoever asks and for whichever device.
func LinkOrgRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "device-link-org", Rate: 10, Per: time.Hour, Burst: 10}
}

// CreateOrgRule limits new devices per org, so delete-and-recreate churn spends the same budget.
func CreateOrgRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "device-create-org", Rate: 10, Per: time.Hour, Burst: 10}
}

// NewService binds the service to its dependencies; defaultCC replaces the leading 0 of a national phone number in rules.
func NewService(store Store, log *slog.Logger, unexpected apperror.UnexpectedFunc, uow tenant.UnitOfWork, sessions Sessions, defaultCC string, opts ...Option) *Service {
	s := &Service{store: store, log: log.With("module", "device"), unexpected: unexpected, uow: uow, sessions: sessions, defaultCC: defaultCC}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Create adds a device to the caller's project.
func (s *Service) Create(ctx context.Context, name string) (*Device, error) {
	ctx, span := tracer.Start(ctx, "device.Create")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, record(span, err)
	}
	for attempt := 0; ; attempt++ {
		var d *Device
		err := s.uow(ctx, func(ctx context.Context) error {
			var err error
			d, err = s.createInTx(ctx, tc, name)
			return err
		})
		switch {
		case err == nil:
			span.SetAttributes(attribute.String("device.id", d.ID.String()), attribute.String("device.public_id", d.PublicID))
			return d, nil
		case IsPublicIDTakenError(err) && attempt == 0:
			continue
		case IsPublicIDTakenError(err):
			span.RecordError(err)
			return nil, s.unexpected(ctx, "device.Create: save", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
		}
		return nil, record(span, err)
	}
}

// SECURITY: every new device row goes through here, under the project lock, so no create path skips the device limit.
func (s *Service) createInTx(ctx context.Context, tc tenant.Context, name string) (*Device, error) {
	if err := s.checkDeviceLimit(ctx, tc.ProjectID); err != nil {
		return nil, err
	}
	if err := s.throttle.Spend(ctx, CreateOrgRule(), "org:"+tc.OrgID.String()); err != nil {
		return nil, err
	}
	pub, err := publicid.New(PublicIDPrefix)
	if err != nil {
		return nil, s.unexpected(ctx, "device.Create: mint public id", err)
	}
	d, err := New(tc.OrgID, tc.ProjectID, pub, name)
	if err != nil {
		return nil, err
	}
	err = s.store.Save(ctx, d, 0)
	if err == nil || IsNameTakenError(err) || IsPublicIDTakenError(err) {
		return d, err
	}
	return nil, s.unexpected(ctx, "device.Create: save", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
}

func (s *Service) checkDeviceLimit(ctx context.Context, projectID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	sub := limits.Subject{Kind: limits.SubjectProject, ID: projectID}
	if err := s.limits.Lock(ctx, sub); err != nil {
		return s.unexpected(ctx, "device.Create: limit lock", err, "project_id", projectID)
	}
	existing, err := s.store.List(ctx, ListOpts{})
	if err != nil {
		return s.unexpected(ctx, "device.Create: count", err, "project_id", projectID)
	}
	return s.limits.Check(ctx, limits.ProjectDevices, sub, int64(len(existing)))
}

// CreateAllowed returns the *limits.ReachedError a new device would be refused with, read without a lock; nil while a never-paired default can be reused.
func (s *Service) CreateAllowed(ctx context.Context) error {
	if s.limits == nil {
		return nil
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	views, err := s.List(ctx)
	if err != nil {
		return err
	}
	if oldestNeverPairedDefault(views) != nil {
		return nil
	}
	return s.limits.Check(ctx, limits.ProjectDevices, limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}, int64(len(views)))
}

// CreateDefault returns the project's oldest never-paired default-named device, or creates one under the first free default name; reused reports which.
func (s *Service) CreateDefault(ctx context.Context) (*Device, bool, error) {
	ctx, span := tracer.Start(ctx, "device.CreateDefault")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, false, record(span, err)
	}
	const attempts = 3
	for attempt := 1; ; attempt++ {
		var d *Device
		var reused bool
		err := s.uow(ctx, func(ctx context.Context) error {
			views, err := s.List(ctx)
			if err != nil {
				return err
			}
			if d = oldestNeverPairedDefault(views); d != nil {
				reused = true
				return nil
			}
			d, err = s.createInTx(ctx, tc, freeDefaultName(views))
			return err
		})
		if (IsNameTakenError(err) || IsPublicIDTakenError(err)) && attempt < attempts {
			continue
		}
		if IsPublicIDTakenError(err) {
			span.RecordError(err)
			return nil, false, s.unexpected(ctx, "device.CreateDefault: save", err, "project_id", tc.ProjectID)
		}
		if err != nil {
			return nil, false, record(span, err)
		}
		span.SetAttributes(attribute.String("device.id", d.ID.String()), attribute.Bool("device.reused", reused))
		return d, reused, nil
	}
}

func oldestNeverPairedDefault(views []DeviceView) *Device {
	var oldest *Device
	for _, v := range views {
		st := v.Status
		if defaultNameIndex(v.Device.Name) == 0 || st.Phone != "" || st.LastSeen != nil {
			continue
		}
		if st.State != "" && st.State != SessionUnlinked {
			continue
		}
		if oldest == nil || olderDevice(v.Device, oldest) {
			oldest = v.Device
		}
	}
	return oldest
}

func olderDevice(a, b *Device) bool {
	return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID.String(), b.ID.String())) < 0
}

func freeDefaultName(views []DeviceView) string {
	taken := map[int]bool{}
	for _, v := range views {
		taken[defaultNameIndex(v.Device.Name)] = true
	}
	n := 1
	for taken[n] {
		n++
	}
	if n == 1 {
		return DefaultName
	}
	return DefaultName + " " + strconv.Itoa(n)
}

// NOTE: returns 1 for the bare default name, n for "WhatsApp n" (n >= 2), and 0 for any other name; matching ignores case like the name index.
func defaultNameIndex(name string) int {
	rest, ok := strings.CutPrefix(strings.ToLower(name), strings.ToLower(DefaultName))
	if !ok {
		return 0
	}
	if rest == "" {
		return 1
	}
	digits, ok := strings.CutPrefix(rest, " ")
	if !ok || digits == "" || digits[0] == '0' {
		return 0
	}
	n, err := strconv.Atoi(digits)
	if err != nil || n < 2 {
		return 0
	}
	return n
}

// Resolve returns the caller's project's device whose public id is publicID; a malformed id is not-found without a query.
func (s *Service) Resolve(ctx context.Context, publicID string) (*Device, error) {
	ctx, span := tracer.Start(ctx, "device.Resolve", trace.WithAttributes(attribute.String("device.public_id", publicID)))
	defer span.End()

	tc, d, err := s.locatePublic(ctx, span, "device.Resolve", publicID)
	if err != nil {
		return nil, err
	}
	if d.ProjectID != tc.ProjectID {
		return nil, record(span, &NotFoundError{ID: publicID})
	}
	return redactedDevice(ctx, d), nil
}

// Get returns one device of the caller's project with its session status.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (DeviceView, error) {
	ctx, span := startWithID(ctx, "device.Get", id)
	defer span.End()

	d, err := s.load(ctx, span, "device.Get", id)
	if err != nil {
		return DeviceView{}, err
	}
	statuses, err := s.sessions.StatusByDevices(ctx, []uuid.UUID{id})
	if err != nil {
		return DeviceView{}, record(span, publicErr(err, d.PublicID))
	}
	return redactedView(ctx, DeviceView{Device: d, Status: statuses[id]}), nil
}

// Locate returns the caller's org's device whose public id is publicID, for callers that re-scope to the device's own project.
func (s *Service) Locate(ctx context.Context, publicID string) (*Device, error) {
	ctx, span := tracer.Start(ctx, "device.Locate", trace.WithAttributes(attribute.String("device.public_id", publicID)))
	defer span.End()

	_, d, err := s.locatePublic(ctx, span, "device.Locate", publicID)
	return redactedDevice(ctx, d), err
}

// PublicIDs maps the caller's project's devices among ids to their public ids in one read, without loading session status.
func (s *Service) PublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	ctx, span := tracer.Start(ctx, "device.PublicIDs")
	defer span.End()

	out, err := s.store.PublicIDsByIDs(ctx, ids)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "device.PublicIDs: load", err)
	}
	return out, nil
}

// IDs maps the caller's project's devices among publicIDs to their UUIDs in one read; malformed ids are dropped before the query.
func (s *Service) IDs(ctx context.Context, publicIDs []string) (map[string]uuid.UUID, error) {
	ctx, span := tracer.Start(ctx, "device.IDs")
	defer span.End()

	valid := make([]string, 0, len(publicIDs))
	for _, p := range publicIDs {
		if publicid.Valid(PublicIDPrefix, p) {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		return map[string]uuid.UUID{}, nil
	}
	out, err := s.store.IDsByPublicIDs(ctx, valid)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "device.IDs: load", err)
	}
	return out, nil
}

// SECURITY: a malformed public id is answered not-found before any query, so the id space cannot be probed through the store.
func (s *Service) locatePublic(ctx context.Context, span trace.Span, op, publicID string) (tenant.Context, *Device, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, nil, record(span, err)
	}
	if !publicid.Valid(PublicIDPrefix, publicID) {
		return tenant.Context{}, nil, record(span, &NotFoundError{ID: publicID})
	}
	d, err := s.store.ByPublicID(ctx, publicID)
	if err != nil {
		if IsNotFoundError(err) {
			return tenant.Context{}, nil, record(span, err)
		}
		span.RecordError(err)
		return tenant.Context{}, nil, s.unexpected(ctx, op+": load", err, "device_public_id", publicID)
	}
	if d.OrgID != tc.OrgID {
		return tenant.Context{}, nil, record(span, &NotFoundError{ID: publicID})
	}
	return tc, d, nil
}

// List returns the project's devices, newest first, with their statuses from one batched lookup.
func (s *Service) List(ctx context.Context) ([]DeviceView, error) {
	ctx, span := tracer.Start(ctx, "device.List")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, record(span, err)
	}
	ds, err := s.store.List(ctx, ListOpts{})
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "device.List: list", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
	}
	ids := make([]uuid.UUID, 0, len(ds))
	for _, d := range ds {
		ids = append(ids, d.ID)
	}
	statuses, err := s.sessions.StatusByDevices(ctx, ids)
	if err != nil {
		return nil, record(span, err)
	}
	out := make([]DeviceView, 0, len(ds))
	for _, d := range ds {
		out = append(out, DeviceView{Device: d, Status: statuses[d.ID]})
	}
	for k := range out {
		out[k] = redactedView(ctx, out[k])
	}
	return out, nil
}

// Update applies u in one conditional write; ifVersion 0 guards on the loaded version.
func (s *Service) Update(ctx context.Context, id uuid.UUID, u Update, ifVersion int) (*Device, error) {
	ctx, span := startWithID(ctx, "device.Update", id)
	defer span.End()

	d, err := s.load(ctx, span, "device.Update", id)
	if err != nil {
		return nil, err
	}
	if ifVersion != 0 && ifVersion != d.Version {
		return nil, record(span, &StaleVersionError{Want: ifVersion, Got: d.Version})
	}
	if u.Name != nil {
		if err := d.Rename(*u.Name); err != nil {
			return nil, record(span, err)
		}
	}
	switch {
	case u.Rules != nil:
		if err := d.SetRules(s.normalizeRulePhones(*u.Rules)); err != nil {
			return nil, record(span, err)
		}
	case u.Legacy != nil:
		l := *u.Legacy
		l.AllowedSenders = s.normalizePhones(l.AllowedSenders, "")
		if err := d.SetLegacyRules(l); err != nil {
			return nil, record(span, err)
		}
	}
	if err := s.store.Save(ctx, d, cmp.Or(ifVersion, d.Version)); err != nil {
		if IsNameTakenError(err) || IsStaleVersionError(err) || IsNotFoundError(err) {
			return nil, record(span, publicErr(err, d.PublicID))
		}
		span.RecordError(err)
		return nil, s.unexpected(ctx, "device.Update: save", err, "device_id", id)
	}
	d.Version++
	return d, nil
}

// Rename changes the name only.
func (s *Service) Rename(ctx context.Context, id uuid.UUID, name string, ifVersion int) (*Device, error) {
	return s.Update(ctx, id, Update{Name: &name}, ifVersion)
}

// UpdateLegacyRules replaces the inbound rules from the legacy shape only.
func (s *Service) UpdateLegacyRules(ctx context.Context, id uuid.UUID, rules Legacy, ifVersion int) (*Device, error) {
	return s.Update(ctx, id, Update{Legacy: &rules}, ifVersion)
}

// ExplainRules validates rules the way Update would and explains in against them, without writing.
func (s *Service) ExplainRules(ctx context.Context, id uuid.UUID, r Rules, in MatchInput) (Explanation, error) {
	ctx, span := startWithID(ctx, "device.ExplainRules", id)
	defer span.End()

	if _, err := s.load(ctx, span, "device.ExplainRules", id); err != nil {
		return Explanation{}, err
	}
	normalised, err := normalizeRules(s.normalizeRulePhones(r))
	if err != nil {
		return Explanation{}, record(span, err)
	}
	return normalised.Explain(in), nil
}

// NormalizePhone returns raw as canonical phone digits, with the deployment's default country code for a leading 0.
func (s *Service) NormalizePhone(raw string) (string, bool) {
	n, err := phone.Normalize(raw, s.defaultCC)
	return n, err == nil
}

func (s *Service) normalizeRulePhones(r Rules) Rules {
	items := slices.Clone(r.Items)
	for i := range items {
		conds := slices.Clone(items[i].Conditions)
		for j, c := range conds {
			if c.Field == FieldSender {
				conds[j].Values = s.normalizePhones(c.Values, PhoneSenderPrefix)
			}
		}
		items[i].Conditions = conds
	}
	r.Items = items
	return r
}

// NOTE: a value phone.Normalize refuses is passed on unchanged; the domain refuses it too, with its usual field and reason.
func (s *Service) normalizePhones(values []string, prefix string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		raw, ok := strings.CutPrefix(strings.TrimSpace(v), prefix)
		if n, err := phone.Normalize(raw, s.defaultCC); ok && err == nil {
			v = prefix + n
		}
		out = append(out, v)
	}
	return out
}

// Delete forgets the WhatsApp session outside any transaction, then deletes the device; a Forget failure keeps the device.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := tenant.RefuseInVisit(ctx); err != nil {
		return err
	}
	ctx, span := startWithID(ctx, "device.Delete", id)
	defer span.End()

	d, err := s.load(ctx, span, "device.Delete", id)
	if err != nil {
		return err
	}
	if err := s.sessions.Forget(ctx, id); err != nil {
		return record(span, publicErr(err, d.PublicID))
	}
	var inner error
	err = s.uow(ctx, func(ctx context.Context) error {
		inner = s.store.Delete(ctx, id)
		return inner
	})
	if err == nil {
		return nil
	}
	if IsNotFoundError(inner) {
		return record(span, publicErr(inner, d.PublicID))
	}
	span.RecordError(err)
	return s.unexpected(ctx, "device.Delete: delete", err, "device_id", id)
}

// StartLink starts a QR pairing attempt.
func (s *Service) StartLink(ctx context.Context, id uuid.UUID) (LinkState, error) {
	if err := tenant.RefuseInVisit(ctx); err != nil {
		return LinkState{}, err
	}
	return s.linkVerb(ctx, "device.StartLink", id, func(ctx context.Context) (LinkState, error) {
		if err := s.spend(ctx, LinkRule(), id); err != nil {
			return LinkState{}, err
		}
		if err := s.spendOrg(ctx); err != nil {
			return LinkState{}, err
		}
		return s.sessions.Link(ctx, id)
	})
}

// LinkWithPhone starts or reuses a pairing attempt and returns its pairing code.
func (s *Service) LinkWithPhone(ctx context.Context, id uuid.UUID, number string) (LinkState, error) {
	if err := tenant.RefuseInVisit(ctx); err != nil {
		return LinkState{}, err
	}
	return s.linkVerb(ctx, "device.LinkWithPhone", id, func(ctx context.Context) (LinkState, error) {
		target, err := phone.Normalize(number, s.defaultCC)
		if err != nil {
			if pe, ok := errors.AsType[*phone.InvalidError](err); ok {
				return LinkState{}, &whatsapp.InvalidPhoneError{Reason: pe.Reason}
			}
			return LinkState{}, err
		}
		if err := s.spend(ctx, PairRule(), id); err != nil {
			return LinkState{}, err
		}
		if err := s.spendOrg(ctx); err != nil {
			return LinkState{}, err
		}
		if err := s.throttle.Spend(ctx, PairPhoneRule(), "phone:"+target); err != nil {
			if le, ok := ratelimit.AsLimitedError(err); ok {
				le.Message = "This number had too many pairing attempts. Try again later."
			}
			return LinkState{}, err
		}
		return s.sessions.LinkWithPhone(ctx, id, number)
	})
}

// LinkState returns the current pairing attempt.
func (s *Service) LinkState(ctx context.Context, id uuid.UUID) (LinkState, error) {
	st, err := s.linkVerb(ctx, "device.LinkState", id, func(ctx context.Context) (LinkState, error) { return s.sessions.LinkState(ctx, id) })
	if err == nil && tenant.SupportVisit(ctx) {
		st.QR, st.PairingCode = "", ""
	}
	return st, err
}

// Unlink logs the device's WhatsApp account out and keeps the device.
func (s *Service) Unlink(ctx context.Context, id uuid.UUID) error {
	if err := tenant.RefuseInVisit(ctx); err != nil {
		return err
	}
	ctx, span := startWithID(ctx, "device.Unlink", id)
	defer span.End()

	d, err := s.load(ctx, span, "device.Unlink", id)
	if err != nil {
		return err
	}
	if err := s.sessions.Unlink(ctx, id); err != nil {
		return record(span, publicErr(err, d.PublicID))
	}
	return nil
}

func (s *Service) linkVerb(ctx context.Context, op string, id uuid.UUID, fn func(context.Context) (LinkState, error)) (LinkState, error) {
	ctx, span := startWithID(ctx, op, id)
	defer span.End()

	d, err := s.load(ctx, span, op, id)
	if err != nil {
		return LinkState{}, err
	}
	st, err := fn(ctx)
	if err != nil {
		return LinkState{}, record(span, publicErr(err, d.PublicID))
	}
	return st, nil
}

func (s *Service) spendOrg(ctx context.Context) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	return s.throttle.Spend(ctx, LinkOrgRule(), "org:"+tc.OrgID.String())
}

func (s *Service) spend(ctx context.Context, r ratelimit.Rule, id uuid.UUID) error {
	return s.throttle.Spend(ctx, r, ratelimit.PrincipalSubject(ctx)+":device:"+id.String())
}

// SECURITY: the store filters by org only, so the project check here is what keeps a sibling project's device out of reach.
func (s *Service) load(ctx context.Context, span trace.Span, op string, id uuid.UUID) (*Device, error) {
	tc, d, err := s.locate(ctx, span, op, id)
	if err != nil {
		return nil, err
	}
	if d.ProjectID != tc.ProjectID {
		return nil, record(span, &NotFoundError{})
	}
	return d, nil
}

func (s *Service) locate(ctx context.Context, span trace.Span, op string, id uuid.UUID) (tenant.Context, *Device, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, nil, record(span, err)
	}
	d, err := s.store.ByID(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return tenant.Context{}, nil, record(span, &NotFoundError{})
		}
		span.RecordError(err)
		return tenant.Context{}, nil, s.unexpected(ctx, op+": load", err, "device_id", id)
	}
	if d.OrgID != tc.OrgID {
		return tenant.Context{}, nil, record(span, &NotFoundError{})
	}
	return tc, d, nil
}

func startWithID(ctx context.Context, name string, id uuid.UUID) (context.Context, trace.Span) {
	return tracer.Start(ctx, name, trace.WithAttributes(attribute.String("device.id", id.String())))
}

func record(span trace.Span, err error) error {
	span.RecordError(err)
	return err
}
