package templates

import (
	"strings"
	"testing"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/web"
)

func TestWelcome_AcceptLineJoinsLinksPerLocale(t *testing.T) {
	b := i18n.NewEmbeddedBundle(i18n.EnUS)
	v := WelcomeView{AskAccept: true, TermsURL: "/terms", PrivacyURL: "/privacy"}
	for loc, want := range map[i18n.Locale]string{
		i18n.EnUS: `>Terms of Service</a> and <a href="/privacy" target="_blank" rel="noopener" class="link">Privacy Policy</a>.`,
		i18n.ArSA: `</a> و<a`,
	} {
		body := render(t, WelcomePage(web.LayoutData{Translator: b.For(loc)}, v))
		if !strings.Contains(body, want) {
			t.Errorf("%s: accept line lacks %q", loc, want)
		}
	}
}
