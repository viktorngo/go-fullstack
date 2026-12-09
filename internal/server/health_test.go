package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthServerReadinessAndDrain(t *testing.T) {
	var err error
	var checks int
	srv := NewHealthServer("127.0.0.1:0", func(ctx context.Context) error {
		checks++
		if _, ok := ctx.Deadline(); !ok {
			t.Error("readiness check has no deadline")
		}
		return err
	})
	probe := func(path string, want int) {
		t.Helper()
		res := httptest.NewRecorder()
		srv.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != want {
			t.Errorf("%s returned %d, want %d", path, res.Code, want)
		}
	}

	probe("/readyz", http.StatusOK)
	err = errors.New("dependency down")
	probe("/readyz", http.StatusServiceUnavailable)
	probe("/livez", http.StatusOK)
	err = nil
	probe("/readyz", http.StatusOK)
	srv.BeginDrain()
	probe("/readyz", http.StatusServiceUnavailable)
	probe("/livez", http.StatusOK)
	if checks != 3 {
		t.Errorf("dependency check called %d times, want 3", checks)
	}
}
