package apikey

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/publicid"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

//nolint:gochecknoglobals // OTel tracer is a package-level fixture, not runtime state.
var tracer = otel.Tracer("altalune.id/openwa/internal/apikey")

// Members is the org membership gate: RequireManager guards org and project keys, RequireMember guards a personal token and its use.
type Members interface {
	RequireManager(ctx context.Context, orgID, userID uuid.UUID) error
	RequireMember(ctx context.Context, orgID, userID uuid.UUID) error
}

// Projects lists an org's project ids, so a grant can only name the org's own projects.
type Projects interface {
	ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error)
}

// DevicePrefix is the device public id prefix; apikey never imports device, and a boot test pins it to device.PublicIDPrefix.
const DevicePrefix = "dev"

// DeletedDeviceLabel is what a key shows for a bound device that no longer exists; the stored UUID is never shown.
const DeletedDeviceLabel = "dev_deleted"

// DeviceResolver maps device public ids to the UUIDs a key stores, and back; unknown ids are absent from the result.
type DeviceResolver interface {
	DeviceIDs(ctx context.Context, publicIDs []string) (map[string]uuid.UUID, error)
	DevicePublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
}

// Service is the API key driving port. SECURITY: every caller-initiated write asks Members first — an owner or admin for an org or project key, the owner for a personal token.
type Service struct {
	store      Store
	scheme     Scheme
	members    Members
	projects   Projects
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	now        func() time.Time

	// Devices resolves device public ids; nil refuses every device id.
	Devices DeviceResolver
	// Audit records each mint, widening and revoke in the unit of work that saves it; the zero value records nothing.
	Audit audit.Recording
}

// NewService binds the service to its dependencies.
func NewService(store Store, scheme Scheme, members Members, projects Projects, log *slog.Logger, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{
		store:      store,
		scheme:     scheme,
		members:    members,
		projects:   projects,
		log:        log.With("module", "apikey"),
		unexpected: unexpected,
		now:        func() time.Time { return time.Now().UTC() },
	}
}

// Scheme returns the key scheme this service mints and resolves with.
func (s *Service) Scheme() Scheme { return s.scheme }

// Mint creates a new project key in the caller's project and returns it with its one-time plaintext secret.
func (s *Service) Mint(ctx context.Context, name string, scopes []string, resourceIDs []uuid.UUID, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.Mint")
	defer span.End()

	tc, err := s.mintGate(ctx, KindProject, scopes, expiresAt)
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
		attribute.String("project_id", tc.ProjectID.String()),
	)
	k, plaintext, err := s.scheme.Mint(tc.OrgID, tc.ProjectID, name, scopes, resourceIDs, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

// MintOrg creates a new org key reaching grant and returns it with its one-time plaintext secret.
func (s *Service) MintOrg(ctx context.Context, name string, scopes []string, grant ProjectGrant, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.MintOrg")
	defer span.End()

	tc, err := s.mintGate(ctx, KindOrg, scopes, expiresAt)
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()), attribute.Bool("apikey.all_projects", grant.All))
	if err := s.requireOrgProjects(ctx, tc.OrgID, grant.ProjectIDs); err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	k, plaintext, err := s.scheme.MintOrg(tc.OrgID, name, scopes, grant, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

// MintPersonal creates a personal access token for the caller inside their org, reaching grant.
func (s *Service) MintPersonal(ctx context.Context, name string, scopes []string, grant ProjectGrant, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.MintPersonal")
	defer span.End()

	tc, err := s.mintGate(ctx, KindPersonal, scopes, expiresAt)
	if err == nil {
		err = s.requireOrgProjects(ctx, tc.OrgID, grant.ProjectIDs)
	}
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()), attribute.Bool("apikey.all_projects", grant.All))
	k, plaintext, err := s.scheme.MintPersonal(tc.OrgID, tc.UserID, name, scopes, grant, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

func (s *Service) saveMinted(ctx context.Context, span trace.Span, tc tenant.Context, k *APIKey, plaintext string) (*APIKey, string, error) {
	k.CreatedBy = tc.UserID
	err := s.Audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if saveErr := s.store.Save(ctx, k); saveErr != nil {
			span.RecordError(saveErr)
			return audit.Event{}, s.unexpected(ctx, "apikey.Mint: save", saveErr,
				"org_id", tc.OrgID, "project_id", tc.ProjectID)
		}
		return keyEvent("apikey.created", k), nil
	})
	if err != nil {
		return nil, "", err
	}
	span.SetAttributes(attribute.String("apikey.id", k.ID.String()))
	return k, plaintext, nil
}

// List returns the project keys in projectID within the caller's tenant scope.
func (s *Service) List(ctx context.Context, projectID uuid.UUID) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.List")
	defer span.End()
	span.SetAttributes(attribute.String("project_id", projectID.String()))

	out, err := s.store.List(ctx, projectID)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.List: list", err, "project_id", projectID)
	}
	return out, nil
}

// ListOrg returns the org keys of the caller's org.
func (s *Service) ListOrg(ctx context.Context) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.ListOrg")
	defer span.End()

	out, err := s.store.ListOrg(ctx)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.ListOrg: list", err)
	}
	return out, nil
}

// ListPersonal returns the caller's own personal access tokens in the caller's org.
func (s *Service) ListPersonal(ctx context.Context) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.ListPersonal")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.store.ListPersonal(ctx, tc.UserID)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.ListPersonal: list", err)
	}
	return out, nil
}

// RevokePersonalOf permanently revokes every personal token userID holds in orgID; it is the org's member-removed hook. SECURITY: revoked is final; re-joining never revives a token.
func (s *Service) RevokePersonalOf(ctx context.Context, orgID, userID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "apikey.RevokePersonalOf")
	defer span.End()
	span.SetAttributes(attribute.String("org_id", orgID.String()), attribute.String("user_id", userID.String()))

	if err := s.store.RevokePersonal(tenant.WithOrg(ctx, orgID), userID, s.now()); err != nil {
		span.RecordError(err)
		return s.unexpected(ctx, "apikey.RevokePersonalOf", err, "org_id", orgID, "user_id", userID)
	}
	return nil
}

// GrantProjects widens an org key's or personal token's selected projects by projectIDs.
func (s *Service) GrantProjects(ctx context.Context, id uuid.UUID, projectIDs []uuid.UUID) (*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.GrantProjects")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	return s.promote(ctx, id, func(tc tenant.Context, k *APIKey) error {
		if err := s.requireOrgProjects(ctx, tc.OrgID, projectIDs); err != nil {
			return err
		}
		return k.GrantProjects(projectIDs)
	})
}

// GrantAllProjects promotes an org key or personal token to every project of its org; the promotion cannot be undone.
func (s *Service) GrantAllProjects(ctx context.Context, id uuid.UUID) (*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.GrantAllProjects")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	return s.promote(ctx, id, func(_ tenant.Context, k *APIKey) error { return k.GrantAllProjects() })
}

func (s *Service) promote(ctx context.Context, id uuid.UUID, widen func(tenant.Context, *APIKey) error) (*APIKey, error) {
	tc, k, err := s.loadForChange(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := widen(tc, k); err != nil {
		return nil, err
	}
	err = s.Audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if saveErr := s.store.Save(ctx, k); saveErr != nil {
			return audit.Event{}, s.unexpected(ctx, "apikey.promote: save", saveErr, "apikey_id", id)
		}
		return keyEvent("apikey.granted", k), nil
	})
	if err != nil {
		return nil, err
	}
	return k, nil
}

// Revoke marks a key permanently unusable in the caller's tenant scope.
func (s *Service) Revoke(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "apikey.Revoke")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	_, k, err := s.loadForChange(ctx, id)
	if err != nil {
		span.RecordError(err)
		return err
	}
	if k.RevokedAt == nil {
		now := s.now()
		k.RevokedAt = &now
	}
	return s.Audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if saveErr := s.store.Save(ctx, k); saveErr != nil {
			span.RecordError(saveErr)
			return audit.Event{}, s.unexpected(ctx, "apikey.Revoke: save", saveErr, "apikey_id", id)
		}
		return keyEvent("apikey.revoked", k), nil
	})
}

func keyEvent(action string, k *APIKey) audit.Event {
	return audit.Event{Action: action, TargetKind: "api_key", TargetID: k.ID.String(), ProjectID: k.ProjectID,
		Detail: map[string]string{"name": k.Name, "kind": string(k.Kind), "scopes": strings.Join(k.Scopes, " ")}}
}

// SECURITY: the one gate every mint passes — who may mint the kind, never a retired scope, and a lifetime within MaxLifetime.
func (s *Service) mintGate(ctx context.Context, kind Kind, scopes []string, expiresAt *time.Time) (tenant.Context, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, err
	}
	if err := s.requireMinter(ctx, kind, tc, scopes); err != nil {
		return tenant.Context{}, err
	}
	if err := requireMintable(scopes); err != nil {
		return tenant.Context{}, err
	}
	return tc, validateLifetime(expiresAt, s.now())
}

func (s *Service) requireMinter(ctx context.Context, kind Kind, tc tenant.Context, scopes []string) error {
	if kind == KindPersonal {
		return requireOwner(ctx, s.members, tc.OrgID, tc.UserID, scopes)
	}
	return s.members.RequireManager(ctx, tc.OrgID, tc.UserID)
}

// SECURITY: a personal token belongs to its owner alone — to anyone else it reads as absent — and every other kind needs an owner or admin.
func (s *Service) loadForChange(ctx context.Context, id uuid.UUID) (tenant.Context, *APIKey, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, nil, err
	}
	k, err := s.load(ctx, tc, id)
	if err != nil {
		return tenant.Context{}, nil, err
	}
	if k.Kind != KindPersonal {
		return tc, k, s.members.RequireManager(ctx, tc.OrgID, tc.UserID)
	}
	if tc.UserID == uuid.Nil || k.CreatedBy != tc.UserID {
		return tenant.Context{}, nil, &NotFoundError{}
	}
	return tc, k, s.members.RequireMember(ctx, tc.OrgID, tc.UserID)
}

func requireMintable(scopes []string) error {
	for _, sc := range scopes {
		if authn.Valid(sc) && !authn.Mintable(sc) {
			return &RetiredScopeError{Scope: sc}
		}
	}
	return nil
}

// SECURITY: the one owner rule, asked at mint and on every use — a member, and an owner or admin when the key holds an org-level scope; a key wider than its creator's role is *WiderThanCreatorError.
func requireOwner(ctx context.Context, m Members, orgID, userID uuid.UUID, scopes []string) error {
	if err := m.RequireMember(ctx, orgID, userID); err != nil {
		return err
	}
	if !hasOrgLevelScope(scopes) {
		return nil
	}
	err := m.RequireManager(ctx, orgID, userID)
	if ae, ok := apperror.AsAppError(err); ok && ae.Code() == apperror.CodeOrgManagerRequired {
		return &WiderThanCreatorError{}
	}
	return err
}

func withoutOrgLevelScopes(scopes []string) []string {
	return slices.DeleteFunc(slices.Clone(scopes), func(sc string) bool {
		level, ok := authn.LevelOf(sc)
		return ok && level == authn.LevelOrg
	})
}

func hasOrgLevelScope(scopes []string) bool {
	return slices.ContainsFunc(scopes, func(sc string) bool {
		level, ok := authn.LevelOf(sc)
		return ok && level == authn.LevelOrg
	})
}

// SECURITY: a key outside the caller's own project, or a granted key seen from a project, reports the same *NotFoundError as a missing id.
func (s *Service) load(ctx context.Context, tc tenant.Context, id uuid.UUID) (*APIKey, error) {
	k, err := s.store.ByID(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, s.unexpected(ctx, "apikey.load", err, "apikey_id", id)
	}
	if k.OrgID != tc.OrgID || k.ProjectID != tc.ProjectID {
		return nil, &NotFoundError{}
	}
	return k, nil
}

func (s *Service) requireOrgProjects(ctx context.Context, orgID uuid.UUID, projectIDs []uuid.UUID) error {
	if len(projectIDs) == 0 {
		return nil
	}
	owned, err := s.projects.ProjectIDs(ctx, orgID)
	if err != nil {
		return s.unexpected(ctx, "apikey: list org projects", err, "org_id", orgID)
	}
	for _, id := range projectIDs {
		if !slices.Contains(owned, id) {
			return &ProjectNotInOrgError{ProjectID: id.String()}
		}
	}
	return nil
}

// Authenticator turns a raw API key credential into a session.Principal.
type Authenticator struct {
	store   Store
	usage   *UsageWorker
	scheme  Scheme
	members CreatorRoles
	log     *slog.Logger
}

// CreatorRole is a key creator's standing in the key's org.
type CreatorRole struct {
	Member    bool
	Manager   bool
	Suspended bool
}

// CreatorRoles reads a key creator's standing in an org and whether they are suspended, in one lookup; a missing membership is a zero CreatorRole, not an error.
type CreatorRoles interface {
	CreatorRole(ctx context.Context, orgID, userID uuid.UUID) (CreatorRole, error)
}

// AuthenticatorOption configures an Authenticator.
type AuthenticatorOption func(*Authenticator)

// WithRefusalLog logs a warning each time a key is refused for its creator.
func WithRefusalLog(log *slog.Logger) AuthenticatorOption {
	return func(a *Authenticator) { a.log = log }
}

// NewAuthenticator binds an Authenticator to its store, usage recorder, key scheme and the membership gate a key's creator is checked against on every use. usage may be nil.
func NewAuthenticator(s Store, u *UsageWorker, scheme Scheme, members CreatorRoles, opts ...AuthenticatorOption) *Authenticator {
	a := &Authenticator{store: s, usage: u, scheme: scheme, members: members, log: slog.Default()}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// Scheme returns the key scheme this Authenticator resolves, so a surface gate never restates it.
func (a *Authenticator) Scheme() Scheme { return a.scheme }

var _ authn.Authenticator = (*Authenticator)(nil)

// Authenticate implements authn.Authenticator.
func (a *Authenticator) Authenticate(ctx context.Context, raw string) (session.Principal, error) {
	k, err := a.resolve(ctx, raw)
	if err != nil {
		return session.Principal{}, err
	}
	return principalFor(k), nil
}

// Authorize resolves raw and additionally requires scope on resourceID within orgID/projectID.
func (a *Authenticator) Authorize(ctx context.Context, raw, scope string, orgID, projectID, resourceID uuid.UUID) (session.Principal, error) {
	k, err := a.resolve(ctx, raw)
	if err != nil {
		return session.Principal{}, err
	}
	p := principalFor(k)
	if !p.ReachesProject(orgID, projectID) {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if !slices.Contains(p.Scopes, scope) || !p.ReachesResource(orgID, projectID, resourceID) {
		return session.Principal{}, &authn.InsufficientScopeError{Scope: scope}
	}
	return p, nil
}

// AuthorizeProject resolves raw and requires an unrestricted project-wide grant of scope.
func (a *Authenticator) AuthorizeProject(ctx context.Context, raw, scope string, orgID, projectID uuid.UUID) (session.Principal, error) {
	k, err := a.resolve(ctx, raw)
	if err != nil {
		return session.Principal{}, err
	}
	p := principalFor(k)
	if !p.ReachesProject(orgID, projectID) {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if !slices.Contains(p.Scopes, scope) || !p.ReachesWholeProject(orgID, projectID) {
		return session.Principal{}, &authn.InsufficientScopeError{Scope: scope}
	}
	return p, nil
}

// AuthorizeScope resolves raw, requires scope, and requires the key to reach orgID/projectID; the caller narrows to a resource with the returned principal's ReachesResource/ReachesWholeProject.
func (a *Authenticator) AuthorizeScope(ctx context.Context, raw, scope string, orgID, projectID uuid.UUID) (session.Principal, error) {
	k, err := a.resolve(ctx, raw)
	if err != nil {
		return session.Principal{}, err
	}
	p := principalFor(k)
	if !p.ReachesProject(orgID, projectID) {
		return session.Principal{}, &authn.UnauthorizedError{}
	}
	if !slices.Contains(p.Scopes, scope) {
		return session.Principal{}, &authn.InsufficientScopeError{Scope: scope}
	}
	return p, nil
}

// SECURITY: every rejection collapses to one opaque *authn.UnauthorizedError and a store failure is *authn.UnavailableError; the shape gate short-circuits on purpose because the prefix is public config, and equalizing it would buy a DoS amplifier.
func (a *Authenticator) resolve(ctx context.Context, raw string) (*APIKey, error) {
	if a.scheme.Authn().Looks(raw) != authn.ShapeAPIKey {
		return nil, &authn.UnauthorizedError{}
	}
	sum := sha256.Sum256([]byte(raw))
	k, err := a.store.BySecretHash(ctx, sum)
	if err != nil && !IsNotFoundError(err) {
		return nil, &authn.UnavailableError{Cause: err}
	}
	if err != nil || k == nil || !k.Usable(time.Now().UTC()) {
		return nil, &authn.UnauthorizedError{}
	}
	if err := a.requireLiveOwner(ctx, k); err != nil {
		if r, ok := errors.AsType[*creatorRefusal](err); ok {
			a.log.WarnContext(ctx, "apikey: key refused for its creator", "key_id", k.ID.String(), "org_id", k.OrgID.String(), "reason", r.reason)
			if r.suspended {
				ratelimit.RefundAttempt(ctx)
			}
		}
		return nil, ownerRefusal(err)
	}
	if a.usage != nil {
		a.usage.Record(k.ID, tenant.Context{OrgID: k.OrgID, ProjectID: k.ProjectID}, time.Now().UTC())
	}
	return k, nil
}

// SECURITY: every key acts for its creator. An org or project key needs a creator who still manages the org, whatever its scopes; a personal token needs a member, and a manager for an org-level scope. NOTE: an org or project key with no creator predates creators and keeps its scopes minus the org-level ones (owner decision 4).
func (a *Authenticator) requireLiveOwner(ctx context.Context, k *APIKey) error {
	if k.CreatedBy == uuid.Nil && k.Kind != KindPersonal {
		k.Scopes = withoutOrgLevelScopes(k.Scopes)
		return nil
	}
	if a.members == nil || k.CreatedBy == uuid.Nil {
		return &creatorRefusal{reason: "no creator"}
	}
	role, err := a.members.CreatorRole(tenant.WithOrg(ctx, k.OrgID), k.OrgID, k.CreatedBy)
	switch {
	case err != nil:
		return err
	case role.Suspended:
		return &creatorRefusal{reason: "creator suspended", suspended: true}
	case !role.Member:
		return &creatorRefusal{reason: "creator not a member"}
	case role.Manager:
		return nil
	case k.Kind != KindPersonal:
		return &creatorRefusal{reason: "creator not a manager"}
	case hasOrgLevelScope(k.Scopes):
		return &creatorRefusal{reason: "scope wider than creator"}
	}
	return nil
}

// SECURITY: suspended marks a genuine key, which gives back the per-IP charge although its refusal stays a masked 401.
type creatorRefusal struct {
	reason    string
	suspended bool
}

func (e *creatorRefusal) Error() string { return "apikey: refused for creator: " + e.reason }

// NOTE: a creator refusal is a 401; any other error is a store failure.
func ownerRefusal(err error) error {
	if _, ok := errors.AsType[*creatorRefusal](err); ok {
		return &authn.UnauthorizedError{}
	}
	return &authn.UnavailableError{Cause: err}
}

// SECURITY: a key is not a person, so UserID stays nil and no secret travels with the principal.
func principalFor(k *APIKey) session.Principal {
	return session.Principal{
		UserID:          uuid.Nil,
		KeyID:           k.ID,
		Name:            k.Name,
		Source:          session.SourceAPIKey,
		Scopes:          slices.Clone(k.Scopes),
		ActiveOrgID:     k.OrgID,
		ActiveProjectID: k.ProjectID,
		ProjectIDs:      k.ReachableProjects(),
		AllProjects:     k.AllProjects,
		ResourceIDs:     slices.Clone(k.ResourceIDs),
		IssuedAt:        k.CreatedAt,
	}
}

// ResourceIDs turns mint-time resource references into stored ids: a dev_ public id becomes its device's UUID, any other entry must be a UUID. SECURITY: the manager gate runs before any device lookup, and a device binding is refused unless every scope is authn.DeviceBindable.
func (s *Service) ResourceIDs(ctx context.Context, scopes, raw []string) ([]uuid.UUID, error) {
	ctx, span := tracer.Start(ctx, "apikey.ResourceIDs")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.members.RequireManager(ctx, tc.OrgID, tc.UserID); err != nil {
		span.RecordError(err)
		return nil, err
	}

	var devicesWanted []string
	for _, r := range raw {
		if r = strings.TrimSpace(r); strings.HasPrefix(r, DevicePrefix+"_") {
			if !publicid.Valid(DevicePrefix, r) {
				return nil, &InvalidResourceError{Raw: r}
			}
			devicesWanted = append(devicesWanted, r)
		}
	}
	if len(devicesWanted) > 0 && hasUnbindableScope(scopes) {
		return nil, &DeviceBindingScopeError{}
	}
	resolved := map[string]uuid.UUID{}
	if len(devicesWanted) > 0 {
		if s.Devices == nil {
			return nil, &InvalidResourceError{Raw: devicesWanted[0]}
		}
		if resolved, err = s.Devices.DeviceIDs(ctx, devicesWanted); err != nil {
			span.RecordError(err)
			return nil, s.unexpected(ctx, "apikey.ResourceIDs: resolve devices", err)
		}
	}
	out := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		id, ok := resolved[r]
		if !ok {
			parsed, err := uuid.Parse(r)
			if err != nil || strings.HasPrefix(r, DevicePrefix+"_") {
				return nil, &InvalidResourceError{Raw: r}
			}
			id = parsed
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}

// ResourceLabels renders a key's stored resource ids for output: a device's UUID becomes its public id; on a key whose scopes are all device-bindable an id that is no longer a device renders DeletedDeviceLabel, never the UUID.
func (s *Service) ResourceLabels(ctx context.Context, k *APIKey) ([]string, error) {
	ctx, span := tracer.Start(ctx, "apikey.ResourceLabels")
	defer span.End()

	out := make([]string, 0, len(k.ResourceIDs))
	names := map[uuid.UUID]string{}
	if s.Devices != nil && len(k.ResourceIDs) > 0 {
		var err error
		if names, err = s.Devices.DevicePublicIDs(ctx, k.ResourceIDs); err != nil {
			span.RecordError(err)
			return nil, s.unexpected(ctx, "apikey.ResourceLabels: resolve devices", err)
		}
	}
	deviceOnly := len(k.Scopes) > 0 && !hasUnbindableScope(k.Scopes)
	for _, id := range k.ResourceIDs {
		label, ok := names[id]
		switch {
		case ok:
		case deviceOnly:
			label = DeletedDeviceLabel
		default:
			label = id.String()
		}
		out = append(out, label)
	}
	return out, nil
}

func hasUnbindableScope(scopes []string) bool {
	return slices.ContainsFunc(scopes, func(sc string) bool { return !authn.DeviceBindable(sc) })
}
