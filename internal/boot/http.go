package boot

import (
	"context"
	"fmt"
	stdlog "log"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"altalune.id/openwa/internal/alert"
	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/auth"
	"altalune.id/openwa/internal/chat"
	"altalune.id/openwa/internal/contact"
	"altalune.id/openwa/internal/controlplane"
	"altalune.id/openwa/internal/dataplane"
	"altalune.id/openwa/internal/device"
	i18npkg "altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/ingest"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/legal"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/onboard"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/web"
	webhandlers "altalune.id/openwa/internal/web/handlers"
	webmw "altalune.id/openwa/internal/web/middleware"
	"altalune.id/openwa/internal/webhook"
	"altalune.id/openwa/internal/whatsapp"
)

func buildAPIHandler(cfg *config.Config, k *platform.Kernel, s *Services, resource *tokens.Resource) (*controlplane.Server, http.Handler) {
	srv := controlplane.New(cfg, k, s.Auth, s.Users, s.Orgs, s.Projects, s.Todos, s.Invites, s.TodoStore, s.Posts, s.Categories, s.Tags, s.Devices)
	srv.Authn = s.Authn
	srv.Resource = resource
	srv.APIKeys = s.APIKeys
	srv.Messages, srv.Chats, srv.Contacts = s.Messages, s.Chats, s.Contacts
	srv.Webhooks = s.Webhooks
	srv.SendSlots = s.SendSlots
	if !cfg.API.Enabled {
		return srv, nil
	}
	h := srv.Handler(cfg.HTTP.BasePath)
	return srv, h
}

func buildDataHandler(cfg *config.Config, caps capabilities.Capabilities, slogger *slog.Logger, s *Services) http.Handler {
	if !caps.DataPlaneEnabled {
		return nil
	}
	return dataplane.NewHandler(dataplane.HandlerParams{
		BasePath: web.Path(cfg.HTTP.BasePath, "/api") + "/v1",
		Orgs:     orgServiceForDataplane{svc: s.Orgs},
		Projects: projectServiceForDataplane{svc: s.Projects},
		Posts:    blogServiceForDataplane{svc: s.Posts},
		Devices:  deviceServiceForDataplane{svc: s.Devices},
		Messages: messagesForDataplane{svc: s.Messages, chats: s.Chats, devices: s.Devices},
		Chats:    chatsForDataplane{svc: s.Chats, devices: s.Devices},
		Contacts: contactsForDataplane{svc: s.Contacts, devices: s.Devices},

		MaxMediaBytes: cfg.WhatsApp.MediaMaxBytes,
		SendSlots:     s.SendSlots,
		Authz:         throttledDataplane(s.KeyAuthn, s.Throttle),
		Caps:          caps,
		Log:           slogger,
	})
}

// NOTE: always mounted, so /hooks/ is reserved rather than reaching the console chain.
func buildIngestHandler(cfg *config.Config, log *slog.Logger) http.Handler {
	return ingest.NewHandler(ingest.HandlerParams{
		BasePath: web.Path(cfg.HTTP.BasePath, "/hooks"),
		Log:      log,
	})
}

func buildWebHandler(
	cfg *config.Config,
	kernel *platform.Kernel,
	caps capabilities.Capabilities,
	slogger *slog.Logger,
	reporter *apperror.Reporter,
	healthOK func() bool,
	auths *auth.Service,
	users *user.Service,
	orgs *org.Service,
	projects *project.Service,
	invites *invite.Service,
	onboards *onboard.Service,
	signupInvites webhandlers.SignupInvites,
	auditLog *audit.Recorder,
	audited audit.Recording,
	admin webhandlers.AdminDeps,
	apiKeys *apikey.Service,
	webhooks *webhook.Service,
	devices *device.Service,
	chats *chat.Service,
	messages *message.Service,
	contacts *contact.Service,
	alerts *alert.Service,
	outages *whatsapp.Outages,
	required *atomic.Bool,
	onComplete func(ctx context.Context),
	setupToken string,
	apiHandler http.Handler,
	dataHandler http.Handler,
	mcp mcpSurface,
	resource *tokens.Resource,
	bundle *i18npkg.Bundle,
	defaultLoc i18npkg.Locale,
	crossOrigin *http.CrossOriginProtection,
) (handler http.Handler, routes []string) { //nolint:nonamedreturns // two return values differ in role
	deps := newWebDeps(cfg, caps, kernel.Sessions, slogger)
	deps.Secret = kernel.StateSecret
	termsSince := termsUpdatedAt(cfg, slogger)
	deps.TermsUpdatedAt = termsSince
	deps.Orgs = orgs
	deps.Projects = projects
	deps.Users = users
	deps.I18n = bundle
	deps.Attention = outages
	deps.Audit = audited

	authHandler := webhandlers.NewAuthHandler(deps, auths, users, orgs, projects, kernel.AltAuth, required)
	onboardingHandler := webhandlers.NewOnboardingHandler(deps, users)
	onboardHandler := webhandlers.NewOnboardHandler(deps, users, orgs, projects, onboards, required, onComplete, setupToken)
	homeHandler := webhandlers.NewHomeHandler(deps, orgs, projects)
	orgHandler := webhandlers.NewOrgHandler(deps, orgs)
	projectHandler := webhandlers.NewProjectHandler(deps, projects)
	overviewHandler := webhandlers.NewProjectOverviewHandler(deps, projects, devices, messages, webhooks)
	deviceHandler := webhandlers.NewDeviceHandler(deps, projects, devices, messages)
	rulesHandler := webhandlers.NewRulesHandler(deviceHandler, messages, chats, contacts)
	inboxHandler := webhandlers.NewInboxHandler(deps, projects, chats, messages, devices, cfg.WhatsApp.MediaMaxBytes)
	contactsHandler := webhandlers.NewContactsHandler(deps, projects, contacts, devices)
	settingsHandler := webhandlers.NewSettingsHandler(deps, projects, messages, alerts)
	unsubscribeHandler := webhandlers.NewUnsubscribeHandler(deps, alerts)
	apiKeyHandler := webhandlers.NewAPIKeyHandler(deps, projects, apiKeys, devices)
	webhookHandler := webhandlers.NewWebhookHandler(deps, projects, webhooks, devices)
	connectHandler := webhandlers.NewConnectHandler(deps, projects, apiKeys, devices, webhooks)
	developersHandler := webhandlers.NewDevelopersHandler(deps, projects, apiKeys, devices, webhooks)
	inviteHandler := webhandlers.NewInviteHandler(deps, orgs, invites)
	localeHandler := webhandlers.NewLocaleHandler(deps, users)
	themeHandler := webhandlers.NewThemeHandler(deps)
	tipsHandler := webhandlers.NewTipsHandler(deps)
	welcomeHandler := webhandlers.NewWelcomeHandler(deps, users)
	signupHandler := webhandlers.NewSignupHandler(deps, users, orgs, projects, signupInvites)
	legalHandler := webhandlers.NewLegalHandler(deps)
	activityHandler := webhandlers.NewActivityHandler(deps, orgs, auditLog)

	appHandlers := []web.Register{
		authHandler, onboardingHandler, onboardHandler, homeHandler, orgHandler, projectHandler, overviewHandler, deviceHandler, rulesHandler, inboxHandler, contactsHandler, settingsHandler, apiKeyHandler, webhookHandler, connectHandler, developersHandler, inviteHandler, unsubscribeHandler, localeHandler, themeHandler, tipsHandler, welcomeHandler, signupHandler, legalHandler, activityHandler,
	}
	if caps.SupportAccess {
		appHandlers = append(appHandlers, webhandlers.NewAdminHandler(deps, admin))
	}

	errTmpl := webmw.LogError{Log: slogger}

	return web.NewServerWithRoutes(web.ServerOpts{
		BasePath:         cfg.HTTP.BasePath,
		HealthOK:         healthOK,
		AppHandlers:      appHandlers,
		APIHandler:       apiHandler,
		DataHandler:      dataHandler,
		IngestHandler:    buildIngestHandler(cfg, slogger),
		MCPHandler:       mcp.Handler,
		ResourceMetadata: resourceMetadata(cfg, mcp, resource),
		RobotsCfg:        &struct{ RobotsTxt string }{RobotsTxt: cfg.HTTP.RobotsTxt},
		Chains:           surfaceChains(cfg, kernel, slogger, reporter, errTmpl, bundle, defaultLoc, required, termsSince, crossOrigin),
		NotFound:         http.HandlerFunc(deps.NotFound),
	})
}

// NOTE: the control plane and MCP are separate protected resources, each with its own RFC 9728 document on the Probes chain.
func resourceMetadata(cfg *config.Config, mcp mcpSurface, resource *tokens.Resource) map[string]http.Handler {
	out := map[string]http.Handler{}
	if mcp.Metadata != nil {
		out[mcp.MetadataPath] = mcp.Metadata
	}
	if resource == nil {
		return out
	}
	out[resource.MetadataPath] = resource.CLIMetadataHandler(cfg.Tokens.Issuer, apiScopes(), cfg.OIDC.CLIClientID)
	return out
}

// NOTE: nil when the API is off, no token issuer is set or tokens.audience cannot be an RFC 9728 resource identifier.
func apiResource(cfg *config.Config, log *slog.Logger) *tokens.Resource {
	if !cfg.API.Enabled || cfg.Tokens.Issuer == "" {
		return nil
	}
	resource, err := tokens.NewResource(cfg.Tokens.Audience)
	if err != nil {
		log.Warn("boot: tokens.audience is not an http(s) resource identifier, so the API serves no RFC 9728 document",
			slog.String("audience", cfg.Tokens.Audience), slog.String("err", err.Error()))
		return nil
	}
	return &resource
}

func apiScopes() []string {
	set := map[string]struct{}{}
	for _, scope := range controlplane.ScopeTable() {
		if authn.TokenScope(scope) {
			set[scope] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

func surfaceChains(
	cfg *config.Config,
	kernel *platform.Kernel,
	slogger *slog.Logger,
	reporter *apperror.Reporter,
	errTmpl webmw.ErrorTemplate,
	bundle *i18npkg.Bundle,
	defaultLoc i18npkg.Locale,
	required *atomic.Bool,
	termsSince time.Time,
	crossOrigin *http.CrossOriginProtection,
) web.SurfaceChains {
	edge := []web.Middleware{
		webmw.RequestID,
		webmw.RequestLog(slogger),
		webmw.OTel,
	}
	return web.SurfaceChains{
		Probes: slices.Concat(edge, []web.Middleware{
			webmw.Recover(reporter.Unexpected, nil),
		}),
		Console: slices.Concat(edge, []web.Middleware{
			webmw.CSP(cspOptions(cfg)),
			webmw.Recover(reporter.Unexpected, errTmpl),
			crossOrigin.Handler,
			webmw.Session(webmw.SessionConfig{
				Store:  kernel.Sessions,
				Secret: web.DeriveKey(kernel.StateSecret, web.PurposeSession),
			}),
			webhandlers.ActiveMemo,
			webmw.Tenant,
			i18npkg.Middleware(i18npkg.MiddlewareOpts{
				Bundle:     bundle,
				Default:    defaultLoc,
				UserLookup: sessionLocaleLookup,
			}),
			webhandlers.OnboardingGate(cfg.HTTP.BasePath, required),
			webhandlers.WelcomeGate(cfg.HTTP.BasePath, cfg.Compliance.RequireAcceptance, termsSince),
			webmw.Flash(web.DeriveKey(kernel.StateSecret, web.PurposeFlash), cfg.HTTP.BasePath, cfg.HTTP.CookieSecure),
		}),
		Control: slices.Concat(edge, []web.Middleware{
			webmw.Deadline(controlBudget),
			credentialGate(cfg, kernel, "resource_exhausted", ratelimit.Rule{}),
		}),
		Data: slices.Concat(edge, []web.Middleware{
			webmw.RecoverJSON(reporter.Unexpected),
			webmw.Deadline(dataBudget),
			credentialGate(cfg, kernel, "rate_limited", publicReadRule()),
		}),
		Ingest: slices.Concat(edge, []web.Middleware{
			webmw.RecoverJSON(reporter.Unexpected),
		}),
		MCP: slices.Concat(edge, []web.Middleware{
			webmw.RecoverJSON(reporter.Unexpected),
			webmw.Deadline(mcpBudget),
			credentialGate(cfg, kernel, apperror.CodeRateLimited, ratelimit.Rule{}),
		}),
	}
}

// SECURITY: behind a proxy the Host header is not the public origin, so the configured baseURL origin is trusted explicitly.
func buildCrossOrigin(baseURL string) (*http.CrossOriginProtection, error) {
	cop := http.NewCrossOriginProtection()
	origin := web.Origin(baseURL)
	if origin == "" {
		return cop, nil
	}
	if err := cop.AddTrustedOrigin(origin); err != nil {
		return nil, fmt.Errorf("boot: http.baseURL origin: %w", err)
	}
	return cop, nil
}

func healthOnlyHandler(cfg *config.Config, healthOK func() bool) http.Handler {
	return web.NewServer(web.ServerOpts{
		BasePath:  cfg.HTTP.BasePath,
		HealthOK:  healthOK,
		RobotsCfg: &struct{ RobotsTxt string }{RobotsTxt: cfg.HTTP.RobotsTxt},
	})
}

func buildI18nBundle(cfg *config.Config) (*i18npkg.Bundle, i18npkg.Locale, error) {
	tag := cfg.I18n.DefaultLocale
	if tag == "" {
		tag = string(i18npkg.EnUS)
	}
	tmp := i18npkg.NewEmbeddedBundle(i18npkg.EnUS)
	loc, err := tmp.Parse(tag)
	if err != nil {
		return nil, "", fmt.Errorf("i18n: default locale %q not among embedded locales", tag)
	}
	return i18npkg.NewEmbeddedBundle(loc), loc, nil
}

func sessionLocaleLookup(ctx context.Context) string {
	return session.PrincipalFrom(ctx).Locale
}

func newWebDeps(cfg *config.Config, caps capabilities.Capabilities, sessions session.Store, slogger *slog.Logger) webhandlers.Deps {
	return webhandlers.Deps{
		Cfg:      cfg,
		Caps:     caps,
		Sessions: sessions,
		Logger:   stdlog.New(logSlogWriter{log: slogger}, "", 0),
	}
}

type logSlogWriter struct{ log *slog.Logger }

func (w logSlogWriter) Write(p []byte) (int, error) {
	if w.log != nil {
		w.log.Info(strings.TrimRight(string(p), "\n"))
	}
	return len(p), nil
}

func cspOptions(cfg *config.Config) webmw.CSPOptions {
	opts := webmw.CSPOptions{
		Enabled:    cfg.HTTP.CSP.Enabled,
		ReportOnly: cfg.HTTP.CSP.ReportOnly,
		ReportURI:  cfg.HTTP.CSP.ReportURI,
	}
	if origin := web.Origin(cfg.OIDC.Issuer); origin != "" && cfg.OIDC.EndSessionOnLogout {
		opts.ExtraFormAction = []string{origin}
	}
	return opts
}

func termsUpdatedAt(cfg *config.Config, log *slog.Logger) time.Time {
	if strings.TrimSpace(cfg.Compliance.TermsURL) != "" {
		return time.Time{}
	}
	doc, err := legal.Terms()
	if err != nil {
		log.Error("boot: terms document failed to parse; re-acceptance disabled", "err", err)
		return time.Time{}
	}
	return doc.UpdatedAt
}
