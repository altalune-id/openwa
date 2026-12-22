package controlplane_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	messagev1 "altalune.id/openwa/gen/go/message/v1"
	"altalune.id/openwa/gen/go/message/v1/messagev1connect"
	"altalune.id/openwa/internal/message"
	"altalune.id/openwa/internal/testutil/fakes"
)

func (h *msgHarness) seedMedia(t *testing.T, dev int, size int64, body []byte) string {
	t.Helper()
	m := message.NewInbound(
		message.Ref{DeviceID: h.devices[dev].ID, OrgID: h.tc.OrgID, ProjectID: h.tc.ProjectID},
		uuid.New(), fakes.MessagePublicID(),
		message.InboundInput{
			WAID: uuid.NewString(), ChatJID: "628111@s.whatsapp.net", SenderJID: "628111@s.whatsapp.net",
			Timestamp: time.Now().UTC(), Type: "image",
			Media: &message.InboundMedia{Mime: "image/png", Size: size, Filename: "pic.png", Keys: message.MediaKeys{DirectPath: "/d/x"}},
		},
	)
	h.store.Seed(m)
	h.media.FetchBody = body
	return m.PublicID
}

func mediaClient(h *msgHarness) messagev1connect.MessageServiceClient {
	return messagev1connect.NewMessageServiceClient(http.DefaultClient, h.server.URL+"/api")
}

func TestMessageService_GetMediaReturnsBytes(t *testing.T) {
	h := buildMsgHarnessCap(t, nil, nil, 1024, "a-01")
	id := h.seedMedia(t, 0, 5, []byte("hello"))
	resp, err := mediaClient(h).GetMedia(context.Background(), bearer(&messagev1.GetMediaRequest{DeviceId: h.devices[0].PublicID, MessageId: id}))
	require.NoError(t, err)
	require.Equal(t, []byte("hello"), resp.Msg.GetData())
	require.Equal(t, "image/png", resp.Msg.GetMime())
	require.NotEmpty(t, resp.Msg.GetFilename())
	require.Equal(t, "no-store", resp.Header().Get("Cache-Control"))
}

// SECURITY: a message of another device reads as absent, and no file is opened.
func TestMessageService_GetMediaRefusesOtherDevice(t *testing.T) {
	h := buildMsgHarnessCap(t, nil, nil, 1024, "a-01", "b-01")
	id := h.seedMedia(t, 0, 5, []byte("hello"))
	_, err := mediaClient(h).GetMedia(context.Background(), bearer(&messagev1.GetMediaRequest{DeviceId: h.devices[1].PublicID, MessageId: id}))
	require.Equal(t, connect.CodeNotFound, connectCode(err), "err: %v", err)
	require.Equal(t, "MSG001", appErrorDetail(t, err).GetCode())
	require.Zero(t, h.media.Fetches)
}

func TestMessageService_GetMediaTooLarge(t *testing.T) {
	h := buildMsgHarnessCap(t, nil, nil, 1024, "a-01")
	id := h.seedMedia(t, 0, 2<<20, []byte("x"))
	_, err := mediaClient(h).GetMedia(context.Background(), bearer(&messagev1.GetMediaRequest{DeviceId: h.devices[0].PublicID, MessageId: id}))
	require.Equal(t, connect.CodeInvalidArgument, connectCode(err), "err: %v", err)
	require.Equal(t, "MSG004", appErrorDetail(t, err).GetCode())
}

func TestMessageService_GetMediaReadIsCapped(t *testing.T) {
	h := buildMsgHarnessCap(t, nil, nil, 10, "a-01")
	id := h.seedMedia(t, 0, 5, []byte("12345678901"))
	resp, err := mediaClient(h).GetMedia(context.Background(), bearer(&messagev1.GetMediaRequest{DeviceId: h.devices[0].PublicID, MessageId: id}))
	require.Equal(t, connect.CodeInvalidArgument, connectCode(err), "err: %v", err)
	require.Nil(t, resp)
	require.Equal(t, "MSG004", appErrorDetail(t, err).GetCode())
}

func TestMessageService_GetMediaNeedsDevice(t *testing.T) {
	h := buildMsgHarnessCap(t, nil, nil, 1024, "a-01")
	id := h.seedMedia(t, 0, 5, []byte("hello"))
	_, err := mediaClient(h).GetMedia(context.Background(), bearer(&messagev1.GetMediaRequest{MessageId: id}))
	require.Equal(t, connect.CodeInvalidArgument, connectCode(err), "err: %v", err)
	require.Equal(t, "MSG002", appErrorDetail(t, err).GetCode())
}
