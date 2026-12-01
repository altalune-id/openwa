package project_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/limits"
	"altalune.id/openwa/internal/platform/config"
	"altalune.id/openwa/internal/platform/tenant"
	"altalune.id/openwa/internal/project"
	"altalune.id/openwa/internal/testutil/fakes"
)

func TestProjectCreate_RefusedAtOrgLimit(t *testing.T) {
	store, lim := fakes.NewProject(), fakes.NewLimits()
	svc := project.NewService(store, discardLog(), failOnUnexpected(t), fakes.UnitOfWork, project.WithLimits(limits.NewService(lim, config.ModeCloud)))
	orgID := uuid.New()
	lim.SetOrgName(orgID, "Acme")
	ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID, UserID: uuid.New()})

	for range 3 {
		if _, err := svc.Create(ctx, orgID, "", "Project"); err != nil {
			t.Fatalf("Create under the limit: %v", err)
		}
	}
	_, err := svc.Create(ctx, orgID, "", "Fourth")
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok || re.Key != limits.OrgProjects || re.Name != "Acme" {
		t.Fatalf("err = %v, want org.projects reached naming Acme", err)
	}
	if got := lim.Locked[len(lim.Locked)-1]; len(got) != 1 || got[0] != (limits.Subject{Kind: limits.SubjectOrg, ID: orgID}) {
		t.Fatalf("locked %v, want the org row", got)
	}
}
