package controlplane_test

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	devicev1 "altalune.id/openwa/gen/go/device/v1"
	projectv1 "altalune.id/openwa/gen/go/project/v1"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/session"
)

// SECURITY: the fakes apply no row level security, so the pin sites in reach.go are the only guard keeping the system principal inside its org.
func TestSystem_CannotReachOtherOrg(t *testing.T) {
	alpha, beta := mustOrg(t, "alpha", uuid.New()), mustOrg(t, "beta", uuid.New())
	h := newHarness(t, session.System(alpha.ID, uuid.Nil, authn.MintableScopes()))
	for _, o := range []*org.Org{alpha, beta} {
		h.saveOrgWithOwner(t, o)
	}
	home := h.saveProject(t, alpha.ID, "home")
	vault := h.saveProject(t, beta.ID, "vault")
	ctx := context.Background()

	t.Run("its own org's project is reachable", func(t *testing.T) {
		_, err := h.deviceClient().ListDevices(ctx, withBearerReq(&devicev1.ListDevicesRequest{ProjectId: home.ID.String()}))
		require.NoError(t, err)
		res, err := h.projectClient().ListProjects(ctx, withBearerReq(&projectv1.ListProjectsRequest{}))
		require.NoError(t, err)
		require.Len(t, res.Msg.GetProjects(), 1)
		require.Equal(t, home.ID.String(), res.Msg.GetProjects()[0].GetId())
	})
	t.Run("another org by slug is not found", func(t *testing.T) {
		_, err := h.projectClient().ListProjects(ctx, withBearerReq(&projectv1.ListProjectsRequest{Org: "beta"}))
		require.Equal(t, connect.CodeNotFound, connectCode(err), "err: %v", err)
	})
	t.Run("another org's project id is not found", func(t *testing.T) {
		_, err := h.deviceClient().ListDevices(ctx, withBearerReq(&devicev1.ListDevicesRequest{ProjectId: vault.ID.String()}))
		require.Equal(t, connect.CodeNotFound, connectCode(err), "err: %v", err)
	})
}
