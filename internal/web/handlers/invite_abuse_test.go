package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/platform/session"
)

func TestInvitePost_SecondPendingToSameAddress_Conflict(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	mux, ownerID, _ := inviteMux(t, f)
	send := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/orgs/acme/invites", "email=b@c.co&role=member", session.Principal{UserID: ownerID}))
		return rec
	}
	require.Equal(t, http.StatusSeeOther, send().Code)
	rec := send()
	require.Equal(t, http.StatusConflict, rec.Code, "body=%s", rec.Body.String())
	require.Contains(t, rec.Body.String(), "invites.error.already_sent")
	require.Equal(t, 1, f.InvStore.Len())
}
