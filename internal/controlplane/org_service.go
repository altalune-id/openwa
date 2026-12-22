package controlplane

import (
	"context"
	"slices"
	"strings"

	"connectrpc.com/connect"

	orgv1 "altalune.id/openwa/gen/go/org/v1"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/tenant"
)

// OrgService implements org.v1.OrgService.
type OrgService struct{ orgs *org.Service }

// NewOrgService binds the handler to its collaborators.
func NewOrgService(orgs *org.Service) *OrgService {
	return &OrgService{orgs: orgs}
}

// ListOrgs returns the orgs the principal reaches: a key its own org, a person every membership.
func (s *OrgService) ListOrgs(ctx context.Context, _ *connect.Request[orgv1.ListOrgsRequest]) (*connect.Response[orgv1.ListOrgsResponse], error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	list, err := targetOrgs(ctx, s.orgs, p)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(list, func(a, b *org.Org) int { return strings.Compare(a.Slug, b.Slug) })
	resp := &orgv1.ListOrgsResponse{Orgs: make([]*orgv1.Org, 0, len(list))}
	for _, o := range list {
		manager, err := s.orgs.IsManager(tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: p.UserID}), o.ID, p.UserID)
		if err != nil {
			return nil, err
		}
		resp.Orgs = append(resp.Orgs, &orgv1.Org{Id: o.ID.String(), Slug: o.Slug, Name: o.Name, Manager: manager})
	}
	return connect.NewResponse(resp), nil
}
