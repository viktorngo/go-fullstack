// Package temporal hosts a Temporal worker as a Kratos transport.Server, so
// workflows and activities share lifecycle, config and Wire DI with the rest
// of the application.
package temporal

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/interceptor"
	"go.temporal.io/sdk/worker"
)

// Server runs one Temporal worker polling a single task queue. Register
// workflows and activities through the embedded Registry before Start.
type Server struct {
	worker.Registry

	w        worker.Worker
	client   client.Client
	started  atomic.Bool
	fatal    atomic.Bool
	mu       sync.Mutex
	stopping bool
	stop     chan any
	done     chan struct{}
}

// NewServer creates a worker for taskQueue on top of an existing client. The
// client is owned by the caller (it is shared with workflow starters).
func NewServer(c client.Client, taskQueue string, opts worker.Options) *Server {
	s := &Server{client: c, stop: make(chan any)}
	opts.Plugins = append(slices.Clone(opts.Plugins), readinessPlugin{started: &s.started})
	// The tracing interceptor from client.Options wraps these worker interceptors.
	opts.Interceptors = append([]interceptor.WorkerInterceptor{&activityObservability{}}, opts.Interceptors...)
	onFatal := opts.OnFatalError
	opts.OnFatalError = func(err error) {
		s.fatal.Store(true)
		if onFatal != nil {
			onFatal(err)
		}
	}
	s.w = worker.New(c, taskQueue, opts)
	s.Registry = s.w
	return s
}

type readinessPlugin struct {
	worker.PluginBase
	started *atomic.Bool
}

func (p readinessPlugin) Name() string { return "kratos-readiness" }

func (p readinessPlugin) StartWorker(ctx context.Context, opts worker.PluginStartWorkerOptions, next func(context.Context, worker.PluginStartWorkerOptions) error) error {
	if err := next(ctx, opts); err != nil {
		return err
	}
	p.started.Store(true)
	return nil
}

// Start runs the worker until shutdown or a fatal polling error.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil
	}
	if s.done != nil {
		s.mu.Unlock()
		return errors.New("temporal: server already started")
	}
	done := make(chan struct{})
	s.done = done
	s.mu.Unlock()
	defer close(done)
	stop := context.AfterFunc(ctx, func() { s.interrupt() })
	defer stop()
	defer s.started.Store(false)
	err := s.w.Run(s.stop)
	if err != nil {
		// Run can return a startup error before the SDK releases worker resources.
		s.w.Stop()
	}
	return err
}

// Ready reports whether polling has started and the Temporal service responds.
func (s *Server) Ready(ctx context.Context) error {
	if !s.isPolling() {
		return errors.New("temporal: worker not ready")
	}
	if _, err := s.client.CheckHealth(ctx, &client.CheckHealthRequest{}); err != nil {
		return err
	}
	if !s.isPolling() {
		return errors.New("temporal: worker stopped polling")
	}
	return nil
}

func (s *Server) isPolling() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.stopping && s.started.Load() && !s.fatal.Load()
}

// Stop signals the SDK to stop and waits for it to finish, bounded by ctx.
func (s *Server) Stop(ctx context.Context) error {
	select {
	case <-s.interrupt():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) interrupt() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stopping {
		s.stopping = true
		close(s.stop)
		if s.done == nil {
			// Start will skip Run, so there is no SDK run loop to clean up.
			done := make(chan struct{})
			s.done = done
			go func() {
				defer close(done)
				s.w.Stop()
			}()
		}
	}
	return s.done
}
