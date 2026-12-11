package legal_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/openwa/internal/legal"
)

const disclaimer = "GOpenWA is an unofficial WhatsApp client"

func render(t *testing.T, slug string) *legal.Document {
	t.Helper()
	d, err := legal.BySlug(slug)
	require.NoError(t, err)
	return d.WithBrand("GOpenWA").WithContact("help@example.com")
}

func termsSections() []string {
	return []string{
		"1. Who we are", "2. The service", "3. Eligibility and accounts", "4. Your responsibilities for the people you message",
		"5. Acceptable use", "6. Your content", "7. Webhooks and connected tools", "8. Staff access",
		"9. Fees and limits", "10. Suspension and termination", "11. No warranty", "12. Limitation of liability",
		"13. Your responsibility to us", "14. Changes to these terms", "15. Governing law and disputes", "16. Contact",
	}
}

func privacySections() []string {
	return []string{
		"1. Who is responsible", "2. What we store", "3. Why we use it", "4. Who sees it", "5. Staff access",
		"6. How long we keep it", "7. Where it is stored", "8. Your rights", "9. Security and breaches",
		"10. Cookies", "11. Children", "12. Changes", "13. Contact",
	}
}

func TestTerms_ParsesWithDisclaimerAndEverySection(t *testing.T) {
	t.Parallel()
	d := render(t, legal.TermsSlug)
	require.Equal(t, legal.TermsSlug, d.Slug)
	require.Equal(t, "Terms of Service", d.Title)
	require.False(t, d.UpdatedAt.IsZero())
	require.NotContains(t, d.HTML, "<h1>", "the page header renders the only h1")
	require.Contains(t, d.HTML, disclaimer)
	require.Contains(t, d.HTML, `class="legal-callout"`)
	require.Equal(t, termsSections(), d.Headings)
	for _, s := range termsSections() {
		require.Contains(t, d.HTML, "<h2>"+s+"</h2>")
	}
	for _, fact := range []string{"Republic of Indonesia", "18 years", "30 days", "IDR 1,000,000", "pairing codes", "API keys the account created stop working"} {
		require.Contains(t, d.HTML, fact)
	}
}

func TestPrivacy_ParsesWithDisclaimerAndEverySection(t *testing.T) {
	t.Parallel()
	d := render(t, legal.PrivacySlug)
	require.Equal(t, "Privacy Policy", d.Title)
	require.False(t, d.UpdatedAt.IsZero())
	require.Contains(t, d.HTML, disclaimer)
	require.Equal(t, privacySections(), d.Headings)
	for _, s := range privacySections() {
		require.Contains(t, d.HTML, "<h2>"+s+"</h2>")
	}
	for _, fact := range []string{"30 days by default", "from 1 to 365 days", "expire after 7 days", "at least 1 year", "advertising", "machine learning", "IP address"} {
		require.Contains(t, d.HTML, fact)
	}
}

func TestLegal_BothDocumentsSayEnglishOnly(t *testing.T) {
	t.Parallel()
	for _, slug := range []string{legal.TermsSlug, legal.PrivacySlug} {
		require.True(t, strings.Contains(render(t, slug).HTML, "published in English only"), slug)
	}
}

func TestLegal_ContactTokenReplaced(t *testing.T) {
	t.Parallel()
	for _, slug := range []string{legal.TermsSlug, legal.PrivacySlug} {
		d, err := legal.BySlug(slug)
		require.NoError(t, err)
		with := d.WithContact("help@example.com").HTML
		require.NotContains(t, with, "%CONTACT%", slug)
		require.Contains(t, with, `<a class="link" href="mailto:help@example.com">help@example.com</a>`, slug)

		without := d.WithContact("  ").HTML
		require.NotContains(t, without, "%CONTACT%", slug)
		require.NotContains(t, without, "mailto:", slug)

		escaped := d.WithContact(`a"<b>@example.com`).HTML
		require.NotContains(t, escaped, `a"<b>`, slug)
	}
}

func TestLegal_BrandTokenReplaced(t *testing.T) {
	t.Parallel()
	for _, slug := range []string{legal.TermsSlug, legal.PrivacySlug} {
		d, err := legal.BySlug(slug)
		require.NoError(t, err)
		for _, contact := range []string{"", "help@example.com"} {
			html := d.WithBrand("Acme <WA>").WithContact(contact).HTML
			require.NotContains(t, html, "%BRAND%", slug)
			require.Contains(t, html, "Acme &lt;WA&gt; is an unofficial WhatsApp client", slug)
		}
	}
}

func TestBySlug(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		slug    string
		wantErr bool
	}{
		{legal.TermsSlug, false},
		{legal.PrivacySlug, false},
		{"unknown", true},
	} {
		t.Run(tc.slug, func(t *testing.T) {
			t.Parallel()
			_, err := legal.BySlug(tc.slug)
			require.Equal(t, tc.wantErr, err != nil)
		})
	}
}

func TestLegal_SignInLineFollowsTheBrand(t *testing.T) {
	t.Parallel()
	d, err := legal.BySlug(legal.TermsSlug)
	require.NoError(t, err)
	html := d.WithBrand("Acme").HTML
	require.NotContains(t, html, "Altalune identity service", "a self-hosted deployment has its own sign-in")
	require.Contains(t, html, "You sign in through the identity service Acme uses.")
}
