// Package config models openwa's typed configuration and its viper-driven load path.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"golang.org/x/net/http/httpguts"

	"altalune.id/openwa/internal/platform/db"
	"altalune.id/openwa/internal/platform/notify"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/logger"
	"altalune.id/openwa/scheduler"
	"altalune.id/openwa/telemetry"
)

// Mode selects the deployment posture (selfhosted vs. multi-tenant cloud).
type Mode string

const (
	ModeSelfhosted Mode = "selfhosted"
	ModeCloud      Mode = "cloud"
)

// IsProduction reports whether the mode implies production hardening.
func (m Mode) IsProduction() bool { return m == ModeCloud }

// Config is the top-level typed configuration for openwa.
type Config struct {
	Mode          Mode                `yaml:"mode"          mapstructure:"mode"          awareness:"required,bootstrap" validate:"required,oneof=selfhosted cloud"`
	HTTP          HTTPConfig          `yaml:"http"          mapstructure:"http"`
	DB            db.DBConfig         `yaml:"db"            mapstructure:"db"`
	Genesis       GenesisConfig       `yaml:"genesis"       mapstructure:"genesis"       awareness:"bootstrap"`
	Onboard       OnboardConfig       `yaml:"onboard"       mapstructure:"onboard"`
	Tenant        TenantConfig        `yaml:"tenant"        mapstructure:"tenant"`
	OIDC          OIDCConfig          `yaml:"oidc"          mapstructure:"oidc"          awareness:"required,mode:cloud"`
	Tokens        tokens.Config       `yaml:"tokens"        mapstructure:"tokens"`
	API           APIConfig           `yaml:"api"           mapstructure:"api"`
	MCP           MCPConfig           `yaml:"mcp"           mapstructure:"mcp"`
	Session       SessionConfig       `yaml:"session"       mapstructure:"session"`
	Log           logger.Config       `yaml:"log"           mapstructure:"log"`
	Telemetry     telemetry.Config    `yaml:"telemetry"     mapstructure:"telemetry"`
	Scheduler     SchedulerConfig     `yaml:"scheduler"     mapstructure:"scheduler"`
	Queue         QueueConfig         `yaml:"queue"         mapstructure:"queue"`
	Observability ObservabilityConfig `yaml:"observability" mapstructure:"observability"`
	Mail          MailConfig          `yaml:"mail"          mapstructure:"mail"`
	Notifications NotificationsConfig `yaml:"notifications" mapstructure:"notifications" awareness:"-"`
	I18n          I18nConfig          `yaml:"i18n"          mapstructure:"i18n"`
	Compliance    ComplianceConfig    `yaml:"compliance"    mapstructure:"compliance"`
	Brand         BrandConfig         `yaml:"brand"         mapstructure:"brand"         awareness:"-"`
	Connect       ConnectConfig       `yaml:"connect"       mapstructure:"connect"       awareness:"-"`
	Security      SecurityConfig      `yaml:"security"      mapstructure:"security"`
	WhatsApp      WhatsAppConfig      `yaml:"whatsapp"      mapstructure:"whatsapp"`
	Blog          BlogConfig          `yaml:"blog"          mapstructure:"blog"`
	DataPlane     DataPlaneConfig     `yaml:"dataplane"     mapstructure:"dataplane"`
	Webhook       WebhookConfig       `yaml:"webhook"       mapstructure:"webhook"`
	Outbox        OutboxConfig        `yaml:"outbox"        mapstructure:"outbox"`
	Retention     RetentionConfig     `yaml:"retention"     mapstructure:"retention"`
	Media         MediaConfig         `yaml:"media"         mapstructure:"media"`
	RateLimit     RateLimitConfig     `yaml:"rateLimit"     mapstructure:"rateLimit"`
}

// RateLimitConfig is the one switch for every rate limit.
type RateLimitConfig struct {
	// SECURITY: false turns off every rate limit, the per-IP failed-credential gate included.
	Enabled bool `yaml:"enabled" mapstructure:"enabled" awareness:"-"`
}

// RetentionConfig sets how long messages are kept when a project has no setting of its own.
type RetentionConfig struct {
	MessageDays int `yaml:"messageDays" mapstructure:"messageDays" awareness:"-" validate:"gte=1,lte=365"`
}

// MediaConfig selects where message media is read from.
type MediaConfig struct {
	// NOTE: "wa" fetches from WhatsApp on demand; an object store is a later value.
	Store string `yaml:"store" mapstructure:"store" awareness:"bootstrap" validate:"oneof=wa"`
}

// BlogConfig gates the blog data plane's uncredentialed reads.
type BlogConfig struct {
	// SECURITY: when true an anonymous caller may read PUBLISHED posts over S3; drafts stay 404.
	PublicReads bool `yaml:"publicReads" mapstructure:"publicReads" awareness:"-"`
}

// WebhookConfig tunes outbound webhook delivery.
type WebhookConfig struct {
	// SECURITY: self-hosted dev only; allows http:// and loopback/private endpoints. Ignored in cloud mode.
	AllowInsecure bool `yaml:"allowInsecure" mapstructure:"allowInsecure" awareness:"mode:selfhosted"`
}

// OutboxConfig tunes the outbox dispatch worker.
type OutboxConfig struct {
	IdlePoll time.Duration `yaml:"idlePoll" mapstructure:"idlePoll" awareness:"-" validate:"gte=0"`
}

// DataPlaneConfig gates S3, the REST data plane.
type DataPlaneConfig struct {
	Enabled bool `yaml:"enabled" mapstructure:"enabled" awareness:"-"`
}

// SecurityConfig holds the key that seals secrets at rest.
type SecurityConfig struct {
	// SECURITY: 32 bytes as hex or standard base64; seals the session Principal, which carries a live IdP ID token.
	EncryptionKey string `yaml:"encryptionKey" mapstructure:"encryptionKey" awareness:"required,secret,bootstrap"`
}

// ComplianceConfig gates the T&C acceptance flow.
type ComplianceConfig struct {
	TermsURL          string `yaml:"termsURL"          mapstructure:"termsURL"          validate:"omitempty,url"`
	PrivacyURL        string `yaml:"privacyURL"        mapstructure:"privacyURL"        validate:"omitempty,url"`
	RequireAcceptance bool   `yaml:"requireAcceptance" mapstructure:"requireAcceptance"`
	ContactEmail      string `yaml:"contactEmail"      mapstructure:"contactEmail"      validate:"omitempty,email" awareness:"-"`
}

// BrandConfig names the product in the console shell.
type BrandConfig struct {
	Name         string `yaml:"name" mapstructure:"name" awareness:"-"`
	MarketingURL string `yaml:"marketingURL" mapstructure:"marketingURL" awareness:"-" validate:"omitempty,http_url"`
}

// ConnectConfig configures the connect-an-agent card.
type ConnectConfig struct {
	RecommendedAgent RecommendedAgentConfig `yaml:"recommendedAgent" mapstructure:"recommendedAgent" awareness:"-"`
}

// RecommendedAgentConfig names one optional agent tile on the connect card; set all three fields or none.
type RecommendedAgentConfig struct {
	Name       string `yaml:"name"       mapstructure:"name"       awareness:"-" validate:"required_with=ConsoleURL GuideURL,max=40"`
	ConsoleURL string `yaml:"consoleURL" mapstructure:"consoleURL" awareness:"-" validate:"required_with=Name GuideURL,omitempty,url,startswith=https://"`
	GuideURL   string `yaml:"guideURL"   mapstructure:"guideURL"   awareness:"-" validate:"required_with=Name ConsoleURL,omitempty,url,startswith=https://"`
}

// I18nConfig configures the SSR i18n subsystem.
type I18nConfig struct {
	DefaultLocale string `yaml:"defaultLocale" mapstructure:"defaultLocale" awareness:"required,bootstrap"`
}

// HTTPConfig configures the web-facing HTTP server.
type HTTPConfig struct {
	Addr         string    `yaml:"addr"         mapstructure:"addr"         awareness:"required"`
	BasePath     string    `yaml:"basePath"     mapstructure:"basePath"`
	BaseURL      string    `yaml:"baseURL"      mapstructure:"baseURL"      awareness:"required"                  validate:"omitempty,url"`
	CookieSecure bool      `yaml:"cookieSecure" mapstructure:"cookieSecure"`
	StateSecret  string    `yaml:"stateSecret"  mapstructure:"stateSecret"  awareness:"required,secret,bootstrap"`
	RobotsTxt    string    `yaml:"robotsTxt"    mapstructure:"robotsTxt"`
	CSP          CSPConfig `yaml:"csp"          mapstructure:"csp"`
	// TrustedProxyHops is how many proxies that append to X-Forwarded-For sit in front of openwa; 0 keys rate limits on RemoteAddr.
	TrustedProxyHops int `yaml:"trustedProxyHops" mapstructure:"trustedProxyHops" awareness:"required" validate:"gte=0"`
	// ClientIPHeader names a header the edge overwrites with the client IP on every request; it wins over TrustedProxyHops when it parses.
	ClientIPHeader string `yaml:"clientIPHeader" mapstructure:"clientIPHeader"`
}

// CSPConfig configures the Content-Security-Policy response header.
type CSPConfig struct {
	// SECURITY: disabling this lets markup injected into user content execute in a viewer's session.
	Enabled bool `yaml:"enabled"    mapstructure:"enabled"    awareness:"required"`
	// ReportOnly logs violations without blocking.
	ReportOnly bool   `yaml:"reportOnly" mapstructure:"reportOnly" awareness:"-"`
	ReportURI  string `yaml:"reportURI"  mapstructure:"reportURI"  awareness:"-"                validate:"omitempty,uri"`
}

// WhatsAppConfig selects the WhatsApp engine, the name shown under Linked Devices, and the runtime's lease timing.
type WhatsAppConfig struct {
	Engine           string        `yaml:"engine"           mapstructure:"engine"           awareness:"bootstrap" validate:"required,oneof=whatsmeow"`
	ClientName       string        `yaml:"clientName"       mapstructure:"clientName"       awareness:"-"         validate:"required"`
	LeaseTTL         time.Duration `yaml:"leaseTTL"         mapstructure:"leaseTTL"         awareness:"-"         validate:"gte=0"`
	LeaseInterval    time.Duration `yaml:"leaseInterval"    mapstructure:"leaseInterval"    awareness:"-"         validate:"gte=0"`
	LinkTimeout      time.Duration `yaml:"linkTimeout"      mapstructure:"linkTimeout"      awareness:"-"         validate:"gte=0"`
	ParkFor          time.Duration `yaml:"parkFor"          mapstructure:"parkFor"          awareness:"-"         validate:"gte=0"`
	InboundQueueSize int           `yaml:"inboundQueueSize" mapstructure:"inboundQueueSize" awareness:"-"         validate:"gte=0"`

	SendSpacingMin   time.Duration `yaml:"sendSpacingMin"   mapstructure:"sendSpacingMin"   awareness:"-" validate:"gte=0"`
	SendSpacingMax   time.Duration `yaml:"sendSpacingMax"   mapstructure:"sendSpacingMax"   awareness:"-" validate:"gte=0"`
	MediaMaxBytes    int64         `yaml:"mediaMaxBytes"    mapstructure:"mediaMaxBytes"    awareness:"-" validate:"gt=0"`
	TypingBeforeText bool          `yaml:"typingBeforeText" mapstructure:"typingBeforeText" awareness:"-"`
	SenderIdlePoll   time.Duration `yaml:"senderIdlePoll"   mapstructure:"senderIdlePoll"   awareness:"-" validate:"gte=0"`

	DefaultCountryCode string `yaml:"defaultCountryCode" mapstructure:"defaultCountryCode" awareness:"-" validate:"omitempty,number,max=3,startsnotwith=0"`
}

// GenesisConfig configures the built-in admin account.
type GenesisConfig struct {
	Email      string `yaml:"email"      mapstructure:"email"      awareness:"-"`
	Password   string `yaml:"password"   mapstructure:"password"   awareness:"bootstrap,secret"`
	BreakGlass bool   `yaml:"breakGlass" mapstructure:"breakGlass" awareness:"bootstrap,mode:cloud"`
}

// OnboardConfig configures the first-time setup flow at /onboard.
type OnboardConfig struct {
	SetupToken string `yaml:"setupToken" mapstructure:"setupToken" awareness:"-,secret"`
}

// TenantConfig configures multi-tenant partitioning and RLS-audit inputs.
type TenantConfig struct {
	RLSEnforce              bool               `yaml:"rlsEnforce"              mapstructure:"rlsEnforce"               awareness:"bootstrap"`
	SingletonOrg            SingletonOrgConfig `yaml:"singletonOrg"            mapstructure:"singletonOrg"`
	PersonalOrgSlugFallback string             `yaml:"personalOrgSlugFallback" mapstructure:"personalOrgSlugFallback"`
	PersonalProjectSlug     string             `yaml:"personalProjectSlug"     mapstructure:"personalProjectSlug"      awareness:"-"`
	TenantScopedTables      []string           `yaml:"tenantScopedTables"      mapstructure:"tenantScopedTables"       awareness:"bootstrap"`
}

// SingletonOrgConfig seeds the first organization created during onboarding.
type SingletonOrgConfig struct {
	Slug string `yaml:"slug" mapstructure:"slug" awareness:"bootstrap"`
	Name string `yaml:"name" mapstructure:"name" awareness:"bootstrap"`
}

// OIDCConfig configures the OIDC login flow used by the CLI and web surfaces.
type OIDCConfig struct {
	Issuer             string   `yaml:"issuer"             mapstructure:"issuer"             awareness:"required,mode:cloud" validate:"omitempty,url"`
	ClientID           string   `yaml:"clientID"           mapstructure:"clientID"           awareness:"required,mode:cloud"`
	ClientSecret       string   `yaml:"clientSecret"       mapstructure:"clientSecret"       awareness:"required,mode:cloud,secret"`
	CLIClientID        string   `yaml:"cliClientID"        mapstructure:"cliClientID"        awareness:"-"`
	Scopes             []string `yaml:"scopes"             mapstructure:"scopes"             awareness:"-"`
	RedirectPort       int      `yaml:"redirectPort"       mapstructure:"redirectPort"       awareness:"-" validate:"gte=0,lte=65535"`
	ButtonLabel        string   `yaml:"buttonLabel"        mapstructure:"buttonLabel"        awareness:"-"`
	ButtonLogoURL      string   `yaml:"buttonLogoURL"      mapstructure:"buttonLogoURL"      awareness:"-" validate:"omitempty,url"`
	EndSessionOnLogout bool     `yaml:"endSessionOnLogout" mapstructure:"endSessionOnLogout" awareness:"-"`
}

// APIConfig configures the Connect-RPC API surface.
type APIConfig struct {
	Enabled   bool          `yaml:"enabled"   mapstructure:"enabled"`
	KeyPrefix string        `yaml:"keyPrefix" mapstructure:"keyPrefix" awareness:"-"`
	OpenAPI   OpenAPIConfig `yaml:"openapi"   mapstructure:"openapi"`
}

// MCPConfig configures the Model Context Protocol surface mounted at basePath+"/mcp".
type MCPConfig struct {
	Enabled          bool   `yaml:"enabled"          mapstructure:"enabled"          awareness:"-"`
	Audience         string `yaml:"audience"         mapstructure:"audience"         awareness:"-"`
	AudienceOverride bool   `yaml:"audienceOverride" mapstructure:"audienceOverride" awareness:"-"`
	AppsUI           bool   `yaml:"appsUI"           mapstructure:"appsUI"           awareness:"-"`
	// Introspection registers the MCP resource server at the issuer's RFC 7662 endpoint, for personal tokens.
	Introspection tokens.IntrospectionConfig `yaml:"introspection" mapstructure:"introspection" awareness:"-"`
}

// OpenAPIConfig configures the OpenAPI documentation endpoint.
type OpenAPIConfig struct {
	Enabled           bool   `yaml:"enabled"           mapstructure:"enabled"`
	RequireBasicAuth  bool   `yaml:"requireBasicAuth"  mapstructure:"requireBasicAuth"`
	BasicAuthUser     string `yaml:"basicAuthUser"     mapstructure:"basicAuthUser"`
	BasicAuthPassword string `yaml:"basicAuthPassword" mapstructure:"basicAuthPassword" awareness:"secret"`
}

// SessionConfig locates the CLI session cache on disk.
type SessionConfig struct {
	Path string `yaml:"path" mapstructure:"path"`
}

// ObservabilityConfig wires the incident-reporter fan-out sinks.
type ObservabilityConfig struct {
	Reporter notify.Config `yaml:"reporter" mapstructure:"reporter"`
}

// MailConfig configures the transactional mailer. NOTE: mirrors legacy config.MailConfig until the mailer package publishes its own.
type MailConfig struct {
	Driver string       `yaml:"driver" mapstructure:"driver"`
	From   string       `yaml:"from"   mapstructure:"from"`
	SMTP   SMTPConfig   `yaml:"smtp"   mapstructure:"smtp"`
	Resend ResendConfig `yaml:"resend" mapstructure:"resend"`
	// IdlePoll is the longest wait between two mail queue sweeps when no enqueue wakes the worker.
	IdlePoll time.Duration `yaml:"idlePoll" mapstructure:"idlePoll" awareness:"-" validate:"gte=0"`
}

// NotificationsConfig tunes the emails GOpenWA sends on its own.
type NotificationsConfig struct {
	Disconnect DisconnectNotifyConfig `yaml:"disconnect" mapstructure:"disconnect" awareness:"-"`
}

// DisconnectNotifyConfig tunes the email sent when a number stays disconnected; Enabled is the server-wide kill switch.
type DisconnectNotifyConfig struct {
	Enabled     bool          `yaml:"enabled"     mapstructure:"enabled"     awareness:"-"`
	Grace       time.Duration `yaml:"grace"       mapstructure:"grace"       awareness:"-" validate:"gt=0"`
	Cooldown    time.Duration `yaml:"cooldown"    mapstructure:"cooldown"    awareness:"-" validate:"gtefield=Grace"`
	DailyOrgCap int           `yaml:"dailyOrgCap" mapstructure:"dailyOrgCap" awareness:"-" validate:"gte=1"`
}

// SMTPConfig configures the SMTP driver used by MailConfig.
type SMTPConfig struct {
	Host string `yaml:"host" mapstructure:"host"`
	Port int    `yaml:"port" mapstructure:"port" validate:"gte=0,lte=65535"`
	User string `yaml:"user" mapstructure:"user"`
	Pass string `yaml:"pass" mapstructure:"pass" awareness:"secret"`
	TLS  bool   `yaml:"tls"  mapstructure:"tls"`
}

// ResendConfig configures the Resend driver used by MailConfig. https://resend.com/docs/api-reference/emails/send-email
type ResendConfig struct {
	APIKey      string `yaml:"apiKey"      mapstructure:"apiKey"      awareness:"secret"`
	Endpoint    string `yaml:"endpoint"    mapstructure:"endpoint"`
	MaxAttempts int    `yaml:"maxAttempts" mapstructure:"maxAttempts" validate:"gte=0,lte=10"`
}

// SchedulerConfig tunes the periodic-job runner.
type SchedulerConfig struct {
	Enabled       bool                          `yaml:"enabled"       mapstructure:"enabled"       awareness:"bootstrap"`
	Timezone      string                        `yaml:"timezone"      mapstructure:"timezone"      awareness:"bootstrap"`
	ShutdownGrace time.Duration                 `yaml:"shutdownGrace" mapstructure:"shutdownGrace" awareness:"-"        validate:"gte=0"`
	Jobs          map[string]SchedulerJobConfig `yaml:"jobs"          mapstructure:"jobs"          awareness:"-"`
}

// SchedulerJobConfig overrides per-job scheduler settings by job name.
type SchedulerJobConfig struct {
	Timezone string `yaml:"timezone" mapstructure:"timezone" awareness:"-"`
}

// QueueConfig configures the NATS JetStream connection behind queue.Submit and the consumer.
type QueueConfig struct {
	Enabled        bool          `yaml:"enabled"        mapstructure:"enabled"        awareness:"-"`
	URL            string        `yaml:"url"            mapstructure:"url"            awareness:"secret"`
	Token          string        `yaml:"token"          mapstructure:"token"          awareness:"secret"`
	User           string        `yaml:"user"           mapstructure:"user"           awareness:"-"`
	Password       string        `yaml:"password"       mapstructure:"password"       awareness:"secret"`
	ConnectTimeout time.Duration `yaml:"connectTimeout" mapstructure:"connectTimeout" awareness:"-"      validate:"gte=0"`
}

// GetTimezone resolves Timezone via time.LoadLocation; empty returns time.UTC.
func (s *SchedulerConfig) GetTimezone() (*time.Location, error) {
	if s == nil || s.Timezone == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return nil, fmt.Errorf("config: scheduler.timezone %q: %w", s.Timezone, err)
	}
	return loc, nil
}

// Locations resolves every configured zone and returns a per-job lookup falling back to Timezone, then UTC.
func (s *SchedulerConfig) Locations() (scheduler.LocationFunc, error) {
	fallback, err := s.GetTimezone()
	if err != nil {
		return nil, err
	}
	if s == nil || len(s.Jobs) == 0 {
		return scheduler.FixedLocation(fallback), nil
	}
	perJob := make(map[string]*time.Location, len(s.Jobs))
	for name, jc := range s.Jobs {
		if jc.Timezone == "" {
			continue
		}
		loc, lErr := time.LoadLocation(jc.Timezone)
		if lErr != nil {
			return nil, fmt.Errorf("config: scheduler.jobs.%s.timezone %q: %w", name, jc.Timezone, lErr)
		}
		perJob[name] = loc
	}
	return func(jobName string) *time.Location {
		if loc, ok := perJob[jobName]; ok {
			return loc
		}
		return fallback
	}, nil
}

// Validate cascades to each subsystem then runs the struct-tag pass and the cross-field invariants.
func (c *Config) Validate() error {
	c.Mode = Mode(strings.ToLower(strings.TrimSpace(string(c.Mode))))
	if err := c.DB.Validate(); err != nil {
		return err
	}
	if err := c.Log.Validate(); err != nil {
		return err
	}
	if err := c.Telemetry.Validate(); err != nil {
		return err
	}
	if err := validate().Struct(c); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return validateInvariants(c)
}

var v10 = validator.New() //nolint:gochecknoglobals // validator instance is stateless + safe for concurrent use; shared per go-playground/validator conventions.

func validate() *validator.Validate { return v10 }

func validateInvariants(c *Config) error {
	if err := validateWhatsAppLease(c); err != nil {
		return err
	}
	if err := validateGenesisPasswordNeedsEmail(c); err != nil {
		return err
	}
	if err := validateTokens(c); err != nil {
		return err
	}
	if err := validateMCP(c); err != nil {
		return err
	}
	if err := validateQueueNeedsURL(c); err != nil {
		return err
	}
	if err := validateQueueCredentials(c); err != nil {
		return err
	}
	if err := validateSendSpacing(c); err != nil {
		return err
	}
	if err := validateBaseURLNeeded(c); err != nil {
		return err
	}
	if err := validateClientIPHeader(c); err != nil {
		return err
	}
	switch c.Mode {
	case ModeSelfhosted:
		if err := validateSelfhosted(c); err != nil {
			return err
		}
	case ModeCloud:
		if err := validateCloud(c); err != nil {
			return err
		}
	}
	return validateEncryptionKey(c)
}

func validateWhatsAppLease(c *Config) error {
	w := c.WhatsApp
	if w.LeaseInterval <= 0 {
		return errors.New("config: whatsapp.leaseInterval must be positive (set " + EnvVar("whatsapp.leaseInterval") + ")")
	}
	if w.LeaseTTL <= 2*w.LeaseInterval {
		return fmt.Errorf("config: whatsapp.leaseTTL (%s) must exceed 2 x whatsapp.leaseInterval (%s), or one missed renewal loses every device", w.LeaseTTL, w.LeaseInterval)
	}
	if w.LinkTimeout <= 0 {
		return errors.New("config: whatsapp.linkTimeout must be positive (set " + EnvVar("whatsapp.linkTimeout") + ")")
	}
	return nil
}

func validateSelfhosted(_ *Config) error { return nil }

func validateCloud(c *Config) error {
	if err := validateCloudOIDC(c); err != nil {
		return err
	}
	if err := validateCloudGenesisEmail(c); err != nil {
		return err
	}
	if err := validateCloudGenesisPasswordBreakGlass(c); err != nil {
		return err
	}
	if err := validateCloudSingletonOrg(c); err != nil {
		return err
	}
	if err := validateAutoMigrateNeedsMigrator(c); err != nil {
		return err
	}
	if err := validateCloudLegalContact(c); err != nil {
		return err
	}
	return validateCloudStateSecret(c)
}

func validateCloudLegalContact(c *Config) error {
	builtIn := c.Compliance.TermsURL == "" || c.Compliance.PrivacyURL == ""
	if builtIn && strings.TrimSpace(c.Compliance.ContactEmail) == "" {
		return errors.New("config: mode=cloud serving the built-in terms or privacy page requires compliance.contactEmail (set " + EnvVar("compliance.contactEmail") + ")")
	}
	return nil
}

func validateCloudOIDC(c *Config) error {
	if c.OIDC.Issuer == "" {
		return errors.New("config: mode=cloud requires oidc.issuer (set OPENWA_OIDC_ISSUER)")
	}
	if c.OIDC.ClientID == "" {
		return errors.New("config: mode=cloud requires oidc.clientID (set OPENWA_OIDC_CLIENT_ID)")
	}
	if c.OIDC.ClientSecret == "" {
		return errors.New("config: mode=cloud requires oidc.clientSecret (set OPENWA_OIDC_CLIENT_SECRET)")
	}
	return nil
}

func validateCloudGenesisEmail(c *Config) error {
	if c.Genesis.Email == "" {
		return errors.New("config: mode=cloud requires genesis.email — first-boot admin identity, matched against OIDC subject email (set OPENWA_GENESIS_EMAIL)")
	}
	return nil
}

func validateQueueNeedsURL(c *Config) error {
	if c.Queue.Enabled && c.Queue.URL == "" {
		return errors.New("config: queue.enabled=true requires queue.url (set OPENWA_QUEUE_URL)")
	}
	return nil
}

// QueueCredentialsConflictError reports queue.token set together with queue.user or queue.password.
type QueueCredentialsConflictError struct{}

func (*QueueCredentialsConflictError) Error() string {
	return "config: queue.token and queue.user/queue.password are mutually exclusive — a token authenticates to a server without accounts, a user to one account (unset OPENWA_QUEUE_TOKEN, or unset OPENWA_QUEUE_USER and OPENWA_QUEUE_PASSWORD)"
}

// IsQueueCredentialsConflictError reports whether err is a *QueueCredentialsConflictError.
func IsQueueCredentialsConflictError(err error) bool {
	var target *QueueCredentialsConflictError
	return errors.As(err, &target)
}

// QueueCredentialsIncompleteError reports queue.user without queue.password, or the reverse.
type QueueCredentialsIncompleteError struct {
	Missing string
}

func (e *QueueCredentialsIncompleteError) Error() string {
	return fmt.Sprintf("config: queue.user and queue.password are set together — %s is missing (set OPENWA_QUEUE_%s)", e.Missing, strings.ToUpper(strings.TrimPrefix(e.Missing, "queue.")))
}

// IsQueueCredentialsIncompleteError reports whether err is a *QueueCredentialsIncompleteError.
func IsQueueCredentialsIncompleteError(err error) bool {
	var target *QueueCredentialsIncompleteError
	return errors.As(err, &target)
}

func validateQueueCredentials(c *Config) error {
	q := c.Queue
	if q.Token != "" && (q.User != "" || q.Password != "") {
		return &QueueCredentialsConflictError{}
	}
	if q.User != "" && q.Password == "" {
		return &QueueCredentialsIncompleteError{Missing: "queue.password"}
	}
	if q.Password != "" && q.User == "" {
		return &QueueCredentialsIncompleteError{Missing: "queue.user"}
	}
	return nil
}

func validateSendSpacing(c *Config) error {
	if c.WhatsApp.SendSpacingMax < c.WhatsApp.SendSpacingMin {
		return fmt.Errorf("config: whatsapp.sendSpacingMax (%s) is below whatsapp.sendSpacingMin (%s) (set %s)", c.WhatsApp.SendSpacingMax, c.WhatsApp.SendSpacingMin, EnvVar("whatsapp.sendSpacingMax"))
	}
	return nil
}

// DataPlaneBaseURLRequiredError reports dataplane.enabled with no http.baseURL for webhook media URLs to point at.
type DataPlaneBaseURLRequiredError struct{}

func (*DataPlaneBaseURLRequiredError) Error() string {
	return "config: dataplane.enabled requires http.baseURL: message.received webhooks carry media URLs on the data plane (set OPENWA_HTTP_BASE_URL, or set OPENWA_DATAPLANE_ENABLED=false)"
}

// IsDataPlaneBaseURLRequiredError reports whether err is a *DataPlaneBaseURLRequiredError.
func IsDataPlaneBaseURLRequiredError(err error) bool {
	var target *DataPlaneBaseURLRequiredError
	return errors.As(err, &target)
}

func validateBaseURLNeeded(c *Config) error {
	if c.DataPlane.Enabled && c.HTTP.BaseURL == "" {
		return &DataPlaneBaseURLRequiredError{}
	}
	return nil
}

// HTTPClientIPHeaderInvalidError reports an http.clientIPHeader that is not a valid HTTP header name.
type HTTPClientIPHeaderInvalidError struct {
	Value string
}

func (e *HTTPClientIPHeaderInvalidError) Error() string {
	return fmt.Sprintf("config: http.clientIPHeader %q is not a valid HTTP header name (set %s)", e.Value, EnvVar("http.clientIPHeader"))
}

// IsHTTPClientIPHeaderInvalidError reports whether err is a *HTTPClientIPHeaderInvalidError.
func IsHTTPClientIPHeaderInvalidError(err error) bool {
	var target *HTTPClientIPHeaderInvalidError
	return errors.As(err, &target)
}

func validateClientIPHeader(c *Config) error {
	if h := c.HTTP.ClientIPHeader; h != "" && !httpguts.ValidHeaderFieldName(h) {
		return &HTTPClientIPHeaderInvalidError{Value: h}
	}
	return nil
}

func validateEncryptionKey(c *Config) error {
	if c.Security.EncryptionKey == "" {
		return errors.New("config: security.encryptionKey is required — 32 bytes hex or base64; without it persisted sessions and webhook secrets cannot be sealed (set " + EnvVar("security.encryptionKey") + ")")
	}
	return nil
}

func validateGenesisPasswordNeedsEmail(c *Config) error {
	if c.Genesis.Password != "" && c.Genesis.Email == "" {
		return errors.New("config: genesis.password without genesis.email — no account is created, so the password is silently ignored (set OPENWA_GENESIS_EMAIL, or unset OPENWA_GENESIS_PASSWORD)")
	}
	return nil
}

func validateCloudGenesisPasswordBreakGlass(c *Config) error {
	if c.Genesis.Password != "" && !c.Genesis.BreakGlass {
		return errors.New("config: mode=cloud with genesis.password requires genesis.breakGlass=true — the /login local form is hidden in cloud otherwise (set OPENWA_GENESIS_BREAK_GLASS=true, or unset OPENWA_GENESIS_PASSWORD)")
	}
	return nil
}

func validateCloudSingletonOrg(c *Config) error {
	if c.Tenant.SingletonOrg.Name == "" {
		return errors.New("config: mode=cloud requires tenant.singletonOrg.name — the display name of the first organization (set OPENWA_TENANT_SINGLETON_ORG_NAME)")
	}
	return nil
}

func validateCloudStateSecret(c *Config) error {
	if c.HTTP.StateSecret == "" {
		return fmt.Errorf("config: mode=cloud requires http.stateSecret — without it a fresh key is minted every boot and every session stops verifying after a restart; generate one with `openssl rand -hex 32` (set %s)", EnvVar("http.stateSecret"))
	}
	return nil
}

func validateAutoMigrateNeedsMigrator(c *Config) error {
	if !c.DB.AllowBypassRLS && c.DB.AutoMigrate && c.DB.Migrator.DSN == "" {
		return fmt.Errorf("config: mode=cloud with autoMigrate and RLS enforced requires db.migrator.dsn — run scripts/db/provision.sh (APP=openwa DB_NAME=openwa) and set %s to the openwa_migrator credential, or disable autoMigrate and run migrations out-of-band", EnvVar("db.migrator.dsn"))
	}
	return nil
}

// MCPIssuerRequiredError reports mcp.enabled in cloud mode with no tokens.issuer to verify MCP access tokens against.
type MCPIssuerRequiredError struct{}

func (*MCPIssuerRequiredError) Error() string {
	return "config: mcp.enabled in cloud mode requires tokens.issuer — key-only MCP is a selfhosted mode (set OPENWA_TOKENS_ISSUER, or unset OPENWA_MCP_ENABLED)"
}

// IsMCPIssuerRequiredError reports whether err is an *MCPIssuerRequiredError.
func IsMCPIssuerRequiredError(err error) bool {
	var target *MCPIssuerRequiredError
	return errors.As(err, &target)
}

// MCPBaseURLRequiredError reports mcp.enabled with neither http.baseURL nor an explicit mcp.audience.
type MCPBaseURLRequiredError struct{}

func (*MCPBaseURLRequiredError) Error() string {
	return "config: mcp.enabled requires http.baseURL to derive mcp.audience — without it the audience cannot name this deployment (set OPENWA_HTTP_BASE_URL, or set OPENWA_MCP_AUDIENCE with OPENWA_MCP_AUDIENCE_OVERRIDE=true)"
}

// IsMCPBaseURLRequiredError reports whether err is an *MCPBaseURLRequiredError.
func IsMCPBaseURLRequiredError(err error) bool {
	var target *MCPBaseURLRequiredError
	return errors.As(err, &target)
}

// MCPAudienceInvalidError reports an mcp.audience that is not an absolute, fragment-free URL.
type MCPAudienceInvalidError struct {
	Audience string
	Reason   string
}

func (e *MCPAudienceInvalidError) Error() string {
	return fmt.Sprintf("config: mcp.audience %q is %s — a token audience must be an absolute, fragment-free URL identifying this MCP endpoint (set OPENWA_MCP_AUDIENCE)", e.Audience, e.Reason)
}

// IsMCPAudienceInvalidError reports whether err is an *MCPAudienceInvalidError.
func IsMCPAudienceInvalidError(err error) bool {
	var target *MCPAudienceInvalidError
	return errors.As(err, &target)
}

// MCPAudienceMismatchError reports an mcp.audience that names something other than the mounted endpoint.
type MCPAudienceMismatchError struct {
	Audience string
	Mounted  string
}

func (e *MCPAudienceMismatchError) Error() string {
	// SECURITY: an audience naming another resource means tokens minted for that resource are accepted here.
	return fmt.Sprintf("config: mcp.audience %q does not match the mounted endpoint %q — tokens minted for another resource would be accepted (set OPENWA_MCP_AUDIENCE=%s, or OPENWA_MCP_AUDIENCE_OVERRIDE=true when a proxy rewrites the public URL)", e.Audience, e.Mounted, e.Mounted)
}

// IsMCPAudienceMismatchError reports whether err is an *MCPAudienceMismatchError.
func IsMCPAudienceMismatchError(err error) bool {
	var target *MCPAudienceMismatchError
	return errors.As(err, &target)
}

// MCPAudienceCollisionError reports an mcp.audience equal to tokens.audience.
type MCPAudienceCollisionError struct {
	Audience string
}

func (e *MCPAudienceCollisionError) Error() string {
	// SECURITY: a shared audience lets a token minted for the MCP endpoint, carrying only its narrow scopes, authenticate on the control plane.
	return fmt.Sprintf("config: mcp.audience and tokens.audience are both %q — the MCP endpoint and the control plane must have distinct token audiences (set %s or %s)",
		e.Audience, EnvVar("mcp.audience"), EnvVar("tokens.audience"))
}

// IsMCPAudienceCollisionError reports whether err is an *MCPAudienceCollisionError.
func IsMCPAudienceCollisionError(err error) bool {
	var target *MCPAudienceCollisionError
	return errors.As(err, &target)
}

func validateMCP(c *Config) error {
	if !c.MCP.Enabled {
		return nil
	}
	if c.Tokens.Issuer == "" {
		return validateMCPKeyOnly(c)
	}
	if err := validateMCPNeedsBaseURL(c); err != nil {
		return err
	}
	return validateMCPAudience(c)
}

func validateMCPKeyOnly(c *Config) error {
	if c.Mode == ModeCloud {
		return &MCPIssuerRequiredError{}
	}
	if c.HTTP.BaseURL == "" && c.MCP.Audience == "" {
		return nil
	}
	return validateMCPAudience(c)
}

func validateMCPNeedsBaseURL(c *Config) error {
	if c.MCP.Audience == "" && c.HTTP.BaseURL == "" {
		return &MCPBaseURLRequiredError{}
	}
	return nil
}

func validateMCPAudience(c *Config) error {
	mounted := defaultMCPAudience(c.HTTP.BaseURL, c.HTTP.BasePath)
	if c.MCP.Audience == "" {
		c.MCP.Audience = mounted
	}
	u, err := url.Parse(c.MCP.Audience)
	if err != nil {
		return &MCPAudienceInvalidError{Audience: c.MCP.Audience, Reason: "not a URL"}
	}
	if !u.IsAbs() {
		return &MCPAudienceInvalidError{Audience: c.MCP.Audience, Reason: "not absolute"}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return &MCPAudienceInvalidError{Audience: c.MCP.Audience, Reason: "not an http(s) URL"}
	}
	if u.Host == "" {
		return &MCPAudienceInvalidError{Audience: c.MCP.Audience, Reason: "missing a host"}
	}
	if strings.Contains(c.MCP.Audience, "#") {
		return &MCPAudienceInvalidError{Audience: c.MCP.Audience, Reason: "carrying a fragment"}
	}
	if !c.MCP.AudienceOverride && c.MCP.Audience != mounted {
		return &MCPAudienceMismatchError{Audience: c.MCP.Audience, Mounted: mounted}
	}
	if c.Tokens.Audience == c.MCP.Audience {
		return &MCPAudienceCollisionError{Audience: c.MCP.Audience}
	}
	return nil
}

// TokensIssuerMismatchError reports a tokens.issuer that differs from oidc.issuer, so signed-in users could never be found by their bearer tokens.
type TokensIssuerMismatchError struct {
	Tokens string
	OIDC   string
}

func (e *TokensIssuerMismatchError) Error() string {
	return fmt.Sprintf("config: tokens.issuer %q differs from oidc.issuer %q — users are keyed by (issuer, subject), so a token from another issuer finds no user (set %s to %s)",
		e.Tokens, e.OIDC, EnvVar("tokens.issuer"), EnvVar("oidc.issuer"))
}

// IsTokensIssuerMismatchError reports whether err is a *TokensIssuerMismatchError.
func IsTokensIssuerMismatchError(err error) bool {
	_, ok := errors.AsType[*TokensIssuerMismatchError](err)
	return ok
}

func validateTokens(c *Config) error {
	if c.Tokens.Issuer != "" && c.OIDC.Issuer != "" && c.Tokens.Issuer != c.OIDC.Issuer {
		return &TokensIssuerMismatchError{Tokens: c.Tokens.Issuer, OIDC: c.OIDC.Issuer}
	}
	if c.Tokens.Audience == "" && c.HTTP.BaseURL != "" {
		c.Tokens.Audience = defaultAPIAudience(c.HTTP.BaseURL, c.HTTP.BasePath)
	}
	return nil
}

func defaultAPIAudience(baseURL, basePath string) string {
	return strings.TrimRight(baseURL, "/") + strings.TrimRight(basePath, "/") + "/api"
}

func defaultMCPAudience(baseURL, basePath string) string {
	return strings.TrimRight(baseURL, "/") + strings.TrimRight(basePath, "/") + "/mcp"
}
