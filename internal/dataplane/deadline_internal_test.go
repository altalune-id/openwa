package dataplane

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteError_DeadlineIs503(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, fmt.Errorf("join group: %w", context.DeadlineExceeded))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}
