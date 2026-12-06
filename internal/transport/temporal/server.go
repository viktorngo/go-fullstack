// Package temporal hosts a Temporal worker as a Kratos transport.Server, so
// workflows and activities share lifecycle, config and Wire DI with the rest
// of the application.
package temporal

import (
	"context"
	"errors"
	"sync"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// Server runs one Temporal worker polling a single task queue. Register
// workflows and activities through the embedded Registry before Start.
type Server struct {
	worker.Registry

	w        worker.Worker
	mu       sync.Mutex
	stopping bool
	stop     chan any
	done     chan struct{}
}

// NewServer creates a worker for taskQueue on top of an existing client. The
// client is owned by the caller (it is shared with workflow starters).
func NewServer(c client.Client, taskQueue string, opts worker.Options) *Server {
	w := worker.New(c, taskQueue, opts)
	return &Server{
		Registry: w,
		w:        w,
		stop:     make(chan any),
	}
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
	err := s.w.Run(s.stop)
	if err != nil {
		// Run can return a startup error before the SDK releases worker resources.
		s.w.Stop()
	}
	return err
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
