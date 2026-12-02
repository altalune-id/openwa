package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/web/handlers"
)

func TestLegalPage_NamesTheBrandAndTheContact(t *testing.T) {
	f := newFixture(t)
	f.Cfg.Brand.Name = "Acme WA"
	f.Cfg.Compliance.ContactEmail = "help@example.com"
	mux := http.NewServeMux()
	handlers.NewLegalHandler(f.Deps).Register(mux)
	for _, path := range []string{"/terms", "/privacy"} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r = r.WithContext(i18n.TranslatorInto(r.Context(), i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.EnUS)))
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		assert.Equal(t, http.StatusOK, w.Code, path)
		body := w.Body.String()
		assert.Contains(t, body, "Acme WA is an unofficial WhatsApp client", path)
		assert.Contains(t, body, `href="mailto:help@example.com"`, path)
		assert.NotContains(t, body, "%CONTACT%", path)
		assert.NotContains(t, body, "%BRAND%", path)
	}
}
