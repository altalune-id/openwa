package controlplane_test

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	apikeyv1 "altalune.id/openwa/gen/go/apikey/v1"
	webhookv1 "altalune.id/openwa/gen/go/webhook/v1"
	"altalune.id/openwa/gen/go/webhook/v1/webhookv1connect"
	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/controlplane"
	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/sealer"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/testutil/fakes"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/internal/webhook"
	"altalune.id/openwa/schema"
)

const hookURL = "https://hooks.example.com/in"

type whDevices struct{ svc *device.Service }

func (s whDevices) ResolveID(ctx context.Context, publicID string) (uuid.UUID, error) {
	d, err := s.svc.Resolve(ctx, publicID)
	if device.IsNotFoundError(err) {
		return uuid.Nil, &webhook.DeviceNotFoundError{ID: publicID}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return d.ID, nil
}

type whHarness struct {
	t        *testing.T
	orgID    uuid.UUID
	manager  uuid.UUID
	member   uuid.UUID
	projA    *project.Project
	projB    *project.Project
	devA     *device.Device
	devB     *device.Device
	devSib   *device.Device
	svc      *webhook.Service
	store    webhook.Store
	outbox   *fakes.Outbox
	keys     *fakes.APIKey
	orgs     *fakes.Org
	projs    *fakes.Project
	devStore *fakes.Device
}

type pgSeed struct {
	store webhook.Store
	sqlDB *sql.DB
	pfx   string
}

func newWhHarness(t *testing.T, pg bool) *whHarness {
	t.Helper()
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reporter := apperror.NewReporter(log, false)
	h := &whHarness{t: t, manager: uuid.New(), member: uuid.New(), outbox: fakes.NewOutbox(), keys: fakes.NewAPIKey(), orgs: fakes.NewOrg(), projs: fakes.NewProject(), devStore: fakes.NewDevice()}

	o, err := org.NewOrg("acme", "Acme", h.manager)
	require.NoError(t, err)
	h.orgID = o.ID
	require.NoError(t, h.orgs.Save(ctx, o))
	for user, role := range map[uuid.UUID]org.Role{h.manager: org.RoleOwner, h.member: org.RoleMember} {
		m, err := org.NewMembership(o.ID, user, role)
		require.NoError(t, err)
		require.NoError(t, h.orgs.SaveMembership(ctx, m))
	}
	h.projA, err = project.New(o.ID, "pa", "Project A")
	require.NoError(t, err)
	h.projB, err = project.New(o.ID, "pb", "Project B")
	require.NoError(t, err)
	require.NoError(t, h.projs.Save(ctx, h.projA))
	require.NoError(t, h.projs.Save(ctx, h.projB))
	mkDevice := func(p *project.Project, name string) *device.Device {
		d, err := device.New(o.ID, p.ID, fakes.DevicePublicID(), name)
		require.NoError(t, err)
		h.devStore.Seed(d)
		return d
	}
	h.devA, h.devB, h.devSib = mkDevice(h.projA, "a-01"), mkDevice(h.projA, "a-02"), mkDevice(h.projB, "b-01")

	if pg {
		seed := newWhPostgres(t)
		h.store = seed.store
		seed.insert(t, h)
	} else {
		h.store = fakes.NewWebhookStore()
	}
	key, err := sealer.GenerateKey()
	require.NoError(t, err)
	sl, err := sealer.New(key)
	require.NoError(t, err)
	devSvc := h.deviceService(log, reporter)
	h.svc = webhook.NewService(h.store, log, reporter.Unexpected, sl, h.outbox, whSlugs{}, whDevices{svc: devSvc})
	return h
}

func (h *whHarness) deviceService(log *slog.Logger, reporter *apperror.Reporter) *device.Service {
	return device.NewService(h.devStore, log, reporter.Unexpected, fakes.UnitOfWork, fakes.NewDeviceSessions(), "")
}

type whSlugs struct{}

func (whSlugs) SlugOf(context.Context, uuid.UUID) (string, error) { return "pa", nil }

// SECURITY: binds the store to a NOBYPASSRLS app role, so the RLS policies apply to every webhook call.
func newWhPostgres(t *testing.T) *pgSeed {
	t.Helper()
	hd := pgtest.New(t)
	suffix := strings.ToLower(strings.ReplaceAll(uuid.NewString()[:12], "-", ""))
	ownerRole, appRole, pfx := "openwa_cpown_"+suffix, "openwa_cpapp_"+suffix, "c"+suffix+"_"
	admin, err := db.Open(t.Context(), db.DBConfig{DSN: hd.DSN}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	pgtest.CreateRole(t, admin, ownerRole, "NOLOGIN BYPASSRLS")
	_, err = admin.ExecContext(t.Context(), fmt.Sprintf(`GRANT USAGE, CREATE ON SCHEMA public TO %q`, ownerRole))
	require.NoError(t, err)
	pgtest.CreateRole(t, admin, appRole, "LOGIN PASSWORD 'pw' NOBYPASSRLS")
	_, err = admin.ExecContext(t.Context(), fmt.Sprintf(`GRANT USAGE ON SCHEMA public TO %q`, appRole))
	require.NoError(t, err)
	for _, stmt := range []string{
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %[2]q`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO %[2]q`,
	} {
		_, err = admin.ExecContext(t.Context(), fmt.Sprintf(stmt, ownerRole, appRole))
		require.NoError(t, err)
	}
	migDB, err := db.Open(t.Context(), db.DBConfig{DSN: hd.DSN, Role: ownerRole, MaxOpenConns: 1}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = migDB.Close() })
	cfg := config.Defaults()
	cfg.DB.Schema = "public"
	cfg.DB.TablePrefix = pfx
	cfg.DB.AllowBypassRLS = false
	cfg.Tenant.RLSEnforce = true
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))
	appConn, err := db.Open(t.Context(), db.DBConfig{DSN: pgtest.DSNWithUser(t, hd.DSN, appRole, "pw"), MaxOpenConns: 2}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = appConn.Close() })
	store := webhook.NewStore(db.DBConfig{Schema: "public", TablePrefix: pfx}, db.Pool{W: appConn, R: appConn}, tenant.NewPgConn(appConn))
	return &pgSeed{store: store, sqlDB: migDB, pfx: pfx}
}

func (s *pgSeed) insert(t *testing.T, h *whHarness) {
	t.Helper()
	now := time.Now().UTC()
	exec := func(q string, args ...any) {
		_, err := s.sqlDB.ExecContext(t.Context(), q, args...)
		require.NoError(t, err)
	}
	for _, u := range []uuid.UUID{h.manager, h.member} {
		exec("INSERT INTO public."+s.pfx+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, $3, $3)", u, u.String()+"@example.com", now)
	}
	exec("INSERT INTO public."+s.pfx+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1, 'acme', 'Acme', $2, $3, $3)", h.orgID, h.manager, now)
	for _, p := range []*project.Project{h.projA, h.projB} {
		exec("INSERT INTO public."+s.pfx+"projects (id, org_id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $6)", p.ID, h.orgID, p.Slug, p.Name, h.manager, now)
	}
	for _, d := range []*device.Device{h.devA, h.devB, h.devSib} {
		exec("INSERT INTO public."+s.pfx+"devices (id, public_id, org_id, project_id, name, rules, version, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, '{}'::jsonb, 1, $6, $6)", d.ID, d.PublicID, d.OrgID, d.ProjectID, d.Name, now)
	}
}

func (h *whHarness) person(user uuid.UUID, scopes ...string) session.Principal {
	return session.Principal{Source: session.SourceToken, UserID: user, Email: "a@b", ActiveOrgID: h.orgID, ActiveProjectID: h.projA.ID, Scopes: scopes}
}

func (h *whHarness) serve(p session.Principal) webhookv1connect.WebhookServiceClient {
	h.t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reporter := apperror.NewReporter(log, false)
	orgSvc := org.NewService(h.orgs, capabilities.Capabilities{OrgCreation: true}, log, reporter.Unexpected, fakes.UnitOfWork)
	projectSvc := project.NewService(h.projs, log, reporter.Unexpected, fakes.UnitOfWork)
	kernel := &platform.Kernel{Log: log, Reporter: reporter, Verifier: stubVerifier{principal: fullTokenGrant(p)}}
	srv := controlplane.New(nil, kernel, nil, nil, orgSvc, projectSvc, nil, nil, nil, nil, nil, nil, h.deviceService(log, reporter))
	srv.Authn = authn.Chain{apikey.NewAuthenticator(h.keys, nil, apikey.Scheme{}, fakes.NewMembers()), tokens.NewAuthenticator(kernel.Verifier, authn.Scheme{Prefix: apikey.DefaultPrefix})}
	resource, err := tokens.NewResource("https://app.example.com/api")
	require.NoError(h.t, err)
	srv.Resource = &resource
	srv.Webhooks = h.svc
	ts := httptest.NewServer(srv.Handler(""))
	h.t.Cleanup(ts.Close)
	return webhookv1connect.NewWebhookServiceClient(http.DefaultClient, ts.URL+"/api")
}

func (h *whHarness) tctx(project *project.Project) context.Context {
	return tenant.Into(context.Background(), tenant.Context{OrgID: h.orgID, ProjectID: project.ID, UserID: h.manager})
}

func (h *whHarness) seed(p *project.Project, deviceID string, types ...events.Type) (*webhook.Endpoint, string) {
	h.t.Helper()
	e, secret, err := h.svc.Create(h.tctx(p), hookURL, "seed", types, deviceID)
	require.NoError(h.t, err)
	return e, secret
}

func (h *whHarness) mintKey(scopes []string, resourceIDs []uuid.UUID) string {
	h.t.Helper()
	k, plain, err := apikey.Scheme{}.Mint(h.orgID, h.projA.ID, "wh-key", scopes, resourceIDs, nil, time.Now().UTC())
	require.NoError(h.t, err)
	h.keys.Seed(k)
	return plain
}

func whReq[T any](msg *T) *connect.Request[T] { return bearer(msg) }

func requireCode(t *testing.T, err error, want connect.Code, wantRef string) {
	t.Helper()
	require.Equal(t, want, connectCode(err), "err: %v", err)
	if wantRef != "" {
		require.Equal(t, wantRef, appErrorDetail(t, err).GetCode())
	}
}

func matched() []string { return []string{string(events.MessageMatched)} }

func TestWebhookService_WritesRefuseNonManager(t *testing.T) {
	h := newWhHarness(t, false)
	e, _ := h.seed(h.projA, h.devA.PublicID, events.MessageMatched)
	before, err := h.store.ByID(h.tctx(h.projA), e.ID)
	require.NoError(t, err)
	c := h.serve(h.person(h.member))
	ctx := context.Background()
	id := e.ID.String()

	_, err = c.CreateWebhook(ctx, whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devB.PublicID, Url: hookURL + "/2", EventTypes: matched()}))
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)
	_, err = c.UpdateWebhook(ctx, whReq(&webhookv1.UpdateWebhookRequest{Id: id, Url: hookURL + "/x", EventTypes: matched(), Active: true}))
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)
	_, err = c.DeleteWebhook(ctx, whReq(&webhookv1.DeleteWebhookRequest{Id: id}))
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)
	_, err = c.RotateWebhookSecret(ctx, whReq(&webhookv1.RotateWebhookSecretRequest{Id: id}))
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)
	_, err = c.TestWebhook(ctx, whReq(&webhookv1.TestWebhookRequest{Id: id}))
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)

	list, err := h.store.List(h.tctx(h.projA), h.orgID, h.projA.ID)
	require.NoError(t, err)
	require.Len(t, list, 1, "no row was added or removed")
	after, err := h.store.ByID(h.tctx(h.projA), e.ID)
	require.NoError(t, err)
	require.Equal(t, before.URL, after.URL)
	require.Equal(t, before.Secrets, after.Secrets, "the secret was not rotated")
	require.Empty(t, h.outbox.Entries(), "no ping was queued")
}

func TestWebhookService_WritesRefuseKey(t *testing.T) {
	h := newWhHarness(t, false)
	key := h.mintKey([]string{authn.ScopeWebhooksWrite}, nil)
	req := connect.NewRequest(&webhookv1.CreateWebhookRequest{Url: hookURL, EventTypes: []string{string(events.PostPublished)}})
	withKey(key)(req.Header())
	_, err := h.serve(h.person(h.manager)).CreateWebhook(context.Background(), req)
	requireCode(t, err, connect.CodePermissionDenied, apperror.CodeOrgManagerRequired)
}

// SECURITY: a token creates only a number-scoped endpoint, never a project-wide one that would see every number's events.
func TestWebhookService_TokenCreateNeedsDevice(t *testing.T) {
	h := newWhHarness(t, false)
	c := h.serve(h.person(h.manager))
	_, err := c.CreateWebhook(context.Background(), whReq(&webhookv1.CreateWebhookRequest{Url: hookURL, EventTypes: matched()}))
	requireCode(t, err, connect.CodeInvalidArgument, apperror.CodeWebhookTokenDeviceRequired)

	resp, err := c.CreateWebhook(context.Background(), whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devA.PublicID, Url: hookURL, EventTypes: matched()}))
	require.NoError(t, err)
	require.Equal(t, h.devA.PublicID, resp.Msg.GetWebhook().GetDeviceId())
}

func TestWebhookService_RefusesForeignDevice(t *testing.T) {
	h := newWhHarness(t, false)
	_, err := h.serve(h.person(h.manager)).CreateWebhook(context.Background(), whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devSib.PublicID, Url: hookURL, EventTypes: matched()}))
	requireCode(t, err, connect.CodeNotFound, apperror.CodeWebhookDeviceNotFound)
}

func TestWebhookService_MissingScope(t *testing.T) {
	h := newWhHarness(t, false)
	c := h.serve(h.person(h.manager, authn.ScopeWebhooksRead))
	_, err := c.CreateWebhook(context.Background(), whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devA.PublicID, Url: hookURL, EventTypes: matched()}))
	require.Equal(t, connect.CodePermissionDenied, connectCode(err), "err: %v", err)
	var cerr *connect.Error
	require.ErrorAs(t, err, &cerr)
	challenge := cerr.Meta().Get("WWW-Authenticate")
	require.Contains(t, challenge, "insufficient_scope")
	require.Contains(t, challenge, authn.ScopeWebhooksWrite)
}

func TestWebhookService_UpdateKeepsDevice(t *testing.T) {
	h := newWhHarness(t, false)
	e, _ := h.seed(h.projA, h.devA.PublicID, events.MessageMatched)
	resp, err := h.serve(h.person(h.manager)).UpdateWebhook(context.Background(), whReq(&webhookv1.UpdateWebhookRequest{Id: e.ID.String(), Url: hookURL + "/new", EventTypes: matched(), Active: true}))
	require.NoError(t, err)
	require.Equal(t, h.devA.PublicID, resp.Msg.GetWebhook().GetDeviceId())
	require.Equal(t, hookURL+"/new", resp.Msg.GetWebhook().GetUrl())
}

func TestWebhookService_SecretOnlyOnCreateAndRotate(t *testing.T) {
	h := newWhHarness(t, false)
	c := h.serve(h.person(h.manager))
	ctx := context.Background()

	created, err := c.CreateWebhook(ctx, whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devA.PublicID, Url: hookURL, EventTypes: matched()}))
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(created.Msg.GetSecret(), "whsec_"))
	require.Equal(t, "no-store", created.Header().Get("Cache-Control"))
	id := created.Msg.GetWebhook().GetId()

	rotated, err := c.RotateWebhookSecret(ctx, whReq(&webhookv1.RotateWebhookSecretRequest{Id: id}))
	require.NoError(t, err)
	require.NotEmpty(t, rotated.Msg.GetSecret())
	require.NotEqual(t, created.Msg.GetSecret(), rotated.Msg.GetSecret())
	require.Equal(t, "no-store", rotated.Header().Get("Cache-Control"))
	require.NotEmpty(t, rotated.Msg.GetWebhook().GetSecondarySecretHint())

	list, err := c.ListWebhooks(ctx, whReq(&webhookv1.ListWebhooksRequest{}))
	require.NoError(t, err)
	get, err := c.GetWebhook(ctx, whReq(&webhookv1.GetWebhookRequest{Id: id}))
	require.NoError(t, err)
	upd, err := c.UpdateWebhook(ctx, whReq(&webhookv1.UpdateWebhookRequest{Id: id, Url: hookURL, EventTypes: matched(), Active: true}))
	require.NoError(t, err)
	for name, msg := range map[string]proto.Message{"list": list.Msg, "get": get.Msg, "update": upd.Msg} {
		body, err := protojson.Marshal(msg)
		require.NoError(t, err)
		require.NotContains(t, string(body), created.Msg.GetSecret(), name)
		require.NotContains(t, string(body), rotated.Msg.GetSecret(), name)
	}
}

func TestWebhookService_TestDeliversToPinnedDeviceOnly(t *testing.T) {
	h := newWhHarness(t, false)
	a, _ := h.seed(h.projA, h.devA.PublicID, events.MessageMatched)
	h.seed(h.projA, h.devB.PublicID, events.MessageMatched)
	_, err := h.serve(h.person(h.manager)).TestWebhook(context.Background(), whReq(&webhookv1.TestWebhookRequest{Id: a.ID.String()}))
	require.NoError(t, err)
	entries := h.outbox.Entries()
	require.Len(t, entries, 1)
	require.Equal(t, a.ID.String(), entries[0].Target)
}

func TestWebhookService_DuplicateIsAlreadyExists(t *testing.T) {
	h := newWhHarness(t, true)
	c := h.serve(h.person(h.manager))
	req := func() *connect.Request[webhookv1.CreateWebhookRequest] {
		return whReq(&webhookv1.CreateWebhookRequest{DeviceId: h.devA.PublicID, Url: hookURL, EventTypes: matched()})
	}
	_, err := c.CreateWebhook(context.Background(), req())
	require.NoError(t, err)
	_, err = c.CreateWebhook(context.Background(), req())
	requireCode(t, err, connect.CodeAlreadyExists, apperror.CodeWebhookDuplicateEndpoint)
}

func TestWebhookService_DeliveryLimit(t *testing.T) {
	h := newWhHarness(t, false)
	e, _ := h.seed(h.projA, h.devA.PublicID, events.MessageMatched)
	c := h.serve(h.person(h.manager))
	ctx := context.Background()
	for range 25 {
		_, err := c.TestWebhook(ctx, whReq(&webhookv1.TestWebhookRequest{Id: e.ID.String()}))
		require.NoError(t, err)
	}
	resp, err := c.ListWebhookDeliveries(ctx, whReq(&webhookv1.ListWebhookDeliveriesRequest{Id: e.ID.String()}))
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetDeliveries(), 20, "limit 0 lists 20")
	resp, err = c.ListWebhookDeliveries(ctx, whReq(&webhookv1.ListWebhookDeliveriesRequest{Id: e.ID.String(), Limit: 50}))
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetDeliveries(), 25)
	for _, limit := range []int32{51, -1} {
		_, err = c.ListWebhookDeliveries(ctx, whReq(&webhookv1.ListWebhookDeliveriesRequest{Id: e.ID.String(), Limit: limit}))
		requireCode(t, err, connect.CodeInvalidArgument, apperror.CodeWebhookInvalidDeliveryLimit)
	}
}

func TestWebhookService_DeviceBoundKeyRefused(t *testing.T) {
	h := newWhHarness(t, false)
	h.seed(h.projA, h.devA.PublicID, events.MessageMatched)
	key := h.mintKey([]string{authn.ScopeWebhooksRead}, []uuid.UUID{h.devA.ID})
	req := connect.NewRequest(&webhookv1.ListWebhooksRequest{})
	withKey(key)(req.Header())
	resp, err := h.serve(h.person(h.manager)).ListWebhooks(context.Background(), req)
	require.Equal(t, connect.CodePermissionDenied, connectCode(err), "err: %v", err)
	require.Nil(t, resp, "nothing is listed")

	f := newAPIKeyFixture(t)
	f.devices.Add("dev_V1StGXR8Z5jdHi6B", uuid.New())
	mint := connect.NewRequest(&apikeyv1.CreateRequest{
		ProjectId: f.project.ID.String(), Name: "bound", Scopes: []string{authn.ScopeWebhooksRead},
		ResourceIds: []string{"dev_V1StGXR8Z5jdHi6B"}, ExpiresAt: timestamppb.New(time.Now().Add(24 * time.Hour)),
	})
	withBearer(mint.Header())
	_, err = f.client().Create(t.Context(), mint)
	require.Equal(t, connect.CodeInvalidArgument, connectCode(err), "minting the pair is refused: %v", err)
	require.Empty(t, f.store.All())
}

// SECURITY: the store must answer an endpoint of a sibling project as absent; this runs on a NOBYPASSRLS role so the policies, not a fake, decide.
func TestWebhookService_SiblingProjectEndpointIsNotFound(t *testing.T) {
	h := newWhHarness(t, true)
	sibling, _ := h.seed(h.projB, "", events.PostPublished)
	c := h.serve(h.person(h.manager))
	ctx := context.Background()
	id := sibling.ID.String()

	_, err := c.GetWebhook(ctx, whReq(&webhookv1.GetWebhookRequest{Id: id}))
	requireCode(t, err, connect.CodeNotFound, apperror.CodeWebhookEndpointNotFound)
	_, err = c.UpdateWebhook(ctx, whReq(&webhookv1.UpdateWebhookRequest{Id: id, Url: hookURL + "/z", EventTypes: []string{string(events.PostPublished)}, Active: true}))
	requireCode(t, err, connect.CodeNotFound, apperror.CodeWebhookEndpointNotFound)
	_, err = c.DeleteWebhook(ctx, whReq(&webhookv1.DeleteWebhookRequest{Id: id}))
	requireCode(t, err, connect.CodeNotFound, apperror.CodeWebhookEndpointNotFound)

	got, err := h.store.ByID(h.tctx(h.projB), sibling.ID)
	require.NoError(t, err, "the sibling's endpoint is untouched")
	require.Equal(t, hookURL, got.URL)
}
