package controlplane_test

import (
	"testing"

	"altalune.id/openwa/internal/testutil/pgtest"
)

func TestMain(m *testing.M) {
	pgtest.Main(m)
}
