package boot

import (
	"context"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"altalune.id/openwa/internal/platform/session"
	rootmcp "altalune.id/openwa/mcp"
)

// RunMCPOn exposes runMCP to the external tests.
func RunMCPOn(ctx context.Context, srv *rootmcp.Server, t sdkmcp.Transport, p session.Principal) error {
	return runMCP(ctx, srv, t, p)
}

// StdioPrincipal exposes stdioPrincipal to the external tests.
func (s *Server) StdioPrincipal(ctx context.Context, orgSlug, projectSlug string) (session.Principal, error) {
	return s.stdioPrincipal(ctx, orgSlug, projectSlug)
}

// StdioServer exposes stdioServer to the external tests.
func (s *Server) StdioServer() (*rootmcp.Server, error) { return s.stdioServer() }
