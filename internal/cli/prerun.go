package cli

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"altalune.id/openwa/internal/boot"
	"altalune.id/openwa/internal/controlplane"
	"altalune.id/openwa/internal/platform/config"
)

func withCfg(cmd *cobra.Command) (*config.Config, error) {
	cfg := configFromCtx(cmd.Context())
	if cfg == nil {
		return nil, errors.New("config not loaded — PersistentPreRunE missed")
	}
	return cfg, nil
}

func withPrincipal(cmd *cobra.Command) (Principal, error) {
	if _, err := withCfg(cmd); err != nil {
		return Principal{}, err
	}
	return resolveLocal(cmd)
}

// SECURITY: a local profile outlives a suspension, so every in-process command checks its person again.
func requireActive(ctx context.Context, s *boot.Server, p Principal) error {
	return s.Users.RequireActive(ctx, p.UserID)
}

func connFromCmd(cmd *cobra.Command, bootClient ClientBootFn) (*controlplane.Client, error) {
	in, err := invocationFrom(cmd)
	if err != nil {
		return nil, err
	}
	r, err := resolveRemote(cmd.Context(), in, operatorHTTPClient())
	if err != nil {
		return nil, err
	}
	return dial(cmd.Context(), bootClient, in.cfg, r.url, r.token)
}

func dial(ctx context.Context, bootClient ClientBootFn, cfg *config.Config, baseURL, token string) (*controlplane.Client, error) {
	client, err := bootClient(ctx, cfg, baseURL, token)
	if err != nil {
		return nil, err
	}
	if client == nil || client.Conn == nil {
		return nil, errors.New("cli: boot client returned nil connection — bootClient must populate Conn")
	}
	return client.Conn, nil
}
