package boot

import (
	"net/http"
	"strings"
	"time"

	"altalune.id/openwa/gen/go/chat/v1/chatv1connect"
	"altalune.id/openwa/gen/go/device/v1/devicev1connect"
	"altalune.id/openwa/gen/go/message/v1/messagev1connect"
)

const (
	requestDeadline = 10 * time.Second
	// NOTE: matches the server's WriteTimeout; past it no response can be written anyway.
	longRequestDeadline = 30 * time.Second
)

// NOTE: a send may fetch its media URL (up to 30 s), a link waits for WhatsApp's first code (up to 35 s), group join, info and leave wait on WhatsApp, and media streams a stored file; send slots bound how many sends wait at once.
func dataBudget(r *http.Request) time.Duration {
	p := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.Contains(p, "/devices/") &&
		(strings.HasSuffix(p, "/messages") || strings.HasSuffix(p, "/links") || strings.HasSuffix(p, "/groups")),
		r.Method == http.MethodGet && strings.Contains(p, "/messages/") && strings.HasSuffix(p, "/media"),
		r.Method == http.MethodGet && strings.Contains(p, "/chats/") && strings.HasSuffix(p, "/group"),
		r.Method == http.MethodPost && strings.Contains(p, "/chats/") && strings.HasSuffix(p, "/leave"):
		return longRequestDeadline
	}
	return requestDeadline
}

func controlBudget(r *http.Request) time.Duration {
	for _, procedure := range []string{
		messagev1connect.MessageServiceSendProcedure,
		devicev1connect.DeviceServiceStartLinkProcedure,
		devicev1connect.DeviceServiceLinkWithPhoneProcedure,
		chatv1connect.ChatServiceJoinGroupProcedure,
		chatv1connect.ChatServiceGroupInfoProcedure,
		chatv1connect.ChatServiceLeaveGroupProcedure,
	} {
		if strings.HasSuffix(r.URL.Path, procedure) {
			return longRequestDeadline
		}
	}
	return requestDeadline
}

// NOTE: one MCP endpoint carries message_send and device_pair, and the tool name sits in a body read only after authentication.
func mcpBudget(*http.Request) time.Duration { return longRequestDeadline }
