package controlplane

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
)

type twoOrgs []*org.Org

func (o twoOrgs) List(context.Context, uuid.UUID) ([]*org.Org, error) { return o, nil }

func (o twoOrgs) ByID(_ context.Context, id uuid.UUID) (*org.Org, error) {
	for _, x := range o {
		if x.ID == id {
			return x, nil
		}
	}
	return nil, &org.NotFoundError{}
}

func deferredCharge(t *testing.T, p session.Principal) (context.Context, *[]uuid.UUID, *int) {
	t.Helper()
	var charged []uuid.UUID
	refunded := 0
	ctx := ratelimit.WithAttempt(session.PrincipalInto(t.Context(), p), func() { refunded++ })
	require.True(t, ratelimit.DeferOrgCharge(ctx, func(_ context.Context, id uuid.UUID) error {
		charged = append(charged, id)
		return nil
	}))
	return ctx, &charged, &refunded
}

// SECURITY: a person in several orgs is charged the org bucket of the org a request binds.
func TestReach_BindingAnOrgChargesIt(t *testing.T) {
	a, b := &org.Org{ID: uuid.New(), Slug: "a"}, &org.Org{ID: uuid.New(), Slug: "b"}
	person := session.Principal{UserID: uuid.New(), Source: session.SourceOIDC}

	ctx, charged, refunded := deferredCharge(t, person)
	_, _, err := scopeToOrg(ctx, twoOrgs{a, b}, "b")
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{b.ID}, *charged)
	assert.Equal(t, 1, *refunded)

	ctx, charged, refunded = deferredCharge(t, person)
	pinned := person
	pinned.ActiveOrgID = a.ID
	_, err = scopeToResource(ctx, pinned, a.ID, uuid.New(), uuid.New(), func() error { return nil })
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{a.ID}, *charged)
	assert.Equal(t, 1, *refunded)
}
