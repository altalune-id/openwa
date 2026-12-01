package controlplane

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/openwa/gen/go/apperror/v1"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/org"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
)

// SECURITY: a key principal carries UserID == uuid.Nil, so it is admitted on ActiveOrgID instead.
func principal(ctx context.Context) (session.Principal, error) {
	p := session.PrincipalFrom(ctx)
	usable := p.UserID != uuid.Nil
	if p.Source == session.SourceAPIKey {
		usable = p.ActiveOrgID != uuid.Nil
	}
	if !usable {
		return session.Principal{}, apperror.New(
			apperror.CodeUnauthenticated,
			"No principal in context",
			codes.Unauthenticated,
			&apperrorv1.ErrorDetail{Code: apperror.CodeUnauthenticated},
		)
	}
	return p, nil
}

type orgLister interface {
	List(ctx context.Context, userID uuid.UUID) ([]*org.Org, error)
	ByID(ctx context.Context, id uuid.UUID) (*org.Org, error)
}

// SECURITY: the one place a handler turns a caller-supplied project id into a tenant scope; reach is decided by session.Principal alone, and a person's project outside the active org is found only through their memberships.
func scopeToProject(ctx context.Context, orgs orgLister, projects *project.Service, projectIDRaw string) (context.Context, *project.Project, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, nil, err
	}
	pid, err := parseUUID("project_id", projectIDRaw)
	if err != nil {
		return nil, nil, err
	}
	var proj *project.Project
	p, err = searchOrgs(ctx, orgs, p, func(orgID uuid.UUID) (bool, error) {
		proj, err = projectInOrg(ctx, projects, p, orgID, pid)
		if project.IsNotFoundError(err) {
			return false, nil
		}
		return err == nil, err
	})
	if err != nil {
		return nil, nil, err
	}
	if proj == nil {
		return nil, nil, &project.NotFoundError{ID: pid.String()}
	}
	if !p.ReachesWholeProject(proj.OrgID, proj.ID) {
		return nil, nil, forbiddenErr("project is outside this credential's reach", "project_id", pid.String())
	}
	tctx, err := bindTo(ctx, p, proj.OrgID, proj.ID)
	if err != nil {
		return nil, nil, err
	}
	return tctx, proj, nil
}

// SECURITY: a row from any org but orgID reads as absent, whatever the store's own filter does.
func projectInOrg(ctx context.Context, projects *project.Service, p session.Principal, orgID, pid uuid.UUID) (*project.Project, error) {
	if orgID == uuid.Nil {
		return nil, &project.NotFoundError{ID: pid.String()}
	}
	proj, err := projects.ByID(tenant.Into(ctx, tenant.Context{OrgID: orgID, UserID: p.UserID}), pid)
	if err != nil {
		return nil, err
	}
	if proj.OrgID != orgID {
		return nil, &project.NotFoundError{ID: pid.String()}
	}
	return proj, nil
}

// SECURITY: a key searches only its own org; a person searches the active org, then each other org they belong to, and is pinned to the org where find succeeds.
func searchOrgs(ctx context.Context, orgs orgLister, p session.Principal, find func(orgID uuid.UUID) (bool, error)) (session.Principal, error) {
	if p.ActiveOrgID != uuid.Nil {
		found, err := find(p.ActiveOrgID)
		if found || err != nil || p.Source == session.SourceAPIKey {
			return p, err
		}
	}
	if p.Source == session.SourceAPIKey {
		return p, nil
	}
	memberships, err := orgs.List(ctx, p.UserID)
	if err != nil {
		return p, err
	}
	for _, o := range memberships {
		if o.ID == p.ActiveOrgID {
			continue
		}
		found, err := find(o.ID)
		if err != nil {
			return p, err
		}
		if found {
			p.ActiveOrgID = o.ID
			return p, nil
		}
	}
	return p, nil
}

// SECURITY: resolves the org a list read is scoped to: a key keeps its own org, a person names one of their memberships or has exactly one.
func scopeToOrg(ctx context.Context, orgs orgLister, orgQuery string) (context.Context, session.Principal, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, session.Principal{}, err
	}
	q := strings.TrimSpace(orgQuery)
	if q == "" && (p.ActiveOrgID != uuid.Nil || p.Source == session.SourceAPIKey) {
		return tenant.Into(ctx, tenant.Context{OrgID: p.ActiveOrgID, UserID: p.UserID}), p, nil
	}
	candidates, err := targetOrgs(ctx, orgs, p)
	if err != nil {
		return nil, session.Principal{}, err
	}
	o, err := pickListOrg(candidates, q)
	if err != nil {
		return nil, session.Principal{}, err
	}
	if err := ratelimit.ChargeOrg(ctx, o.ID); err != nil {
		return nil, session.Principal{}, err
	}
	p.ActiveOrgID = o.ID
	return tenant.Into(ctx, tenant.Context{OrgID: o.ID, UserID: p.UserID}), p, nil
}

// SECURITY: a key sees only its own org, whatever orgs its creator belongs to.
func targetOrgs(ctx context.Context, orgs orgLister, p session.Principal) ([]*org.Org, error) {
	if p.Source != session.SourceAPIKey {
		return orgs.List(ctx, p.UserID)
	}
	o, err := orgs.ByID(tenant.Into(ctx, tenant.Context{OrgID: p.ActiveOrgID}), p.ActiveOrgID)
	if err != nil {
		return nil, err
	}
	return []*org.Org{o}, nil
}

func pickListOrg(candidates []*org.Org, q string) (*org.Org, error) {
	if q != "" {
		var byName []*org.Org
		for _, o := range candidates {
			if o.ID.String() == q || strings.EqualFold(o.Slug, q) {
				return o, nil
			}
			if strings.EqualFold(o.Name, q) {
				byName = append(byName, o)
			}
		}
		switch len(byName) {
		case 0:
			return nil, &org.NotFoundError{Slug: q}
		case 1:
			return byName[0], nil
		default:
			return nil, &OrgChoiceRequiredError{Orgs: orgSlugs(byName)}
		}
	}
	switch len(candidates) {
	case 0:
		return nil, &org.NotFoundError{}
	case 1:
		return candidates[0], nil
	default:
		return nil, &OrgChoiceRequiredError{Orgs: orgSlugs(candidates)}
	}
}

func orgSlugs(orgs []*org.Org) []string {
	out := make([]string, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, o.Slug)
	}
	slices.Sort(out)
	return out
}

// NOTE: an omitted project id falls back to the principal's active project and still passes scopeToProject.
func scopeToActiveProject(ctx context.Context, orgs orgLister, projects *project.Service, projectIDRaw string) (context.Context, error) {
	if strings.TrimSpace(projectIDRaw) != "" {
		tctx, _, err := scopeToProject(ctx, orgs, projects, projectIDRaw)
		return tctx, err
	}
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if p.ActiveProjectID == uuid.Nil {
		return nil, &ProjectUnresolvedError{}
	}
	tctx, _, err := scopeToProject(ctx, orgs, projects, p.ActiveProjectID.String())
	return tctx, err
}

// SECURITY: binds ctx to a loaded row's project only when the principal reaches that row; deny is the row's own out-of-reach answer, so each entity keeps its absent-or-forbidden contract.
func scopeToResource(ctx context.Context, p session.Principal, orgID, projectID, resourceID uuid.UUID, deny func() error) (context.Context, error) {
	if !p.ReachesResource(orgID, projectID, resourceID) {
		return nil, deny()
	}
	return bindTo(ctx, p, orgID, projectID)
}

// SECURITY: charges the bound org's bucket for a person who had no active org when authenticated.
func bindTo(ctx context.Context, p session.Principal, orgID, projectID uuid.UUID) (context.Context, error) {
	if err := ratelimit.ChargeOrg(ctx, orgID); err != nil {
		return nil, err
	}
	return tenant.Into(ctx, tenant.Context{OrgID: orgID, ProjectID: projectID, UserID: p.UserID}), nil
}
