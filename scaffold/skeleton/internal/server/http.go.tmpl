package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdhttp "net/http"

	"github.com/go-kratos/kratos/contrib/otel/v3/tracing"
	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/validate"
	"github.com/go-kratos/kratos/v3/transport/http"
	"github.com/viktorngo/go-fullstack/internal/conf"
	"github.com/viktorngo/go-fullstack/internal/observability"

	"go.einride.tech/aip/fieldbehavior"
	"google.golang.org/protobuf/proto"
)

const maxHTTPPayloadBytes = 1 << 20

type HTTPServer struct {
	*http.Server
	streams *webSockets
}

// NewHTTPServer new an HTTP server.
func NewHTTPServer(c *conf.Server, auth *OAuth2Authorizer) *HTTPServer {
	srv := newHTTPServer(c, auth)
	// Register generated HTTP services here: v1.Register<Resource>ServiceHTTPServer(srv.Server, svc).
	// Bind bidirectional streaming methods first with registerBoundedWebSocket.
	return srv
}

func newHTTPServer(c *conf.Server, auth *OAuth2Authorizer) *HTTPServer {
	streams := newWebSockets(maxHTTPPayloadBytes)
	var opts = []http.ServerOption{
		http.Filter(streams.track),
		http.RequestDecoder(limitHTTPPayload(maxHTTPPayloadBytes)),
		http.Middleware(
			// Starts the server span (continuing any incoming traceparent);
			// its context flows into usecases and on to Kafka and Temporal.
			tracing.Server(),
			observability.Server("http"),
			recovery.Recovery(),
			auth.middleware,
			validate.Validator(func(req any) error {
				if msg, ok := req.(proto.Message); ok {
					if err := fieldbehavior.ValidateRequiredFields(msg); err != nil {
						return err
					}
				}
				return nil
			}),
		),
	}
	settings := c.GetHttp()
	if settings.GetNetwork() != "" {
		opts = append(opts, http.Network(settings.GetNetwork()))
	}
	if settings.GetAddr() != "" {
		opts = append(opts, http.Address(settings.GetAddr()))
	}
	if settings.GetTimeout() != nil {
		opts = append(opts, http.Timeout(settings.GetTimeout().AsDuration()))
	}
	return withSwaggerUI(&HTTPServer{Server: http.NewServer(opts...), streams: streams}, settings)
}

type httpPayloadReader struct {
	io.ReadCloser
	tooLarge bool
}

func (r *httpPayloadReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	var sizeErr *stdhttp.MaxBytesError
	r.tooLarge = r.tooLarge || errors.As(err, &sizeErr)
	return n, err
}

func limitHTTPPayload(limit int64) http.DecodeRequestFunc {
	return func(r *stdhttp.Request, target any) error {
		if r.ContentLength > limit {
			return payloadTooLarge(limit)
		}
		body := &httpPayloadReader{ReadCloser: stdhttp.MaxBytesReader(nil, r.Body, limit)}
		r.Body = body
		err := http.DefaultRequestDecoder(r, target)
		if body.tooLarge {
			return payloadTooLarge(limit)
		}
		return err
	}
}

func payloadTooLarge(limit int64) error {
	return kratoserrors.New(stdhttp.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", fmt.Sprintf("request body exceeds %d bytes", limit))
}

func (s *HTTPServer) Stop(ctx context.Context) error {
	// net/http shutdown does not own the connections hijacked by WebSocket handlers.
	s.streams.drain()
	err := s.Server.Stop(ctx)
	select {
	case <-s.streams.done:
		return err
	case <-ctx.Done():
		select {
		case <-s.streams.done:
			return err
		default:
			return errors.Join(err, ctx.Err())
		}
	}
}
