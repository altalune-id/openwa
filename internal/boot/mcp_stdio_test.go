package boot_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/boot"
	mcpinternal "altalune.id/openwa/internal/mcp"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/mailer"
	rootmcp "altalune.id/openwa/mcp"
)

func connectStdio(t *testing.T, srv *rootmcp.Server, p session.Principal) *sdkmcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	clientT, serverT := sdkmcp.NewInMemoryTransports()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = boot.RunMCPOn(ctx, srv, serverT, p)
	}()
	cs, err := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "t", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cs.Close()
		cancel()
		<-done
	})
	return cs
}

func TestRunMCP_ActsAsPinnedSystem(t *testing.T) {
	seen := make(chan session.Principal, 1)
	reg := rootmcp.NewRegistry()
	reg.Register(rootmcp.ToolSpec{Name: "probe", Scope: authn.ScopeDevicesRead, Handler: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		seen <- session.PrincipalFrom(ctx)
		return json.RawMessage(`{}`), nil
	}}, nil)
	srv := rootmcp.NewServer(rootmcp.WithRegistry(reg), rootmcp.WithScopes(mcpinternal.ScopesFromContext))
	orgID := uuid.New()

	cs := connectStdio(t, srv, session.System(orgID, uuid.Nil, authn.MintableScopes()))
	res, err := cs.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "probe"})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)
	got := <-seen
	assert.Equal(t, session.SourceSystem, got.Source)
	assert.Equal(t, orgID, got.ActiveOrgID)
	assert.Equal(t, uuid.Nil, got.UserID)
}

type stdioOrg struct {
	slug     string
	projects []string
}

func bootStdio(t *testing.T, mcpEnabled bool, orgs ...stdioOrg) (*boot.Server, map[string]uuid.UUID) {
	t.Helper()
	cfg := newSmokeCfg(t)
	cfg.MCP.Enabled = mcpEnabled
	opts := []boot.Option{boot.WithScheduler(false), boot.WithConsumer(false)}
	if len(orgs) > 1 {
		issuer := newTokenIssuer(t)
		cfg.Mode = config.ModeCloud
		cfg.OIDC = config.OIDCConfig{Issuer: issuer.url, ClientID: "stdio-client", ClientSecret: "stdio-secret"}
		opts = append(opts, boot.WithOIDCHTTPClient(issuer.idp.Client()))
	}
	srv, err := boot.BootServer(t.Context(), cfg, opts...)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	ids := map[string]uuid.UUID{}
	for i, o := range orgs {
		owner, err := srv.Users.Create(t.Context(), user.CreateRequest{Email: o.slug + "@example.com", Name: o.slug, Source: user.SourceGenesis})
		require.NoError(t, err)
		var created *org.Org
		if cfg.Mode == config.ModeSelfhosted && i == 0 {
			created, err = srv.Orgs.BootstrapSingleton(t.Context(), o.slug, o.slug, owner.ID)
		} else {
			created, err = srv.Orgs.Create(t.Context(), org.CreateRequest{Slug: o.slug, Name: o.slug, OwnerID: owner.ID})
		}
		require.NoError(t, err)
		ids[o.slug] = created.ID
		orgCtx := tenant.Into(t.Context(), tenant.Context{OrgID: created.ID, UserID: owner.ID})
		existing, err := srv.Projects.List(orgCtx, created.ID)
		require.NoError(t, err)
		for _, p := range existing {
			ids[p.Slug] = p.ID
		}
		for _, slug := range o.projects {
			p, err := srv.Projects.Create(orgCtx, created.ID, slug, slug)
			require.NoError(t, err)
			ids[slug] = p.ID
		}
	}
	return srv, ids
}

func TestStdioPrincipal_Resolution(t *testing.T) {
	empty, _ := bootStdio(t, false)
	_, err := empty.StdioPrincipal(t.Context(), "", "")
	assert.True(t, boot.IsStdioNoOrgError(err), "no org: got %T: %v", err, err)

	one, oneIDs := bootStdio(t, false, stdioOrg{slug: "solo"})
	two, twoIDs := bootStdio(t, false, stdioOrg{slug: "beta", projects: []string{"only"}}, stdioOrg{slug: "alpha", projects: []string{"p1", "p2"}})

	t.Run("one org is picked without --org", func(t *testing.T) {
		p, err := one.StdioPrincipal(t.Context(), "", "")
		require.NoError(t, err)
		assert.Equal(t, oneIDs["solo"], p.ActiveOrgID)
		assert.Equal(t, session.SourceSystem, p.Source)
		assert.ElementsMatch(t, authn.MintableScopes(), p.Scopes)
	})
	t.Run("several orgs need --org", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "", "")
		choice, ok := errors.AsType[*boot.StdioOrgChoiceError](err)
		require.True(t, ok, "got %T: %v", err, err)
		assert.True(t, boot.IsStdioOrgChoiceError(err))
		assert.Equal(t, []string{"alpha", "beta"}, choice.Slugs)
	})
	t.Run("known --org", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "beta", "")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["beta"], p.ActiveOrgID)
	})
	t.Run("unknown --org", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "nope", "")
		assert.True(t, org.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("known --project", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "alpha", "p2")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["p2"], p.ActiveProjectID)
	})
	t.Run("unknown --project", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "alpha", "nope")
		assert.True(t, project.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("a project of another org is unknown", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "alpha", "only")
		assert.True(t, project.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("empty --project pins the only project", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "beta", "")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["only"], p.ActiveProjectID)
	})
	t.Run("empty --project with several projects pins none", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "alpha", "")
		require.NoError(t, err)
		assert.Equal(t, uuid.Nil, p.ActiveProjectID)
	})
}

func TestStdioRegistry_Allowlist(t *testing.T) {
	srv, _ := bootStdio(t, true)
	stdio, err := srv.StdioServer()
	require.NoError(t, err)
	assert.Equal(t, []string{
		"chat_list", "contact_list", "device_create", "device_get", "device_list",
		"member_list", "message_list", "project_list",
	}, stdio.Registry().Names())
	for _, denied := range []string{"device_pair", "device_logout", "message_send", "group_list", "group_join"} {
		_, ok := stdio.Registry().Spec(denied)
		assert.False(t, ok, "%s reaches the WhatsApp runtime and must stay off stdio", denied)
	}
	require.NotNil(t, srv.MCP)
	http := srv.MCP.Registry().Names()
	assert.Len(t, http, 13, "the HTTP registry keeps every tool")
	for _, name := range stdio.Registry().Names() {
		assert.Contains(t, http, name)
	}
}

func TestStdio_DeviceCreateThenListIsNotLive(t *testing.T) {
	srv, ids := bootStdio(t, false, stdioOrg{slug: "solo", projects: []string{"pinned"}})
	p, err := srv.StdioPrincipal(t.Context(), "solo", "pinned")
	require.NoError(t, err)
	stdio, err := srv.StdioServer()
	require.NoError(t, err)
	cs := connectStdio(t, stdio, p)

	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	for _, tool := range tools.Tools {
		if tool.Name == mcpinternal.ToolDeviceList || tool.Name == mcpinternal.ToolDeviceGet {
			assert.Contains(t, tool.Description, "live is unknown", tool.Name)
		}
	}

	res, err := cs.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: mcpinternal.ToolDeviceCreate, Arguments: map[string]any{"name": "Front desk"}})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)

	res, err = cs.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: mcpinternal.ToolDeviceList, Arguments: map[string]any{}})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var out struct {
		Devices []struct {
			Name string `json:"name"`
			Live bool   `json:"live"`
		} `json:"devices"`
	}
	require.NoError(t, json.Unmarshal(raw, &out), "%s", raw)
	require.Len(t, out.Devices, 1, "%s", raw)
	assert.Equal(t, "Front desk", out.Devices[0].Name)
	assert.False(t, out.Devices[0].Live, "stdio never starts the WhatsApp runtime")

	devices, err := srv.Devices.List(tenant.WithProject(tenant.Into(t.Context(), tenant.Context{OrgID: ids["solo"]}), ids["pinned"]))
	require.NoError(t, err)
	require.Len(t, devices, 1)
}

func TestStdioMailGoesToStderr(t *testing.T) {
	var buf bytes.Buffer
	srv, err := boot.BootServer(t.Context(), newSmokeCfg(t), boot.WithMailOutput(&buf), boot.WithScheduler(false), boot.WithConsumer(false))
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	require.NoError(t, srv.Platform.Mail.Send(t.Context(), mailer.Message{To: "a@example.com", Subject: "stdio-probe", TextBody: "x"}))
	assert.Contains(t, buf.String(), "stdio-probe")
}
