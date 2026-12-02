package controlplane

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	blogv1 "altalune.id/openwa/gen/go/blog/v1"
	blogv1connect "altalune.id/openwa/gen/go/blog/v1/blogv1connect"
	"altalune.id/openwa/internal/apperror"
	"altalune.id/openwa/internal/platform"
	"altalune.id/openwa/internal/platform/authn"
	"altalune.id/openwa/internal/platform/ratelimit"
	"altalune.id/openwa/internal/platform/session"
	"altalune.id/openwa/internal/platform/tokens"
	"altalune.id/openwa/internal/user"
)

type suspendedAuthenticator struct{}

func (suspendedAuthenticator) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, &authn.RefusedError{Cause: &user.SuspendedError{Contact: "help@example.com"}}
}

func TestServer_HandlerOptions_RefusedHolderGetsTheReason(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	resource, err := tokens.NewResource("https://app.example.com/api")
	if err != nil {
		t.Fatal(err)
	}
	const procedure = blogv1connect.BlogServiceDeletePostProcedure
	s := &Server{
		Kernel:   &platform.Kernel{Log: log, Reporter: apperror.NewReporter(log, false)},
		Authn:    authn.Chain{suspendedAuthenticator{}},
		Resource: &resource,
	}
	mux := http.NewServeMux()
	mux.Handle(procedure, connect.NewUnaryHandlerSimple(procedure,
		func(context.Context, *blogv1.DeletePostRequest) (*blogv1.DeletePostResponse, error) {
			t.Fatal("the handler ran for a suspended holder")
			return nil, nil
		}, s.handlerOptions()...))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	client := connect.NewClient[blogv1.DeletePostRequest, blogv1.DeletePostResponse](http.DefaultClient, ts.URL+procedure)
	req := connect.NewRequest(&blogv1.DeletePostRequest{PostId: uuid.NewString()})
	req.Header().Set("Authorization", "Bearer aaa.bbb.ccc")
	_, err = client.CallUnary(t.Context(), req)
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("code = %v, want PermissionDenied (err: %v)", connect.CodeOf(err), err)
	}
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("err = %T, want *connect.Error", err)
	}
	if got := cerr.Meta().Get("WWW-Authenticate"); got != resource.Challenge() {
		t.Fatalf("WWW-Authenticate = %q, want the bare challenge %q", got, resource.Challenge())
	}
	if got := cerr.Message(); got != "This account is suspended. Contact help@example.com." {
		t.Fatalf("message = %q", got)
	}
}

type limitedAuthenticator struct{}

func (limitedAuthenticator) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, &ratelimit.LimitedError{Rule: "api-principal", RetryAfter: 4 * time.Second}
}

func TestServer_HandlerOptions_LimitedPrincipalIsResourceExhausted(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	resource, err := tokens.NewResource("https://app.example.com/api")
	if err != nil {
		t.Fatal(err)
	}
	const procedure = blogv1connect.BlogServiceDeletePostProcedure
	s := &Server{
		Kernel:   &platform.Kernel{Log: log, Reporter: apperror.NewReporter(log, false)},
		Authn:    limitedAuthenticator{},
		Resource: &resource,
	}
	mux := http.NewServeMux()
	mux.Handle(procedure, connect.NewUnaryHandlerSimple(procedure,
		func(context.Context, *blogv1.DeletePostRequest) (*blogv1.DeletePostResponse, error) {
			t.Fatal("the handler ran for a limited principal")
			return nil, nil
		}, s.handlerOptions()...))
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	client := connect.NewClient[blogv1.DeletePostRequest, blogv1.DeletePostResponse](http.DefaultClient, ts.URL+procedure)
	req := connect.NewRequest(&blogv1.DeletePostRequest{PostId: uuid.NewString()})
	req.Header().Set("Authorization", "Bearer aaa.bbb.ccc")
	_, err = client.CallUnary(t.Context(), req)
	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("code = %v, want ResourceExhausted (err: %v)", connect.CodeOf(err), err)
	}
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("err = %T", err)
	}
	if got := cerr.Meta().Get("Retry-After"); got != "4" {
		t.Fatalf("Retry-After = %q, want 4", got)
	}
}
