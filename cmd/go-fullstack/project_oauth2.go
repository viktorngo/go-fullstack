package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"slices"
	"strconv"

	"github.com/viktorngo/go-fullstack"
)

const oauth2TestFile = "internal/server/oauth2_test.go"

func existingOAuth2(root *os.Root, names []string) ([]byte, bool, error) {
	if !slices.ContainsFunc(names, isAPIComponent) {
		return nil, false, nil
	}
	source, err := root.ReadFile(oauth2ServerFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	bundled := bytes.Contains(source, []byte(`"github.com/MicahParks/keyfunc/v3"`)) &&
		bytes.Contains(source, []byte("func NewOAuth2Authorizer("))
	return source, bundled, err
}

func installOAuth2(root *os.Root, files map[string][]byte, installed []string, module string, current []byte, bundled bool) ([]rewrite, error) {
	var updates []rewrite
	if current != nil {
		disabled, err := boilerplate.Files.ReadFile(oauth2DisabledSource)
		if err != nil {
			return nil, err
		}
		switch {
		case bundled:
			// OAuth2 was bundled in older API scaffolds. Keep their local implementation and tests.
			if _, err := root.Lstat(oauth2TestFile); err == nil {
				delete(files, oauth2TestFile)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		case bytes.Equal(current, disabled):
			updates = append(updates, rewrite{oauth2ServerFile, current, files[oauth2ServerFile]})
		default:
			return nil, fmt.Errorf("cannot install oauth2 over customized %s", oauth2ServerFile)
		}
		delete(files, oauth2ServerFile)
	}
	for _, mode := range installed {
		if !isAPIComponent(mode) {
			continue
		}
		hooks, err := installLegacyOAuth2Hooks(root, mode, module)
		if err != nil {
			return nil, err
		}
		updates = append(updates, hooks...)
	}
	return updates, nil
}

// These digests identify the stock injectors shipped immediately before OAuth2
// was bundled. Install the current generated injector only over that baseline.
var preOAuth2Wire = map[string]string{
	"cmd/server/components/rest/wire.go":     "f956cc63e5a2adacb20add92cadecf65ee9dcd49b2981857eb5724faa28be074",
	"cmd/server/components/rest/wire_gen.go": "327e0d741cb77825d40152e3ef9010f8f3f585943105601ef492ab036c508c9b",
	"cmd/server/components/grpc/wire.go":     "5862a4e800f44bdd7810f5a1934d67473cfe7b0ce12bb9490974c343eeab1cfa",
	"cmd/server/components/grpc/wire_gen.go": "9768dd12f3515834c39641322a9cee0ac7f82f5ecad0507f094df68a74a751a0",
}

func installLegacyOAuth2Hooks(root *os.Root, mode, module string) ([]rewrite, error) {
	dir := "cmd/server/components/" + mode + "/"
	wireFiles := []string{dir + "wire.go", dir + "wire_gen.go"}
	current := make(map[string][]byte)
	for _, name := range wireFiles {
		source, err := root.ReadFile(name)
		if err != nil {
			return nil, err
		}
		current[name] = source
	}
	if bytes.Contains(current[wireFiles[0]], []byte("server.NewOAuth2Authorizer,")) &&
		bytes.Contains(current[wireFiles[1]], []byte("server.NewOAuth2Authorizer()")) {
		return nil, nil
	}
	for _, name := range wireFiles {
		source := bytes.ReplaceAll(current[name], []byte(strconv.Quote(module)), []byte(strconv.Quote(templateModule)))
		source = bytes.ReplaceAll(source, []byte(`"`+module+"/"), []byte(`"`+templateModule+"/"))
		canonical, err := format.Source(source)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(canonical)) != preOAuth2Wire[name] {
			return nil, fmt.Errorf("cannot safely install oauth2 into customized %s", name)
		}
	}
	next, err := render(wireFiles, nil, module)
	if err != nil {
		return nil, err
	}
	var updates []rewrite
	for _, name := range wireFiles {
		updates = append(updates, rewrite{name, current[name], next[name]})
	}
	for _, patch := range legacyOAuth2Patches[mode] {
		source, err := root.ReadFile(patch.name)
		if err != nil {
			return nil, err
		}
		next := source
		for _, edit := range patch.edits {
			if bytes.Count(next, []byte(edit.before)) != 1 {
				return nil, fmt.Errorf("cannot safely locate the oauth2 hook in %s", patch.name)
			}
			next = bytes.Replace(next, []byte(edit.before), []byte(edit.after), 1)
		}
		if _, err := format.Source(next); err != nil {
			return nil, fmt.Errorf("update oauth2 hook in %s: %w", patch.name, err)
		}
		updates = append(updates, rewrite{patch.name, source, next})
	}
	return updates, nil
}

type oauth2SourcePatch struct {
	name  string
	edits []struct{ before, after string }
}

var legacyOAuth2Patches = map[string][]oauth2SourcePatch{
	"rest": {
		{
			name: "internal/server/http.go",
			edits: []struct{ before, after string }{
				{
					"func NewHTTPServer(c *conf.Server, todo *service.TodoService) *HTTPServer {\n\tsrv := newHTTPServer(c)",
					"func NewHTTPServer(c *conf.Server, todo *service.TodoService, auth *OAuth2Authorizer) *HTTPServer {\n\tsrv := newHTTPServerWithAuth(c, auth)",
				},
				{
					"func newHTTPServer(c *conf.Server) *HTTPServer {",
					"func newHTTPServer(c *conf.Server) *HTTPServer {\n\treturn newHTTPServerWithAuth(c, nil)\n}\n\nfunc newHTTPServerWithAuth(c *conf.Server, auth *OAuth2Authorizer) *HTTPServer {",
				},
				{
					"\t\t\trecovery.Recovery(),",
					"\t\t\trecovery.Recovery(),\n\t\t\tauth.middleware,",
				},
			},
		},
		{
			name: "internal/server/http_stream.go",
			edits: []struct{ before, after string }{
				{
					`		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(ctx.Response(), req, nil)
		if err != nil {
			return nil // Gorilla wrote the handshake error.
		}
		conn.SetReadLimit(s.readLimit)

		kratoshttp.SetOperation(ctx, operation)
		handler := ctx.Middleware(func(ctx context.Context, _ any) (any, error) {`,
					`		var conn *websocket.Conn
		kratoshttp.SetOperation(ctx, operation)
		handler := ctx.Middleware(func(callCtx context.Context, _ any) (any, error) {
			upgrader := websocket.Upgrader{}
			var err error
			conn, err = upgrader.Upgrade(ctx.Response(), req, nil)
			if err != nil {
				return nil, nil // Gorilla wrote the handshake error.
			}
			conn.SetReadLimit(s.readLimit)`,
				},
				{
					"context.WithCancel(context.WithoutCancel(ctx))",
					"context.WithCancel(context.WithoutCancel(callCtx))",
				},
				{
					"\t\t_, err = handler(ctx, nil)",
					"\t\t_, err := handler(ctx, nil)\n\t\tif conn == nil {\n\t\t\treturn err\n\t\t}",
				},
			},
		},
	},
	"grpc": {
		{
			name: "internal/server/grpc.go",
			edits: []struct{ before, after string }{
				{
					"func NewGRPCServer(c *conf.Server, todo *service.TodoService) *grpc.Server {",
					"func NewGRPCServer(c *conf.Server, todo *service.TodoService, auth *OAuth2Authorizer) *grpc.Server {",
				},
				{
					`grpc.Middleware(traceMiddleware, observability.Server("grpc"), recoverMiddleware)`,
					`grpc.Middleware(traceMiddleware, observability.Server("grpc"), recoverMiddleware, auth.middleware)`,
				},
				{
					`traceMiddleware, observability.Server("grpc_stream"), recoverMiddleware,`,
					`traceMiddleware, observability.Server("grpc_stream"), recoverMiddleware, auth.middleware,`,
				},
			},
		},
	},
}
