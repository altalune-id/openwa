package contact

import (
	"context"

	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit a contact keeps only its device and time; every name and number is withheld from staff.
func redacted(ctx context.Context, cs ...*Contact) []*Contact {
	if !tenant.SupportVisit(ctx) {
		return cs
	}
	out := make([]*Contact, 0, len(cs))
	for _, c := range cs {
		if c == nil {
			out = append(out, nil)
			continue
		}
		cp := *c
		cp.JID, cp.LID, cp.Phone, cp.Name, cp.PushName, cp.BusinessName = "", "", "", "", "", ""
		out = append(out, &cp)
	}
	return out
}
