package controlplane

import (
	"context"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	webhookv1 "altalune.id/openwa/gen/go/webhook/v1"
	"altalune.id/openwa/internal/device"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/events"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/webhook"
)

const defaultDeliveriesListed = 20

// WebhookService implements webhook.v1.WebhookService.
type WebhookService struct {
	webhooks *webhook.Service
	orgs     *org.Service
	projects *project.Service
	devices  *device.Service
}

// NewWebhookService binds the handler to its collaborators.
func NewWebhookService(webhooks *webhook.Service, orgs *org.Service, projects *project.Service, devices *device.Service) *WebhookService {
	return &WebhookService{webhooks: webhooks, orgs: orgs, projects: projects, devices: devices}
}

func (s *WebhookService) read(ctx context.Context, projectID string) (context.Context, error) {
	return scopeToActiveProject(ctx, s.orgs, s.projects, projectID)
}

// SECURITY: a write needs an org owner or admin, so a key (UserID nil) is always refused.
func (s *WebhookService) write(ctx context.Context, projectID string) (context.Context, session.Principal, error) {
	tctx, err := s.read(ctx, projectID)
	if err != nil {
		return nil, session.Principal{}, err
	}
	p, err := principal(ctx)
	if err != nil {
		return nil, session.Principal{}, err
	}
	tc, err := tenant.From(tctx)
	if err != nil {
		return nil, session.Principal{}, err
	}
	if err := s.orgs.RequireManager(tctx, tc.OrgID, p.UserID); err != nil {
		return nil, session.Principal{}, err
	}
	return tctx, p, nil
}

// ListWebhooks returns the project's endpoints.
func (s *WebhookService) ListWebhooks(ctx context.Context, req *connect.Request[webhookv1.ListWebhooksRequest]) (*connect.Response[webhookv1.ListWebhooksResponse], error) {
	tctx, err := s.read(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	list, err := s.webhooks.List(tctx)
	if err != nil {
		return nil, err
	}
	out, err := s.endpointsToProto(tctx, list)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&webhookv1.ListWebhooksResponse{Webhooks: out}), nil
}

// GetWebhook returns one endpoint of the project.
func (s *WebhookService) GetWebhook(ctx context.Context, req *connect.Request[webhookv1.GetWebhookRequest]) (*connect.Response[webhookv1.GetWebhookResponse], error) {
	tctx, err := s.read(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	e, err := s.webhooks.ByID(tctx, id)
	if err != nil {
		return nil, err
	}
	w, err := s.endpointToProto(tctx, e)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&webhookv1.GetWebhookResponse{Webhook: w}), nil
}

// CreateWebhook registers an endpoint and returns its signing secret once.
func (s *WebhookService) CreateWebhook(ctx context.Context, req *connect.Request[webhookv1.CreateWebhookRequest]) (*connect.Response[webhookv1.CreateWebhookResponse], error) {
	tctx, p, err := s.write(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	// SECURITY: a token caller never creates a project-wide endpoint, which would receive every number's events.
	if p.Source == session.SourceToken && strings.TrimSpace(req.Msg.GetDeviceId()) == "" {
		return nil, &webhook.TokenDeviceRequiredError{}
	}
	e, secret, err := s.webhooks.Create(tctx, req.Msg.GetUrl(), req.Msg.GetDescription(), eventTypes(req.Msg.GetEventTypes()), req.Msg.GetDeviceId())
	if err != nil {
		return nil, err
	}
	w, err := s.endpointToProto(tctx, e)
	if err != nil {
		return nil, err
	}
	resp := connect.NewResponse(&webhookv1.CreateWebhookResponse{Webhook: w, Secret: secret})
	resp.Header().Set("Cache-Control", "no-store")
	return resp, nil
}

// UpdateWebhook replaces an endpoint's editable fields; its number never changes.
func (s *WebhookService) UpdateWebhook(ctx context.Context, req *connect.Request[webhookv1.UpdateWebhookRequest]) (*connect.Response[webhookv1.UpdateWebhookResponse], error) {
	tctx, _, err := s.write(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	e, err := s.webhooks.Update(tctx, id, req.Msg.GetUrl(), req.Msg.GetDescription(), eventTypes(req.Msg.GetEventTypes()), req.Msg.GetActive())
	if err != nil {
		return nil, err
	}
	w, err := s.endpointToProto(tctx, e)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&webhookv1.UpdateWebhookResponse{Webhook: w}), nil
}

// DeleteWebhook removes an endpoint.
func (s *WebhookService) DeleteWebhook(ctx context.Context, req *connect.Request[webhookv1.DeleteWebhookRequest]) (*connect.Response[webhookv1.DeleteWebhookResponse], error) {
	tctx, _, err := s.write(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	if err := s.webhooks.Delete(tctx, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&webhookv1.DeleteWebhookResponse{}), nil
}

// RotateWebhookSecret issues a new primary secret, keeps the old one as secondary, and returns the new one once.
func (s *WebhookService) RotateWebhookSecret(ctx context.Context, req *connect.Request[webhookv1.RotateWebhookSecretRequest]) (*connect.Response[webhookv1.RotateWebhookSecretResponse], error) {
	tctx, _, err := s.write(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	secret, err := s.webhooks.Rotate(tctx, id)
	if err != nil {
		return nil, err
	}
	e, err := s.webhooks.ByID(tctx, id)
	if err != nil {
		return nil, err
	}
	w, err := s.endpointToProto(tctx, e)
	if err != nil {
		return nil, err
	}
	resp := connect.NewResponse(&webhookv1.RotateWebhookSecretResponse{Webhook: w, Secret: secret})
	resp.Header().Set("Cache-Control", "no-store")
	return resp, nil
}

// TestWebhook queues one ping to the endpoint.
func (s *WebhookService) TestWebhook(ctx context.Context, req *connect.Request[webhookv1.TestWebhookRequest]) (*connect.Response[webhookv1.TestWebhookResponse], error) {
	tctx, _, err := s.write(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	if err := s.webhooks.SendTest(tctx, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&webhookv1.TestWebhookResponse{}), nil
}

// ListWebhookDeliveries returns an endpoint's newest deliveries.
func (s *WebhookService) ListWebhookDeliveries(ctx context.Context, req *connect.Request[webhookv1.ListWebhookDeliveriesRequest]) (*connect.Response[webhookv1.ListWebhookDeliveriesResponse], error) {
	tctx, err := s.read(ctx, req.Msg.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := parseUUID("id", req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	limit := req.Msg.GetLimit()
	if limit == 0 {
		limit = defaultDeliveriesListed
	}
	if limit < 1 || limit > webhook.MaxDeliveriesListed {
		return nil, &webhook.InvalidDeliveryLimitError{Limit: limit}
	}
	list, err := s.webhooks.Deliveries(tctx, id, int(limit))
	if err != nil {
		return nil, err
	}
	out := make([]*webhookv1.WebhookDelivery, 0, len(list))
	for _, d := range list {
		out = append(out, deliveryToProto(d))
	}
	return connect.NewResponse(&webhookv1.ListWebhookDeliveriesResponse{Deliveries: out}), nil
}

func eventTypes(raw []string) []events.Type {
	out := make([]events.Type, len(raw))
	for i, t := range raw {
		out[i] = events.Type(t)
	}
	return out
}

func (s *WebhookService) endpointToProto(ctx context.Context, e *webhook.Endpoint) (*webhookv1.Webhook, error) {
	out, err := s.endpointsToProto(ctx, []*webhook.Endpoint{e})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

// NOTE: one device batch read per response, never one per endpoint.
func (s *WebhookService) endpointsToProto(ctx context.Context, list []*webhook.Endpoint) ([]*webhookv1.Webhook, error) {
	var ids []uuid.UUID
	for _, e := range list {
		if e.DeviceID != nil {
			ids = append(ids, *e.DeviceID)
		}
	}
	pub := map[uuid.UUID]string{}
	if len(ids) > 0 {
		var err error
		if pub, err = s.devices.PublicIDs(ctx, ids); err != nil {
			return nil, err
		}
	}
	out := make([]*webhookv1.Webhook, 0, len(list))
	for _, e := range list {
		devicePub := ""
		if e.DeviceID != nil {
			devicePub = pub[*e.DeviceID]
		}
		out = append(out, webhookToProto(e, devicePub))
	}
	return out, nil
}

func webhookToProto(e *webhook.Endpoint, devicePub string) *webhookv1.Webhook {
	types := make([]string, len(e.EventTypes))
	for i, t := range e.EventTypes {
		types[i] = string(t)
	}
	return &webhookv1.Webhook{
		Id:                  e.ID.String(),
		ProjectId:           e.ProjectID.String(),
		DeviceId:            devicePub,
		Url:                 e.URL,
		Description:         e.Description,
		EventTypes:          types,
		Active:              e.Active,
		SecretHint:          e.Secrets.PrimaryHint,
		SecondarySecretHint: e.Secrets.SecondaryHint,
		CreatedAt:           timestamppb.New(e.CreatedAt),
		UpdatedAt:           timestamppb.New(e.UpdatedAt),
	}
}

func deliveryToProto(d webhook.Delivery) *webhookv1.WebhookDelivery {
	return &webhookv1.WebhookDelivery{
		Id:            d.ID.String(),
		EventId:       d.EventID.String(),
		EventType:     string(d.EventType),
		Status:        string(d.Status),
		Attempt:       int32(d.Attempt), //nolint:gosec // bounded by outbox.MaxAttempts.
		LastError:     d.LastError,
		CreatedAt:     timestamppb.New(d.CreatedAt),
		NextAttemptAt: timestamppb.New(d.NextAttemptAt),
	}
}
