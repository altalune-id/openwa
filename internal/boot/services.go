package boot

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"altalune.id/openwa/internal/alert"
	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/auth"
	"altalune.id/openwa/internal/blog"
	"altalune.id/openwa/internal/blog/category"
	"altalune.id/openwa/internal/blog/tag"
	"altalune.id/openwa/internal/chat"
	"altalune.id/openwa/internal/contact"
	"altalune.id/openwa/internal/device"
	i18npkg "altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/onboard"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/password"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/audit"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/capabilities"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/todo"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/webhook"
	"altalune.id/openwa/internal/whatsapp"
	"altalune.id/openwa/internal/whatsapp/meow"
	"altalune.id/openwa/nanoid"
)

const apiKeyUsageFlushInterval = 30 * time.Second

// Services is every domain store, service and workflow the composition root wires.
type Services struct {
	Audit        *audit.Recorder
	Audited      audit.Recording
	Limits       *limits.Service
	LimitStore   limits.Store
	UserStore    user.Store
	OrgStore     org.Store
	ProjectStore project.Store
	TodoStore    todo.Store
	InviteStore  invite.Store
	OnboardStore onboard.Store
	WebhookStore webhook.Store
	DeviceStore  device.Store

	Auth       *auth.Service
	Users      *user.Service
	Orgs       *org.Service
	Projects   *project.Service
	Todos      *todo.Service
	Invites    *invite.Service
	Onboards   *onboard.Service
	Posts      *blog.Service
	Categories *category.Service
	Tags       *tag.Service
	Webhooks   *webhook.Service
	Devices    *device.Service
	WhatsApp   *whatsapp.Service
	Runtime    *whatsapp.Runtime
	Chats      *chat.Service
	Contacts   *contact.Service
	Messages   *message.Service
	SendSlots  *message.SendSlots
	Alerts     *alert.Service
	Outages    *whatsapp.Outages

	Onboard *user.OnboardWorkflow

	Authn       authn.Authenticator
	Throttle    *ratelimit.Throttle
	KeyAuthn    *apikey.Authenticator
	APIKeys     *apikey.Service
	APIKeyUsage *apikey.UsageWorker
}

func buildServices(cfg *config.Config, k *platform.Kernel, caps capabilities.Capabilities, wa *meow.Container, bundle *i18npkg.Bundle) (*Services, error) {
	pool := k.Pool
	pgConn := k.PgConn
	log := k.Log
	reporter := k.Reporter
	mail := k.Mail

	userStore := user.NewStore(cfg.DB, pool)
	orgStore := org.NewStore(cfg.DB, pool, pgConn)
	projectStore := project.NewStore(cfg.DB, pool, pgConn)
	todoStore := todo.NewStore(cfg.DB, pool, pgConn)
	inviteStore := invite.NewStore(cfg.DB, pool, pgConn)
	onboardStore := onboard.NewStore(cfg.DB, pool)

	uow := tenant.NewUnitOfWork(pgConn)
	throttle := newThrottle(cfg, k)
	limitStore := limits.NewStore(cfg.DB, pool)
	limitSvc := limits.NewService(limitStore, cfg.Mode, limits.WithContact(cfg.Compliance.ContactEmail))
	auditRec := audit.NewRecorder(cfg.DB, pool, pgConn)
	audited := audit.Recording{UoW: uow, Rec: auditRec}
	orgs := org.NewService(orgStore, caps, log, reporter.Unexpected, uow, org.WithLimits(limitSvc), org.WithAudit(audited))
	projects := project.NewService(projectStore, log, reporter.Unexpected, uow, project.WithLimits(limitSvc))
	todos := todo.NewService(todoStore, log, reporter.Unexpected, k.Queue)
	onboards := onboard.NewService(onboardStore, log, reporter.Unexpected)
	webhookStore := webhook.NewStore(cfg.DB, pool, pgConn)
	hookDevices := &webhookDevices{}
	webhooks := webhook.NewService(webhookStore, log, reporter.Unexpected, k.Sealer, k.Outbox, projectSlugs{svc: projects}, hookDevices, append(webhookServiceOptions(cfg), webhook.WithAudit(audited))...)
	posts := blog.NewService(blog.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected, uow, webhooks)
	categories := category.NewService(category.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected)
	tags := tag.NewService(tag.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected)

	owner, err := runtimeOwner()
	if err != nil {
		return nil, err
	}
	deviceStore := device.NewStore(cfg.DB, pool, pgConn)
	runtime := whatsapp.NewRuntime(
		meow.NewEngine(wa, meow.Options{InboundQueueSize: cfg.WhatsApp.InboundQueueSize, Log: log}),
		whatsapp.NewLeaseStore(cfg.DB, pool),
		whatsapp.RuntimeConfig{
			Owner:              owner,
			LeaseTTL:           cfg.WhatsApp.LeaseTTL,
			LeaseInterval:      cfg.WhatsApp.LeaseInterval,
			LinkTimeout:        cfg.WhatsApp.LinkTimeout,
			ParkFor:            cfg.WhatsApp.ParkFor,
			DefaultCountryCode: cfg.WhatsApp.DefaultCountryCode,
			Sender: whatsapp.SenderConfig{
				SpacingMin:       cfg.WhatsApp.SendSpacingMin,
				SpacingMax:       cfg.WhatsApp.SendSpacingMax,
				TypingBeforeText: cfg.WhatsApp.TypingBeforeText,
				IdlePoll:         cfg.WhatsApp.SenderIdlePoll,
			},
		},
		log,
	)
	waStore := whatsapp.NewStore(cfg.DB, pool, pgConn)
	whatsappSvc := whatsapp.NewService(waStore, log, reporter.Unexpected, uow,
		runtime, webhooks, deviceDescriber{store: deviceStore}, time.Now)
	runtime.Subscribe(whatsappSvc)
	devices := device.NewService(deviceStore, log, reporter.Unexpected, uow, deviceSessions{svc: whatsappSvc}, cfg.WhatsApp.DefaultCountryCode, device.WithLimits(limitSvc), device.WithThrottle(throttle))
	hookDevices.svc = devices

	chats := chat.NewService(chat.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected, uow, groupsForChat{wa: whatsappSvc, devices: deviceStore})
	contacts := contact.NewService(contact.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected)
	transport := transportForMessage{wa: whatsappSvc}
	messages := message.NewService(message.NewStore(cfg.DB, pool, pgConn), log, reporter.Unexpected, uow, message.Deps{
		Devices:   devicesForMessage{devices: deviceStore, sessions: waStore},
		Chats:     chatsForMessage{svc: chats},
		Contacts:  contactsForMessage{svc: contacts},
		Transport: transport,
		Media:     message.NewWAMedia(transport, message.DefaultMediaConcurrency, cfg.WhatsApp.MediaMaxBytes),
		Fetcher:   newMediaFetcher(cfg.WhatsApp.MediaMaxBytes, mediaFetchSlots),
		Waker:     runtime,
		Webhooks:  webhooks,
		Tenants:   tenantsForMessage{orgs: orgStore, projects: projectStore},
	}, message.Options{
		BaseURL:       strings.TrimRight(cfg.HTTP.BaseURL, "/") + cfg.HTTP.BasePath,
		MaxMediaBytes: cfg.WhatsApp.MediaMaxBytes,
		RetentionDays: cfg.Retention.MessageDays,
		StaleAfter:    whatsapp.StaleAfter(cfg.WhatsApp.SendSpacingMax),
		Throttle:      throttle,
	})
	// NOTE: both setters are set-once and run before Runtime.Run and sup.Register, so the fields they write are never raced.
	if err := runtime.SetOutbound(outboundForRuntime{svc: messages}); err != nil {
		return nil, fmt.Errorf("boot: whatsapp outbound: %w", err)
	}
	if err := whatsappSvc.SetInbound(inboundForWhatsApp{recorder: messages.Recorder(), messages: messages, contacts: contacts}); err != nil {
		return nil, fmt.Errorf("boot: whatsapp inbound: %w", err)
	}

	invitesEnabled := cfg.Mode == config.ModeCloud || cfg.OIDC.Issuer != ""

	sendWorkflow := invite.NewSendWorkflow(
		inviteStore,
		orgStoreForInvite{store: orgStore},
		mail,
		strings.TrimRight(cfg.HTTP.BaseURL, "/")+cfg.HTTP.BasePath,
		log,
		reporter.Unexpected,
		invite.WithSendUnitOfWork(uow),
		invite.WithSendLimits(limitSvc, orgs),
		invite.WithSendAudit(audited),
		invite.WithSendCap(auditRec),
	)
	acceptWorkflow := invite.NewAcceptWorkflow(
		inviteStore,
		userStoreForInvite{store: userStore},
		orgStoreForInvite{store: orgStore},
		log,
		reporter.Unexpected,
		uow,
		invite.WithAcceptLimits(limitSvc, orgs),
		invite.WithAcceptAudit(audited),
	)
	invites := invite.NewService(inviteStore, sendWorkflow, acceptWorkflow, invitesEnabled, log, reporter.Unexpected, invite.WithRevokeAudit(audited))

	users := user.NewService(
		userStore,
		user.GenesisConfig{Email: cfg.Genesis.Email, Password: cfg.Genesis.Password},
		log,
		reporter.Unexpected,
		user.WithInviteFinder(invites),
		user.WithSuspension(staffDirectory{orgs: orgs, store: orgStore}, audited, cfg.Compliance.ContactEmail),
	)

	onboardWorkflow := user.NewOnboardWorkflow(
		userStore,
		orgStoreForOnboard{store: orgStore},
		projectStoreForOnboard{store: projectStore},
		inviteStoreForOnboard{store: inviteStore},
		onboardPolicyFrom(cfg),
		log,
		reporter.Unexpected,
		uow,
		user.WithJoinLimits(limitSvc, orgs),
		user.WithOnboardAudit(audited),
	)

	genesisHash, err := hashGenesisPassword(cfg.Genesis.Password)
	if err != nil {
		return nil, fmt.Errorf("boot: hash genesis password: %w", err)
	}
	local := auth.NewLocalLogin(
		userStoreForAuth{store: userStore},
		auth.Genesis{
			Email:        cfg.Genesis.Email,
			PasswordHash: genesisHash,
			Name:         cfg.Genesis.Email,
		},
		log,
		reporter.Unexpected,
		auth.WithLocalNotFound(user.IsNotFoundError),
	)

	oidcOpts := []auth.OIDCOption{
		auth.WithSignupRequired(user.IsSignupRequiredError),
		auth.WithOIDCGate(users.RequireActive),
	}
	if cfg.Mode == config.ModeSelfhosted {
		oidcOpts = append(oidcOpts, auth.WithAllowSignup(func(ctx context.Context, email string) error {
			if req, rerr := onboards.Required(ctx); rerr == nil && req {
				return nil
			}
			return users.CheckOIDCSignupEligibility(ctx, email)
		}))
	}
	oidcLogin := auth.NewOIDCLogin(
		func(ctx context.Context, claims auth.EnsureClaims) (*auth.UserRef, bool, error) {
			u, err := users.EnsureFromOIDC(ctx, user.Claims(claims))
			if err != nil {
				return nil, false, err
			}
			return &auth.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, Source: u.Source, IsAdmin: u.IsAdmin, Locale: u.Locale, Theme: u.Theme, ColorMode: u.ColorMode, TipsSeen: u.TipsSeen, LastProjectID: u.LastProjectID, TermsAcceptedAt: u.TermsAcceptedAt}, false, nil
		},
		func(ctx context.Context, req auth.OnboardRequest) (auth.OnboardResult, error) {
			res, err := onboardWorkflow.Onboard(ctx, req.UserID, req.Email)
			if err != nil {
				return auth.OnboardResult{}, err
			}
			return auth.OnboardResult{OrgID: res.OrgID, ProjectID: res.ProjectID}, nil
		},
		log,
		reporter.Unexpected,
		oidcOpts...,
	)

	auths := auth.NewService(local, oidcLogin, log, reporter.Unexpected,
		auth.WithSignInGate(users.RequireActive),
		auth.WithSignInStamp(users.StampSignIn))

	keyStore := apikey.NewStore(cfg.DB, pool, pgConn)
	keyUsage := apikey.NewUsageWorker(keyStore, apiKeyUsageFlushInterval, log)
	keyScheme := apikey.NewScheme(cfg.API.KeyPrefix)
	keyAuthn := apikey.NewAuthenticator(keyStore, keyUsage, keyScheme, keyCreatorRoles{orgs: orgs},
		apikey.WithRefusalLog(log))
	keys := apikey.NewService(keyStore, keyScheme, orgs, projectServiceForAPIKeys{svc: projects}, log, reporter.Unexpected)
	keys.Audit = audited
	keys.Devices = apikeyDevices{svc: devices}
	orgs.OnMemberRemoved(keys.RevokePersonalOf)
	// SECURITY: key first, so its shape gate rejects a non-key credential without a DB call.
	tenantResolution := user.WithTenantResolution(
		orgStoreForOnboard{store: orgStore},
		projectStoreForOnboard{store: projectStore},
	)
	tokenAuthn := tokens.NewAuthenticator(k.Verifier, credentialScheme(keyScheme, cfg.Tokens.Introspection))
	chain := throttledAuthn(authn.Chain{keyAuthn, user.NewAuthenticator(tokenAuthn, userStore, tenantResolution, user.WithSuspendedContact(cfg.Compliance.ContactEmail))}, throttle)

	outages := whatsapp.NewOutages(cfg.DB, pgConn)
	alerts := alert.NewService(alert.Deps{
		Store:        alert.NewStore(cfg.DB, pgConn),
		Sessions:     alertSessions{outages: outages},
		Members:      alertMembers{svc: orgs},
		Projects:     alertProjects{projects: projects, orgs: orgs},
		Queue:        k.MailQueue,
		UnitOfWork:   uow,
		Sealer:       k.Sealer,
		Translations: bundle,
		Log:          log,
		Unexpected:   reporter.Unexpected,
	}, alertOptions(cfg, caps))

	return &Services{
		Audit:        auditRec,
		Limits:       limitSvc,
		LimitStore:   limitStore,
		Audited:      audited,
		UserStore:    userStore,
		OrgStore:     orgStore,
		ProjectStore: projectStore,
		TodoStore:    todoStore,
		InviteStore:  inviteStore,
		OnboardStore: onboardStore,
		WebhookStore: webhookStore,
		DeviceStore:  deviceStore,
		Auth:         auths,
		Users:        users,
		Orgs:         orgs,
		Projects:     projects,
		Todos:        todos,
		Invites:      invites,
		Onboards:     onboards,
		Posts:        posts,
		Categories:   categories,
		Tags:         tags,
		Webhooks:     webhooks,
		Devices:      devices,
		WhatsApp:     whatsappSvc,
		Runtime:      runtime,
		Chats:        chats,
		Contacts:     contacts,
		Messages:     messages,
		Alerts:       alerts,
		Outages:      outages,
		Onboard:      onboardWorkflow,
		Authn:        chain,
		Throttle:     throttle,
		SendSlots:    message.NewSendSlots(message.DefaultMaxConcurrentSends),
		KeyAuthn:     keyAuthn,
		APIKeys:      keys,
		APIKeyUsage:  keyUsage,
	}, nil
}

func alertOptions(cfg *config.Config, caps capabilities.Capabilities) alert.Options {
	n := cfg.Notifications.Disconnect
	return alert.Options{
		// SECURITY: List-Unsubscribe needs an absolute link, so no base URL means nothing is queued.
		MailEnabled: caps.MailEnabled && cfg.HTTP.BaseURL != "",
		Enabled:     n.Enabled,
		Grace:       n.Grace,
		Cooldown:    n.Cooldown,
		DailyOrgCap: n.DailyOrgCap,
		LinkBase:    strings.TrimRight(cfg.HTTP.BaseURL, "/") + cfg.HTTP.BasePath,
		Brand:       cmp.Or(cfg.Brand.Name, "GOpenWA"),
	}
}

func onboardPolicyFrom(cfg *config.Config) user.Policy {
	policyMode := user.PolicyModeCloud
	if cfg.Mode == config.ModeSelfhosted {
		policyMode = user.PolicyModeSelfhosted
	}
	return user.Policy{Mode: policyMode}
}

func hashGenesisPassword(plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", nil
	}
	return password.Hash(plain)
}

// NOTE: hostname/pid/nanoid names this process in lease rows, so a restart on the same host never inherits the old owner's leases.
func runtimeOwner() (string, error) {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown-host"
	}
	suffix, err := nanoid.New(8)
	if err != nil {
		return "", fmt.Errorf("boot: runtime owner: %w", err)
	}
	return host + "/" + strconv.Itoa(os.Getpid()) + "/" + suffix, nil
}
