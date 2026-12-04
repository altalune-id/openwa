package audit_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/pgtest"
	"altalune.id/openwa/schema"
)

func newRecorder(t *testing.T) (*audit.Recorder, tenant.UnitOfWork) {
	t.Helper()
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	pc := tenant.NewPgConn(sqlDB)
	return audit.NewRecorder(db.DBConfig{Schema: h.Schema, TablePrefix: cfg.DB.TablePrefix}, db.Pool{W: sqlDB, R: sqlDB}, pc), tenant.NewUnitOfWork(pc)
}

func scoped(orgID uuid.UUID) context.Context {
	return tenant.Into(context.Background(), tenant.Context{OrgID: orgID})
}

func TestRecord_RefusesOutsideUnitOfWork(t *testing.T) {
	rec, _ := newRecorder(t)
	err := rec.Record(scoped(uuid.New()), audit.Event{Action: "invite.sent"})
	require.True(t, audit.IsNoUnitOfWorkError(err), "got %v", err)
}

func TestRecord_RedactsDetailAndNamesTheActor(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID, userID := uuid.New(), uuid.New()
	ctx := session.PrincipalInto(scoped(orgID), session.Principal{UserID: userID, Email: "a@b.co"})
	require.NoError(t, uow(ctx, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "apikey.created", Detail: map[string]string{"name": "ci", "secret": "sk_live"}})
	}))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, map[string]string{"name": "ci"}, entries[0].Detail, "a key off the allowlist never reaches the log")
	require.Equal(t, audit.ActorUser, entries[0].ActorKind)
	require.Equal(t, userID, entries[0].ActorID)
	require.Equal(t, "a@b.co", entries[0].ActorEmail)
}

func TestAudit_StdioActor(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID := uuid.New()
	for action, p := range map[string]session.Principal{
		"device.created": session.System(orgID, uuid.Nil, nil),
		"device.reaped":  {},
	} {
		require.NoError(t, uow(session.PrincipalInto(scoped(orgID), p), func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: action})
		}))
	}
	entries, err := rec.List(scoped(orgID), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	got := map[string]audit.Entry{}
	for _, e := range entries {
		got[e.Action] = e
	}
	require.Equal(t, audit.ActorSystem, got["device.created"].ActorKind)
	require.Equal(t, map[string]string{"actor": "stdio"}, got["device.created"].Detail)
	require.Equal(t, audit.ActorSystem, got["device.reaped"].ActorKind)
	require.Empty(t, got["device.reaped"].Detail, "a background job names no actor")
}

func TestAudit_CallerCannotSupplyActor(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID := uuid.New()
	require.NoError(t, uow(session.PrincipalInto(scoped(orgID), session.Principal{UserID: uuid.New()}), func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "device.created", Detail: map[string]string{"actor": "x", "name": "d"}})
	}))
	entries, err := rec.List(scoped(orgID), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, map[string]string{"name": "d"}, entries[0].Detail)
}

func TestAudit_StdioActorOnlyWhenTheKindIsSystem(t *testing.T) {
	rec, uow := newRecorder(t)
	orgID, userID := uuid.New(), uuid.New()
	p := session.System(orgID, uuid.Nil, nil)
	p.UserID = userID
	require.NoError(t, uow(session.PrincipalInto(scoped(orgID), p), func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "device.created"})
	}))
	entries, err := rec.List(scoped(orgID), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, audit.ActorUser, entries[0].ActorKind)
	require.Empty(t, entries[0].Detail, "actor=stdio names only a system entry")
}

func TestList_OwnOrgOnlyNewestFirst(t *testing.T) {
	rec, uow := newRecorder(t)
	own, other := uuid.New(), uuid.New()
	for _, action := range []string{"first", "second"} {
		require.NoError(t, uow(scoped(own), func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: action})
		}))
		time.Sleep(2 * time.Millisecond)
	}
	require.NoError(t, uow(scoped(other), func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "foreign"})
	}))
	entries, err := rec.List(scoped(own), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, "second", entries[0].Action)
	require.Equal(t, "first", entries[1].Action)
}

func TestRecording_RollsBackTheEntryWithAFailedWrite(t *testing.T) {
	rec, uow := newRecorder(t)
	ctx := scoped(uuid.New())
	r := audit.Recording{UoW: uow, Rec: rec}
	require.NoError(t, r.Do(ctx, func(context.Context) (audit.Event, error) { return audit.Event{Action: "kept"}, nil }))
	require.Error(t, r.Do(ctx, func(context.Context) (audit.Event, error) { return audit.Event{Action: "dropped"}, context.Canceled }))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "kept", entries[0].Action)
}
