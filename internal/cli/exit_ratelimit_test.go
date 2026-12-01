package cli

import (
	"fmt"
	"testing"
	"time"

	"altalune.id/openwa/internal/platform/ratelimit"
)

func TestExitCodeFor_RateLimited(t *testing.T) {
	err := fmt.Errorf("send: %w", &ratelimit.LimitedError{Rule: "send", RetryAfter: time.Second})
	if got := ExitCodeFor(err); got != ExitRateLimited {
		t.Fatalf("exit = %d, want %d", got, ExitRateLimited)
	}
}
