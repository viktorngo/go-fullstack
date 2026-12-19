package server

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
)

const readinessTimeout = time.Second

// HealthServer exposes process liveness and readiness for the dependencies of
// the current mode on a separate listener.
type HealthServer struct {
	*kratoshttp.Server
	draining atomic.Bool
	checks   []func(context.Context) error
}

func NewHealthServer(addr string, checks ...func(context.Context) error) *HealthServer {
	if addr == "" {
		addr = ":8081"
	}
	s := &HealthServer{
		Server: kratoshttp.NewServer(kratoshttp.Address(addr), kratoshttp.Timeout(readinessTimeout)),
		checks: checks,
	}
	s.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	s.HandleFunc("/readyz", s.ready)
	return s
}

func (s *HealthServer) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
	defer cancel()
	if !s.draining.Load() {
		for _, check := range s.checks {
			if err := check(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
		}
	}
	if s.draining.Load() || ctx.Err() != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *HealthServer) BeginDrain() {
	s.draining.Store(true)
}

func (s *HealthServer) Stop(ctx context.Context) error {
	s.BeginDrain()
	return s.Server.Stop(ctx)
}
