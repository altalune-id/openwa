package templates

import (
	"github.com/a-h/templ"

	"altalune.id/openwa/internal/web"
)

func canCreateProject(d web.LayoutData) bool { return d.ActiveOrg != nil && d.ActiveOrg.CanManage }

func projectCreateBlocked(d web.LayoutData) string {
	if d.ActiveOrg == nil {
		return ""
	}
	return d.ActiveOrg.ProjectCreateBlocked
}

func canLinkNewProject(d web.LayoutData) bool {
	return canCreateProject(d) && projectCreateBlocked(d) == ""
}

func newProjectAction(d web.LayoutData, label string) templ.Component {
	if !canCreateProject(d) {
		return createProjectManagersOnly(d)
	}
	if reason := projectCreateBlocked(d); reason != "" {
		return limitBlockedButton("project-create-blocked", label, reason)
	}
	return AppButton(ButtonProps{Kind: ButtonPrimary, Icon: "plus", Label: label, Href: d.OrgPath("/projects/new")})
}

func newProjectCTA(d web.LayoutData) *ButtonProps {
	if !canLinkNewProject(d) {
		return nil
	}
	return &ButtonProps{Kind: ButtonPrimary, Label: d.Tr("projects.create_first"), Href: d.OrgPath("/projects/new")}
}
