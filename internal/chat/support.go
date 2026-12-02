package chat

import (
	"context"

	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit a chat keeps only its counts and times; its name, number and preview never reach staff.
func redacted(ctx context.Context, cs ...*Chat) []*Chat {
	if !tenant.SupportVisit(ctx) {
		return cs
	}
	out := make([]*Chat, 0, len(cs))
	for _, c := range cs {
		if c == nil {
			out = append(out, nil)
			continue
		}
		cp := *c
		cp.Name, cp.JID, cp.LID, cp.LastMessagePreview = "", "", "", ""
		out = append(out, &cp)
	}
	return out
}

func redactedGroup(ctx context.Context, g GroupInfo) GroupInfo {
	if !tenant.SupportVisit(ctx) {
		return g
	}
	return GroupInfo{Participants: g.Participants, Announce: g.Announce, Locked: g.Locked}
}
