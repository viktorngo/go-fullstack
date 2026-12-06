package temporal

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/worker"
)

type testWorker struct {
	worker.Worker
	started  chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once
	startErr error
	fatal    chan error
}

func (w *testWorker) Start() error {
	close(w.started)
	return w.startErr
}

func (w *testWorker) Stop() { w.stopOnce.Do(func() { close(w.stopped) }) }

func (w *testWorker) Run(stop <-chan any) error {
	if err := w.Start(); err != nil {
		return err
	}
	defer w.Stop()
	select {
	case err := <-w.fatal:
		return err
	case <-stop:
		return nil
	}
}

func TestStartReturnsFatalPollingError(t *testing.T) {
	w := &testWorker{
		started: make(chan struct{}),
		stopped: make(chan struct{}),
		fatal:   make(chan error, 1),
	}
	srv := &Server{w: w, stop: make(chan any)}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	t.Cleanup(func() {
		stopCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = srv.Stop(stopCtx)
	})
	done := make(chan error, 1)
	go func() { done <- srv.Start(ctx) }()
	select {
	case <-w.started:
	case <-ctx.Done():
		t.Fatal("Temporal worker did not start")
	}
	fatalErr := errors.New("fatal polling error")
	w.fatal <- fatalErr
	select {
	case err := <-done:
		if !errors.Is(err, fatalErr) {
			t.Fatalf("Start returned %v, want %v", err, fatalErr)
		}
	case <-ctx.Done():
		t.Fatal("Start did not return the fatal polling error")
	}
	select {
	case <-w.stopped:
	default:
		t.Fatal("worker resources were still open after Start returned")
	}
}

func TestStartCleansUpAfterSDKStartupError(t *testing.T) {
	w := &testWorker{
		started:  make(chan struct{}),
		stopped:  make(chan struct{}),
		startErr: errors.New("startup failed"),
	}
	srv := &Server{w: w, stop: make(chan any)}
	if err := srv.Start(t.Context()); !errors.Is(err, w.startErr) {
		t.Fatalf("Start returned %v, want %v", err, w.startErr)
	}
	select {
	case <-w.stopped:
	default:
		t.Fatal("worker resources were still open after a startup error")
	}
}

func TestStopBeforeStartDoesNotStartWorker(t *testing.T) {
	w := &testWorker{started: make(chan struct{}), stopped: make(chan struct{})}
	srv := &Server{w: w, stop: make(chan any)}
	if err := srv.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.started:
		t.Fatal("Temporal worker was started after Stop")
	default:
	}
}
