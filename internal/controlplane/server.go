// Package controlplane wires the Connect-RPC handlers into an http.Handler.
package controlplane

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/reflect/protoreflect"

	apikeyv1 "altalune.id/openwa/gen/go/apikey/v1"
	apikeyv1connect "altalune.id/openwa/gen/go/apikey/v1/apikeyv1connect"
	authv1 "altalune.id/openwa/gen/go/auth/v1"
	authv1connect "altalune.id/openwa/gen/go/auth/v1/authv1connect"
	blogv1 "altalune.id/openwa/gen/go/blog/v1"
	blogv1connect "altalune.id/openwa/gen/go/blog/v1/blogv1connect"
	chatv1 "altalune.id/openwa/gen/go/chat/v1"
	chatv1connect "altalune.id/openwa/gen/go/chat/v1/chatv1connect"
	contactv1 "altalune.id/openwa/gen/go/contact/v1"
	contactv1connect "altalune.id/openwa/gen/go/contact/v1/contactv1connect"
	devicev1 "altalune.id/openwa/gen/go/device/v1"
	devicev1connect "altalune.id/openwa/gen/go/device/v1/devicev1connect"
	messagev1 "altalune.id/openwa/gen/go/message/v1"
	messagev1connect "altalune.id/openwa/gen/go/message/v1/messagev1connect"
	orgv1 "altalune.id/openwa/gen/go/org/v1"
	orgv1connect "altalune.id/openwa/gen/go/org/v1/orgv1connect"
	projectv1 "altalune.id/openwa/gen/go/project/v1"
	projectv1connect "altalune.id/openwa/gen/go/project/v1/projectv1connect"
	todov1 "altalune.id/openwa/gen/go/todo/v1"
	todov1connect "altalune.id/openwa/gen/go/todo/v1/todov1connect"
	webhookv1 "altalune.id/openwa/gen/go/webhook/v1"
	webhookv1connect "altalune.id/openwa/gen/go/webhook/v1/webhookv1connect"
	"altalune.id/openwa/internal/apikey"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/auth"
	"altalune.id/openwa/internal/blog"
	"altalune.id/openwa/internal/blog/category"
	"altalune.id/openwa/internal/blog/tag"
	"altalune.id/openwa/internal/chat"
	"altalune.id/openwa/internal/contact"
	"altalune.id/openwa/internal/controlplane/interceptor"
	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/invite"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/todo"
	"altalune.id/openwa/internal/user"
	"altalune.id/openwa/internal/webhook"
)

// Server holds the wired Connect handlers and their runtime configuration.
type Server struct {
	Cfg    *config.Config
	Kernel *platform.Kernel

	Auths    *auth.Service
	Users    *user.Service
	Orgs     *org.Service
	Projects *project.Service
	Todos    *todo.Service
	Invites  *invite.Service

	Posts      *blog.Service
	Categories *category.Service
	Tags       *tag.Service
	Devices    *device.Service

	// APIKeys is set by boot after New returns, mirroring Authn below.
	APIKeys *apikey.Service

	// Messages, Chats and Contacts are set by boot after New returns, like APIKeys.
	Messages *message.Service
	Chats    *chat.Service
	Contacts *contact.Service
	// Webhooks is set by boot after New returns, like Messages.
	Webhooks *webhook.Service
	// SendSlots is the process-wide send pool shared with the data plane; nil gives this server a pool of its own.
	SendSlots *message.SendSlots

	AuthSvc    *AuthService
	TodoSvc    *TodoService
	BlogSvc    *BlogService
	ProjectSvc *ProjectService
	DeviceSvc  *DeviceService
	MemberSvc  *MemberService
	OrgSvc     *OrgService
	WebhookSvc *WebhookService
	APIKeySvc  *APIKeyService

	MessageSvc *MessageService
	ChatSvc    *ChatService
	ContactSvc *ContactService

	Authn authn.Authenticator
	// Resource is the control plane's protected resource, named in every 401 and 403 challenge; nil sends none.
	Resource *tokens.Resource

	OpenAPIEnabled   bool
	OpenAPIBasicAuth *BasicAuth
}

// New builds a Server from every domain service.
func New(
	cfg *config.Config,
	kernel *platform.Kernel,
	auths *auth.Service,
	users *user.Service,
	orgs *org.Service,
	projects *project.Service,
	todos *todo.Service,
	invites *invite.Service,
	todoStore todo.Store,
	posts *blog.Service,
	categories *category.Service,
	tags *tag.Service,
	devices *device.Service,
) *Server {
	s := &Server{
		Cfg:      cfg,
		Kernel:   kernel,
		Auths:    auths,
		Users:    users,
		Orgs:     orgs,
		Projects: projects,
		Todos:    todos,
		Invites:  invites,

		Posts:      posts,
		Categories: categories,
		Tags:       tags,
		Devices:    devices,

		AuthSvc:    NewAuthService(orgs),
		TodoSvc:    NewTodoService(todos, todoStore, projects, orgs),
		BlogSvc:    NewBlogService(posts, categories, tags, projects, orgs),
		ProjectSvc: NewProjectService(orgs, projects),
		DeviceSvc:  NewDeviceService(devices, projects, orgs),
		MemberSvc:  NewMemberService(orgs),
		OrgSvc:     NewOrgService(orgs),
	}
	if cfg != nil {
		s.OpenAPIEnabled = cfg.API.OpenAPI.Enabled
		if cfg.API.OpenAPI.RequireBasicAuth {
			s.OpenAPIBasicAuth = &BasicAuth{
				User:     cfg.API.OpenAPI.BasicAuthUser,
				Password: cfg.API.OpenAPI.BasicAuthPassword,
			}
		}
	}
	return s
}

var (
	_ authv1connect.AuthServiceHandler       = (*AuthService)(nil)
	_ todov1connect.TodoServiceHandler       = (*TodoService)(nil)
	_ blogv1connect.BlogServiceHandler       = (*BlogService)(nil)
	_ projectv1connect.ProjectServiceHandler = (*ProjectService)(nil)
	_ orgv1connect.MemberServiceHandler      = (*MemberService)(nil)
	_ orgv1connect.OrgServiceHandler         = (*OrgService)(nil)
	_ apikeyv1connect.APIKeyServiceHandler   = (*APIKeyService)(nil)
	_ devicev1connect.DeviceServiceHandler   = (*DeviceService)(nil)
	_ messagev1connect.MessageServiceHandler = (*MessageService)(nil)
	_ chatv1connect.ChatServiceHandler       = (*ChatService)(nil)
	_ contactv1connect.ContactServiceHandler = (*ContactService)(nil)
	_ webhookv1connect.WebhookServiceHandler = (*WebhookService)(nil)
)

// Handler mounts the Connect handlers plus OpenAPI endpoints under basePath+"/api".
func (s *Server) Handler(basePath string) http.Handler {
	opts := s.handlerOptions()
	// NOTE: built here, not in New, since s.APIKeys isn't set until after New returns.
	s.APIKeySvc = NewAPIKeyService(s.APIKeys, s.Projects, s.Orgs)
	baseURL := ""
	if s.Cfg != nil {
		baseURL = strings.TrimRight(s.Cfg.HTTP.BaseURL, "/") + s.Cfg.HTTP.BasePath
	}
	var maxMedia int64
	if s.Cfg != nil {
		maxMedia = s.Cfg.WhatsApp.MediaMaxBytes
	}
	slots := s.SendSlots
	if slots == nil {
		slots = message.NewSendSlots(message.DefaultMaxConcurrentSends)
	}
	s.MessageSvc = NewMessageService(s.Messages, s.Chats, s.Devices, s.Projects, s.Orgs, slots, baseURL, s.logger(), maxMedia)
	s.ChatSvc = NewChatService(s.Chats, s.Messages, s.Devices, s.Projects, s.Orgs)
	s.ContactSvc = NewContactService(s.Contacts, s.Devices, s.Projects, s.Orgs)
	s.WebhookSvc = NewWebhookService(s.Webhooks, s.Orgs, s.Projects, s.Devices)

	inner := http.NewServeMux()
	todoPath, todoHandler := todov1connect.NewTodoServiceHandler(s.TodoSvc, opts...)
	inner.Handle(todoPath, todoHandler)
	authPath, authHandler := authv1connect.NewAuthServiceHandler(s.AuthSvc, opts...)
	inner.Handle(authPath, authHandler)
	blogPath, blogHandler := blogv1connect.NewBlogServiceHandler(s.BlogSvc, opts...)
	inner.Handle(blogPath, blogHandler)
	projectPath, projectHandler := projectv1connect.NewProjectServiceHandler(s.ProjectSvc, opts...)
	inner.Handle(projectPath, projectHandler)
	devicePath, deviceHandler := devicev1connect.NewDeviceServiceHandler(s.DeviceSvc, opts...)
	inner.Handle(devicePath, deviceHandler)
	memberPath, memberHandler := orgv1connect.NewMemberServiceHandler(s.MemberSvc, opts...)
	inner.Handle(memberPath, memberHandler)
	orgPath, orgHandler := orgv1connect.NewOrgServiceHandler(s.OrgSvc, opts...)
	inner.Handle(orgPath, orgHandler)
	apikeyPath, apikeyHandler := apikeyv1connect.NewAPIKeyServiceHandler(s.APIKeySvc, opts...)
	inner.Handle(apikeyPath, apikeyHandler)
	messagePath, messageHandler := messagev1connect.NewMessageServiceHandler(s.MessageSvc, opts...)
	inner.Handle(messagePath, messageHandler)
	chatPath, chatHandler := chatv1connect.NewChatServiceHandler(s.ChatSvc, opts...)
	inner.Handle(chatPath, chatHandler)
	contactPath, contactHandler := contactv1connect.NewContactServiceHandler(s.ContactSvc, opts...)
	inner.Handle(contactPath, contactHandler)
	webhookPath, webhookHandler := webhookv1connect.NewWebhookServiceHandler(s.WebhookSvc, opts...)
	inner.Handle(webhookPath, webhookHandler)

	if s.OpenAPIEnabled {
		yamlBody, jsonBody := openAPI()
		if len(yamlBody) > 0 {
			guard := openAPIGuard(s.OpenAPIBasicAuth)
			inner.Handle("/openapi.yaml", s.recoverHTTP(guard(openAPIHandler(yamlBody, "application/yaml"))))
			inner.Handle("/openapi.json", s.recoverHTTP(guard(openAPIHandler(jsonBody, "application/json"))))
			inner.Handle("/docs", s.recoverHTTP(guard(docsHandler(basePath+"/api/openapi.yaml"))))
		}
	}

	mount := basePath + "/api"
	outer := http.NewServeMux()
	outer.Handle(mount+"/", http.StripPrefix(mount, inner))
	return outer
}

// MountedProcedures returns every Connect procedure path the handler serves.
func (s *Server) MountedProcedures() []string {
	return slices.Concat(
		serviceProcedures(todov1.File_todo_v1_todo_proto, "TodoService"),
		serviceProcedures(authv1.File_auth_v1_auth_proto, "AuthService"),
		serviceProcedures(blogv1.File_blog_v1_blog_proto, "BlogService"),
		serviceProcedures(projectv1.File_project_v1_project_proto, "ProjectService"),
		serviceProcedures(devicev1.File_device_v1_device_proto, "DeviceService"),
		serviceProcedures(orgv1.File_org_v1_org_proto, "MemberService"),
		serviceProcedures(orgv1.File_org_v1_org_proto, "OrgService"),
		serviceProcedures(apikeyv1.File_apikey_v1_apikey_proto, "APIKeyService"),
		serviceProcedures(messagev1.File_message_v1_message_proto, "MessageService"),
		serviceProcedures(chatv1.File_chat_v1_chat_proto, "ChatService"),
		serviceProcedures(contactv1.File_contact_v1_contact_proto, "ContactService"),
		serviceProcedures(webhookv1.File_webhook_v1_webhook_proto, "WebhookService"),
	)
}

func serviceProcedures(file protoreflect.FileDescriptor, name string) []string {
	svc := file.Services().ByName(protoreflect.Name(name))
	methods := svc.Methods()
	procedures := make([]string, methods.Len())
	for i := range methods.Len() {
		procedures[i] = fmt.Sprintf("/%s/%s", svc.FullName(), methods.Get(i).Name())
	}
	return procedures
}

func (s *Server) handlerOptions() []connect.HandlerOption {
	ics := []connect.Interceptor{
		interceptor.RequestID(),
	}
	if otel, err := interceptor.OTel(nil, nil); err == nil && otel != nil {
		ics = append(ics, otel)
	}
	ics = append(ics,
		interceptor.Wrap(s.unexpected()),
		translateAuthnErrors(s.Resource),
		authn.Interceptor(s.Authn, ScopeTable()),
		interceptor.Tenant(),
	)
	return []connect.HandlerOption{
		connect.WithRecover(s.recoverPanic),
		connect.WithInterceptors(ics...),
		connect.WithReadMaxBytes(int(s.RPCMaxBytes())), //nolint:gosec // G115: the limit is far below MaxInt on every supported platform.
	}
}

// NOTE: mediaMaxBytes as base64 plus 1 MiB of envelope; 8 MiB without a config.
func (s *Server) RPCMaxBytes() int64 {
	if s.Cfg == nil || s.Cfg.WhatsApp.MediaMaxBytes <= 0 {
		return 8 << 20
	}
	return s.Cfg.WhatsApp.MediaMaxBytes*4/3 + 1<<20
}

func (s *Server) logger() *slog.Logger {
	if s.Kernel == nil || s.Kernel.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.Kernel.Log
}

func (s *Server) recoverPanic(ctx context.Context, _ connect.Spec, _ http.Header, p any) error {
	return interceptor.Translate(ctx, fmt.Errorf("panic: %v", p), s.unexpected())
}

func (s *Server) recoverHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			err := fmt.Errorf("panic: %v", p)
			if unexpected := s.unexpected(); unexpected != nil {
				_ = unexpected(r.Context(), "api: unexpected", err)
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) unexpected() apperror.UnexpectedFunc {
	if s.Kernel == nil || s.Kernel.Reporter == nil {
		return nil
	}
	return s.Kernel.Reporter.Unexpected
}
