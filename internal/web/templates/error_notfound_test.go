package templates

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrorPage_BackLinkRendersBeforeReturnHome(t *testing.T) {
	body := render(t, ErrorPage(uiData(), ErrorView{Status: 400, Title: "t", BackLabel: "Back to devices", BackHref: "/orgs/acme/projects/alpha/devices"}))
	back := strings.Index(body, `href="/orgs/acme/projects/alpha/devices"`)
	home := strings.Index(body, "error.return_home")
	require.GreaterOrEqual(t, back, 0, body)
	assert.Contains(t, body, "Back to devices")
	assert.Less(t, back, home, "the back link comes before Return home")

	plain := render(t, ErrorPage(uiData(), ErrorView{Status: 400, Title: "t"}))
	assert.NotContains(t, plain, "Back to")
	assert.Contains(t, plain, "error.return_home")
}

func TestErrorPage_NotFoundVariant(t *testing.T) {
	body := render(t, ErrorPage(uiData(), ErrorView{
		Status: 404, Title: "Page not found", BackLabel: "Sign in", BackHref: "/login",
		AboutLabel: "About GOpenWA", AboutHref: "https://example.com/openwa/", NotFound: true,
	}))
	assert.Contains(t, body, `href="/login"`)
	assert.Contains(t, body, `href="https://example.com/openwa/"`)
	assert.Contains(t, body, "<svg", "the not-found variant shows the brand mark")
	assert.NotContains(t, body, "error.return_home", "the state action replaces Return home")

	plain := render(t, ErrorPage(uiData(), ErrorView{Status: 404, Title: "Not found"}))
	assert.NotContains(t, plain, "<svg")
	assert.NotContains(t, plain, "About GOpenWA")
}
