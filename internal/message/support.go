package message

import (
	"context"

	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit a message keeps only its shape and status; its text, media details, location, sender and raw payload never reach staff.
func redacted(ctx context.Context, ms ...*Message) []*Message {
	if !tenant.SupportVisit(ctx) {
		return ms
	}
	out := make([]*Message, 0, len(ms))
	for _, m := range ms {
		if m == nil {
			out = append(out, nil)
			continue
		}
		cp := *m
		cp.Body, cp.SenderJID, cp.SenderLID, cp.SenderPhone, cp.SenderName, cp.Error = "", "", "", "", "", ""
		cp.Mentions, cp.Raw, cp.Location = nil, nil, nil
		if m.Media != nil {
			media := Media{Mime: m.Media.Mime, Size: m.Media.Size, Storage: m.Media.Storage, Voice: m.Media.Voice}
			cp.Media = &media
		}
		out = append(out, &cp)
	}
	return out
}
