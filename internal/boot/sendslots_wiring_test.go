package boot

import (
	"testing"

	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/config"
)

// SECURITY: Connect and MCP sends draw on the data plane's pool, so the process-wide send cap holds across every surface.
func TestSendSlots_SharedWithControlPlane(t *testing.T) {
	s := &Services{SendSlots: message.NewSendSlots(1)}
	srv, _ := buildAPIHandler(&config.Config{}, &platform.Kernel{}, s, nil)
	if srv.SendSlots != s.SendSlots {
		t.Fatal("the control plane builds its own send pool instead of sharing the process one")
	}
}
