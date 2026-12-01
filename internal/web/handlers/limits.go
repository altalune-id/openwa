package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"altalune.id/openwa/internal/i18n"
	"altalune.id/openwa/internal/limits"
)

func limitMessage(ctx context.Context, err error) (string, bool) {
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok {
		return "", false
	}
	return re.Localized(i18n.From(ctx).String()), true
}

// NOTE: a limit of one hides every new-organization control instead of explaining it.
func (d Deps) orgCreateLimit(r *http.Request, userID uuid.UUID) (blocked string, hidden bool) { //nolint:nonamedreturns // message and flag differ in role
	err := d.Orgs.CreateAllowed(r.Context(), userID)
	if err == nil {
		return "", false
	}
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok {
		d.LogErr("layout: org create allowed", err)
		return "", false
	}
	if re.Max <= 1 {
		return "", true
	}
	msg, _ := limitMessage(r.Context(), err)
	return msg, false
}
