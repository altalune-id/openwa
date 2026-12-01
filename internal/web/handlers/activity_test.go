package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/web/handlers"
)

type stubActivity struct{ entries []audit.Entry }

func (s stubActivity) List(context.Context, audit.Filter) ([]audit.Entry, error) {
	return s.entries, nil
}

func activityMux(t *testing.T, f *handlerFixture) (*http.ServeMux, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner, member := uuid.New(), uuid.New()
	o, err := f.Orgs.Create(ctx, org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: owner})
	require.NoError(t, err)
	_, err = f.Orgs.AddMember(tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: owner}), o.ID, member, org.RoleMember)
	require.NoError(t, err)
	mux := http.NewServeMux()
	handlers.NewActivityHandler(f.Deps, f.Orgs, stubActivity{entries: []audit.Entry{{
		ActorKind: audit.ActorUser, ActorEmail: "owner@example.com", Action: "invite.sent",
		Detail: map[string]string{"email": "new@example.com"}, OccurredAt: time.Now().UTC(),
	}}}).Register(mux)
	return mux, owner, member
}

func TestActivity_MemberGetsNotFound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, _, member := activityMux(t, f)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/orgs/acme/activity", "", session.Principal{UserID: member}))
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.NotContains(t, rec.Body.String(), "new@example.com")
}

func TestActivity_OwnerSeesEntries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, owner, _ := activityMux(t, f)
	body := getPage(t, mux, f, "/orgs/acme/activity", session.Principal{UserID: owner})
	require.Contains(t, body, "owner@example.com")
	require.Contains(t, body, "new@example.com")
	require.Contains(t, body, "invite.sent")
}

func TestActivity_LimitEventsShowLabelsNotRawKeys(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	owner := uuid.New()
	_, err := f.Orgs.Create(ctx, org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: owner})
	require.NoError(t, err)
	now := time.Now().UTC()
	mux := http.NewServeMux()
	handlers.NewActivityHandler(f.Deps, f.Orgs, stubActivity{entries: []audit.Entry{
		{ActorKind: audit.ActorStaff, ActorEmail: "staff@example.com", Action: "limit.override_set", TargetKind: "org",
			Detail: map[string]string{"key": "org.members", "value": "1"}, OccurredAt: now},
		{ActorKind: audit.ActorStaff, ActorEmail: "staff@example.com", Action: "limit.override_set", TargetKind: "project",
			Detail: map[string]string{"key": "project.devices", "value": "-1"}, OccurredAt: now},
		{ActorKind: audit.ActorStaff, ActorEmail: "staff@example.com", Action: "limit.plan_cleared", TargetKind: "plan",
			Detail: map[string]string{"key": "user.orgs_created"}, OccurredAt: now},
	}}).Register(mux)
	body := getPage(t, mux, f, "/orgs/acme/activity", session.Principal{UserID: owner})
	require.Contains(t, body, "activity.limit.org_members: <bdi>1</bdi>")
	require.Contains(t, body, "activity.limit.project_devices: <bdi>activity.limit_unlimited</bdi>")
	require.Contains(t, body, "activity.limit.user_orgs_created")
	for _, raw := range []string{" org.members", " project.devices", " user.orgs_created", ">-1<"} {
		require.NotContains(t, body, raw)
	}
}

func TestActivity_EveryLimitHasALabel(t *testing.T) {
	t.Parallel()
	b := i18n.NewEmbeddedBundle(i18n.EnUS)
	for _, loc := range b.All() {
		tr := b.For(loc)
		for _, def := range limits.Catalogue() {
			key := handlers.ActivityLimitLabelKey(string(def.Key))
			require.NotEqual(t, key, tr.T(key), "%s has no label in %s", def.Key, loc)
		}
		require.NotEqual(t, "activity.limit_unlimited", tr.T("activity.limit_unlimited"), loc)
	}
}
