//go:build rollout_probe

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/go-kratos/kratos-layout/internal/biz"
	"github.com/go-kratos/kratos-layout/internal/conf"
	"github.com/go-kratos/kratos-layout/internal/data"
	"github.com/go-kratos/kratos-layout/internal/service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"modernc.org/sqlite"
)

func init() {
	sql.Register(dialect.SQLite, &sqlite.Driver{})
}

func TestRolloutProbeThroughTLSProxy(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "todo.db") + "?_pragma=foreign_keys(1)"
	d, cleanup, err := data.NewData(&conf.Data{Database: &conf.Data_Database{
		Driver: dialect.SQLite, Source: dsn, AutoMigrate: true,
	}}, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	backend := grpc.NewServer()
	todo := service.NewTodoService(biz.NewTodoUsecase(data.NewTodoRepo(d)))
	v1.RegisterTodoServiceServer(backend, todo)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = backend.Serve(listener) }()
	t.Cleanup(backend.Stop)

	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: listener.Addr().String()})
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	transport := &http.Transport{Protocols: protocols}
	proxy.Transport = transport
	t.Cleanup(transport.CloseIdleConnections)
	edge := httptest.NewUnstartedServer(proxy)
	edge.EnableHTTP2 = true
	edge.StartTLS()
	t.Cleanup(edge.Close)
	roots := x509.NewCertPool()
	roots.AddCert(edge.Certificate())
	target, err := ingressTarget(edge.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	id := ""
	for _, phase := range []string{"before", "during", "after"} {
		conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: roots,
		})))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		id, err = syncProbe(ctx, v1.NewTodoServiceClient(conn), phase, id)
		cancel()
		_ = conn.Close()
		if err != nil {
			t.Fatalf("%s rollout: %v", phase, err)
		}
	}
}

func TestIngressTarget(t *testing.T) {
	if target, err := ingressTarget("grpc.staging.example"); err != nil || target != "grpc.staging.example:443" {
		t.Fatalf("target = %q, error = %v", target, err)
	}
	for _, bad := range []string{"", "https://grpc.staging.example", "grpc.staging.example/foo", "grpc.staging.example:0", "user@grpc.staging.example"} {
		if _, err := ingressTarget(bad); err == nil {
			t.Errorf("accepted invalid target %q", bad)
		}
	}
}
