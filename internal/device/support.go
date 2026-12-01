package device

import (
	"context"

	"altalune.id/openwa/internal/platform/tenant"
)

// SECURITY: during a support visit a device keeps its name and connection state; its number, push name and rules, which name contacts, never reach staff.
func redactedDevice(ctx context.Context, d *Device) *Device {
	if d == nil || !tenant.SupportVisit(ctx) {
		return d
	}
	cp := *d
	cp.Rules = Rules{}
	return &cp
}

func redactedView(ctx context.Context, v DeviceView) DeviceView {
	if !tenant.SupportVisit(ctx) {
		return v
	}
	v.Device = redactedDevice(ctx, v.Device)
	v.Status.Phone, v.Status.PushName = "", ""
	return v
}
