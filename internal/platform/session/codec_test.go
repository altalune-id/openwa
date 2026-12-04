package session

import (
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/platform/sealer"
)

func TestOpenPrincipal_RefusesSystem(t *testing.T) {
	key := make([]byte, sealer.KeyLen)
	sl, err := sealer.New(key)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := sealPrincipal(sl, "sid", System(uuid.New(), uuid.Nil, []string{"devices:read"}))
	if err != nil {
		t.Fatal(err)
	}
	p, err := openPrincipal(sl, "sid", blob)
	if !IsSystemSessionError(err) {
		t.Fatalf("openPrincipal = %v, want SystemSessionError", err)
	}
	if p.Source != "" || len(p.Scopes) != 0 {
		t.Fatalf("refused session still returned %+v", p)
	}
}
