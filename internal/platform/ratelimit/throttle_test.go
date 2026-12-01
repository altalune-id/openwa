package ratelimit_test

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/ratelimit/memory"
	"altalune.id/openwa/internal/platform/ratelimit/ratelimittest"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
)

func TestThrottle_RefusesWithRetryAfterAndLogsTheSubject(t *testing.T) {
	clock := ratelimittest.NewClock()
	var logs bytes.Buffer
	th := ratelimit.NewThrottle(memory.New(0, memory.WithClock(clock.Now)), slog.New(slog.NewTextHandler(&logs, nil)))
	rule := ratelimit.Rule{Name: "send", Rate: 1, Per: time.Minute, Burst: 1}

	require.NoError(t, th.Spend(t.Context(), rule, "key:abc"))
	err := th.Spend(t.Context(), rule, "key:abc")
	le, ok := ratelimit.AsLimitedError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, 60, le.RetryAfterSeconds())
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeRateLimited, ae.Code())
	assert.Contains(t, logs.String(), "subject=key:abc")
	assert.Contains(t, logs.String(), "rule=send")

	require.NoError(t, th.Spend(t.Context(), rule, "key:other"), "another subject has its own budget")
}

func TestThrottle_NilSpendsNothing(t *testing.T) {
	var th *ratelimit.Throttle
	require.NoError(t, th.Spend(t.Context(), ratelimit.Rule{Name: "x", Rate: 1, Per: time.Minute, Burst: 1}, "s"))
}

func TestPrincipalSubject_KeyThenUserThenTenant(t *testing.T) {
	key, user, tenantUser := uuid.New(), uuid.New(), uuid.New()
	base := tenant.Into(t.Context(), tenant.Context{OrgID: uuid.New(), UserID: tenantUser})
	assert.Equal(t, "key:"+key.String(), ratelimit.PrincipalSubject(session.PrincipalInto(base, session.Principal{KeyID: key, UserID: user})))
	assert.Equal(t, "user:"+user.String(), ratelimit.PrincipalSubject(session.PrincipalInto(base, session.Principal{UserID: user})))
	assert.Equal(t, "user:"+tenantUser.String(), ratelimit.PrincipalSubject(base))
	assert.Equal(t, "anonymous", ratelimit.PrincipalSubject(t.Context()))
}
