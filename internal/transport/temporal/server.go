// Package temporal hosts a Temporal worker as a Kratos transport.Server, so
// workflows and activities share lifecycle, config and Wire DI with the rest
// of the application.
package temporal

import (
	"context"
	"sync"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// Server runs one Temporal worker polling a single task queue. Register
// workflows and activities through the embedded Registry before Start.
type Server struct {
	worker.Registry

	w    worker.Worker
	stop chan struct{}
	once sync.Once
}

// NewServer creates a worker for taskQueue on top of an existing client. The
// client is owned by the caller (it is shared with workflow starters).
func NewServer(c client.Client, taskQueue string, opts worker.Options) *Server {
	w := worker.New(c, taskQueue, opts)
	return &Server{
		Registry: w,
		w:        w,
		stop:     make(chan struct{}),
	}
}

// Start begins polling and blocks until Stop.
func (s *Server) Start(context.Context) error {
	if err := s.w.Start(); err != nil {
		return err
	}
	<-s.stop
	return nil
}

// Stop stops polling and waits for running activities to finish, bounded by
// the worker's WorkerStopTimeout and by ctx.
func (s *Server) Stop(ctx context.Context) error {
	stopped := make(chan struct{})
	go func() {
		s.w.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-ctx.Done():
	}
	s.once.Do(func() { close(s.stop) })
	return nil
}
