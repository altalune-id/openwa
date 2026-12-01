package webhook

import (
	"context"
	"net/url"

	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: an endpoint URL can carry a credential in its userinfo, path or query, so a support visit sees its host only.
func redacted(ctx context.Context, es ...*Endpoint) []*Endpoint {
	if !tenant.SupportVisit(ctx) {
		return es
	}
	out := make([]*Endpoint, 0, len(es))
	for _, e := range es {
		if e == nil {
			out = append(out, nil)
			continue
		}
		cp := *e
		cp.URL = ""
		if u, err := url.Parse(e.URL); err == nil {
			cp.URL = u.Host
		}
		out = append(out, &cp)
	}
	return out
}
