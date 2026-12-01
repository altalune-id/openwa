package org_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/testutil/fakes"
)

type scopeSpy struct {
	*fakes.Org
	saved []uuid.UUID
}

func (s *scopeSpy) SaveMembership(ctx context.Context, m *org.Membership) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	s.saved = append(s.saved, tc.OrgID)
	return s.Org.SaveMembership(ctx, m)
}

// SECURITY: AddMember scopes its writes to the org it adds to, like Rename and RemoveMember, so a caller's other scope never leaks in.
func TestAddMember_ScopesToTheTargetOrg(t *testing.T) {
	spy := &scopeSpy{Org: fakes.NewOrg()}
	svc := org.NewService(spy, capabilities.Capabilities{OrgCreation: true}, slog.New(slog.NewTextHandler(io.Discard, nil)), unexpectedForTest, fakes.UnitOfWork)
	o, err := org.NewOrg("acme", "Acme", uuid.New())
	require.NoError(t, err)
	require.NoError(t, spy.Save(context.Background(), o))

	other := tenant.Into(context.Background(), tenant.Context{OrgID: uuid.New(), UserID: uuid.New()})
	_, err = svc.AddMember(other, o.ID, uuid.New(), org.RoleMember)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{o.ID}, spy.saved)
}
