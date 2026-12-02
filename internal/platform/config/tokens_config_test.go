package config

import (
	"strings"
	"testing"
)

func TestValidate_TokensAudienceDefaultsToTheAPIResource(t *testing.T) {
	for _, basePath := range []string{"", "/console"} {
		c := validMCPConfig()
		c.HTTP.BasePath = basePath
		if err := c.Validate(); err != nil {
			t.Fatalf("Validate: %v", err)
		}
		if want := "https://app.example.com" + basePath + "/api"; c.Tokens.Audience != want {
			t.Fatalf("tokens.audience = %q, want %q", c.Tokens.Audience, want)
		}
		if c.Tokens.Audience == c.MCP.Audience {
			t.Fatal("the API and MCP resources must differ")
		}
	}
}

func TestValidate_ExplicitTokensAudienceIsKept(t *testing.T) {
	c := validMCPConfig()
	c.Tokens.Audience = "https://api.example.com"
	if err := c.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if c.Tokens.Audience != "https://api.example.com" {
		t.Fatalf("tokens.audience = %q", c.Tokens.Audience)
	}
}

func TestValidate_TokensIssuerMustMatchOIDCIssuer(t *testing.T) {
	c := validMCPConfig()
	c.OIDC.Issuer = "https://other.example.com"
	if err := c.Validate(); !IsTokensIssuerMismatchError(err) {
		t.Fatalf("err = %v, want *TokensIssuerMismatchError", err)
	}
	c.OIDC.Issuer = c.Tokens.Issuer
	if err := c.Validate(); err != nil {
		t.Fatalf("matching issuers: %v", err)
	}
}

// SECURITY: the introspection budget is shared by every token, so a zero (unlimited) or low default lets one tenant starve the issuer or everyone else.
func TestDefaults_IntrospectionBudgetIs1200PerMinute(t *testing.T) {
	if got := Defaults().Tokens.Introspection.MaxPerMinute; got != 1200 {
		t.Fatalf("tokens.introspection.maxPerMinute = %d, want 1200", got)
	}
}

// SECURITY: the built-in legal pages promise a contact address, so a cloud deployment serving them must name one.
func TestValidate_CloudWithBuiltInLegalNeedsAContact(t *testing.T) {
	c := Defaults()
	c.Mode = ModeCloud
	c.OIDC = OIDCConfig{Issuer: "https://idp.example.com", ClientID: "id", ClientSecret: "secret"}
	c.HTTP.StateSecret = strings.Repeat("s", 64)
	c.Compliance.ContactEmail = ""
	err := validateCloudLegalContact(c)
	if err == nil || !strings.Contains(err.Error(), "compliance.contactEmail") {
		t.Fatalf("err = %v, want a compliance.contactEmail refusal", err)
	}
	c.Compliance.ContactEmail = "help@example.com"
	if err := validateCloudLegalContact(c); err != nil {
		t.Fatal(err)
	}
	c.Compliance.ContactEmail = ""
	c.Compliance.TermsURL, c.Compliance.PrivacyURL = "https://example.com/terms", "https://example.com/privacy"
	if err := validateCloudLegalContact(c); err != nil {
		t.Fatalf("external legal pages need no contact here: %v", err)
	}
}
