package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-kratos/kratos/v3/encoding"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/gorilla/websocket"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type webSockets struct {
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	readLimit int64
	mu        sync.Mutex
	open      map[net.Conn]struct{}
}

func newWebSockets(readLimit int64) *webSockets {
	ctx, cancel := context.WithCancel(context.Background())
	return &webSockets{ctx: ctx, cancel: cancel, done: make(chan struct{}), readLimit: readLimit, open: make(map[net.Conn]struct{})}
}

func (s *webSockets) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			next.ServeHTTP(w, r)
			return
		}
		if s.ctx.Err() != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		upgrade := &webSocketWriter{ResponseWriter: w, owner: s}
		defer func() {
			if upgrade.conn != nil {
				s.end(upgrade.conn)
			}
		}()
		next.ServeHTTP(upgrade, r)
	})
}

func (s *webSockets) drain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	s.cancel()
	for conn := range s.open {
		_ = conn.Close()
	}
	if len(s.open) == 0 {
		close(s.done)
	}
}

func (s *webSockets) end(conn net.Conn) {
	_ = conn.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.open, conn)
	if s.ctx.Err() != nil && len(s.open) == 0 {
		close(s.done)
	}
}

type webSocketWriter struct {
	http.ResponseWriter
	owner *webSockets
	conn  net.Conn
}

func (w *webSocketWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *webSocketWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.owner.mu.Lock()
	defer w.owner.mu.Unlock()
	if w.owner.ctx.Err() != nil {
		return nil, nil, net.ErrClosed
	}
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.conn = conn
		w.owner.open[conn] = struct{}{}
	}
	return conn, rw, err
}

// The generated Kratos client uses these control messages to finish sending
// and receive service errors on the bidirectional stream.
const (
	webSocketEnd   = "\x1eend"
	webSocketError = "\x1eerror:"
)

// registerBoundedWebSocket uses the HTTP bindings of a bidirectional RPC.
// Register it before the generated service to intercept every bound route.
func registerBoundedWebSocket[Req, Res any](s *HTTPServer, method protoreflect.MethodDescriptor, serve func(grpc.BidiStreamingServer[Req, Res]) error) error {
	if method == nil || !method.IsStreamingClient() || !method.IsStreamingServer() {
		return errors.New("bounded WebSocket requires a bidirectional protobuf method")
	}
	if s.streams.readLimit <= 0 {
		return errors.New("bounded WebSocket requires a positive read limit")
	}
	rule, _ := proto.GetExtension(method.Options(), annotations.E_Http).(*annotations.HttpRule)
	if rule == nil {
		return fmt.Errorf("%s has no HTTP binding", method.FullName())
	}
	operation := "/" + string(method.Parent().FullName()) + "/" + string(method.Name())
	handle := func(stream grpc.ServerStream) error {
		return serve(&grpc.GenericServerStream[Req, Res]{ServerStream: stream})
	}
	bindings := append(append([]*annotations.HttpRule(nil), rule.GetAdditionalBindings()...), rule)
	for _, binding := range bindings {
		path := binding.GetGet()
		if custom := binding.GetCustom(); custom.GetKind() == http.MethodGet {
			path = custom.GetPath()
		}
		if !strings.HasPrefix(path, "/") {
			return fmt.Errorf("%s: bounded WebSocket requires a GET binding", method.FullName())
		}
		var bodyField protoreflect.FieldDescriptor
		if body := binding.GetBody(); body != "" && body != "*" {
			bodyField = method.Input().Fields().ByName(protoreflect.Name(body))
			if bodyField == nil || bodyField.Kind() != protoreflect.MessageKind || bodyField.IsList() || bodyField.IsMap() {
				return fmt.Errorf("%s: WebSocket body %q must be a singular message field", method.FullName(), body)
			}
		}
		s.Route("/").GET(webSocketRoute(path), s.streams.handler(operation, bodyField, handle))
	}
	return nil
}

var expandedPathVariable = regexp.MustCompile(`\{\s*([a-zA-Z0-9_.]+)\s*=([^{}]*)\}`)

// webSocketRoute maps expanded protobuf path variables to the mux patterns
// used by the generated Kratos router.
func webSocketRoute(path string) string {
	return expandedPathVariable.ReplaceAllStringFunc(path, func(variable string) string {
		name, template, _ := strings.Cut(variable[1:len(variable)-1], "=")
		segments := strings.Split(template, "/")
		for i, segment := range segments {
			switch segment {
			case "*":
				segments[i] = "[^/]+"
			case "**":
				segments[i] = ".*"
			default:
				segments[i] = regexp.QuoteMeta(segment)
			}
		}
		return "{" + strings.TrimSpace(name) + ":" + strings.Join(segments, "/") + "}"
	})
}

func (s *webSockets) handler(operation string, bodyField protoreflect.FieldDescriptor, serve func(grpc.ServerStream) error) kratoshttp.HandlerFunc {
	return func(ctx kratoshttp.Context) error {
		req := ctx.Request()
		var conn *websocket.Conn
		kratoshttp.SetOperation(ctx, operation)
		handler := ctx.Middleware(func(callCtx context.Context, _ any) (any, error) {
			upgrader := websocket.Upgrader{}
			var err error
			conn, err = upgrader.Upgrade(ctx.Response(), req, nil)
			if err != nil {
				return nil, nil // Gorilla wrote the handshake error.
			}
			conn.SetReadLimit(s.readLimit)
			// Retain middleware values and let the socket and drain signal
			// govern the stream lifetime, as in Kratos's streaming handler.
			callCtx, cancel := context.WithCancel(context.WithoutCancel(callCtx))
			defer cancel()
			stop := context.AfterFunc(s.ctx, cancel)
			defer stop()
			return nil, serve(&webSocketStream{
				ctx: callCtx, req: req, conn: conn,
				bodyField: bodyField,
				encoder:   webSocketCodec(req.Header, "Accept", "Content-Type"),
				decoder:   webSocketCodec(req.Header, "Content-Type", "Accept"),
			})
		})
		_, err := handler(ctx, nil)
		if conn == nil {
			return err
		}
		// Gorilla already sent close code 1009 when the message exceeded the limit.
		if errors.Is(err, websocket.ErrReadLimit) {
			return nil
		}
		deadline := time.Now().Add(time.Second)
		code := websocket.CloseNormalClosure
		if err != nil {
			_ = conn.SetWriteDeadline(deadline)
			_ = conn.WriteMessage(websocket.TextMessage, []byte(webSocketError+err.Error()))
			code = websocket.CloseInternalServerErr
		}
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), deadline)
		return nil
	}
}

func webSocketCodec(header http.Header, names ...string) encoding.Codec {
	for _, name := range names {
		for _, values := range header.Values(name) {
			for value := range strings.SplitSeq(values, ",") {
				mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(value))
				if err != nil {
					continue
				}
				_, subtype, _ := strings.Cut(mediaType, "/")
				if codec := encoding.GetCodec(subtype); codec != nil {
					return codec
				}
			}
		}
	}
	if codec := encoding.GetCodec("protojson"); codec != nil {
		return codec
	}
	return encoding.GetCodec("json")
}

type webSocketStream struct {
	ctx       context.Context
	req       *http.Request
	conn      *websocket.Conn
	bodyField protoreflect.FieldDescriptor
	encoder   encoding.Codec
	decoder   encoding.Codec
	writeMu   sync.Mutex
}

func (s *webSocketStream) Context() context.Context { return s.ctx }

// WebSocket streams do not transmit gRPC headers or trailers after upgrade.
func (*webSocketStream) SetHeader(metadata.MD) error  { return nil }
func (*webSocketStream) SendHeader(metadata.MD) error { return nil }
func (*webSocketStream) SetTrailer(metadata.MD)       {}

func (s *webSocketStream) SendMsg(m any) error {
	data, err := s.encoder.Marshal(m)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.WriteMessage(websocket.TextMessage, data)
}

func (s *webSocketStream) RecvMsg(m any) error {
	_, data, err := s.conn.ReadMessage()
	switch {
	case websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway):
		return io.EOF
	case err != nil:
		return err
	case bytes.Equal(data, []byte(webSocketEnd)):
		return io.EOF
	case bytes.HasPrefix(data, []byte(webSocketError)):
		return errors.New(string(data[len(webSocketError):]))
	}
	target := m
	if s.bodyField != nil {
		message, ok := m.(proto.Message)
		if !ok || message.ProtoReflect().Descriptor() != s.bodyField.ContainingMessage() {
			return fmt.Errorf("WebSocket body %q does not match %T", s.bodyField.Name(), m)
		}
		target = message.ProtoReflect().Mutable(s.bodyField).Message().Interface()
	}
	if err := s.decoder.Unmarshal(data, target); err != nil {
		return err
	}
	if err := kratoshttp.DefaultRequestQuery(s.req, m); err != nil {
		return err
	}
	return kratoshttp.DefaultRequestVars(s.req, m)
}
