//go:build observability_e2e

package observability_test

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/google/uuid"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

func testSyncTodosOutbox(t *testing.T) {
	workerNeedsRestore := true
	t.Cleanup(func() {
		if workerNeedsRestore {
			if err := restartWorker(context.Background(), ""); err != nil {
				t.Errorf("restore Compose worker: %v", err)
			}
		}
	})
	stopCtx, cancelStop := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancelStop()
	if _, err := compose(stopCtx, "", "stop", "worker"); err != nil {
		t.Fatal(err)
	}

	trace := newSmokeTrace()
	todoID := createSyncTodo(t, trace.traceparent())
	queryOutbox := func(query string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		out, err := compose(ctx, "", "exec", "-T", "mysql", "mysql", "-utodo", "-ptodo", "-N", "-B", "todo", "-e", query)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	stored := queryOutbox(fmt.Sprintf(
		"SELECT JSON_UNQUOTE(JSON_EXTRACT(trace_headers, '$.traceparent')) FROM todo_outbox WHERE event_type = 'todo.created' AND todo_id = '%s'", todoID))
	if !strings.HasPrefix(stored, "00-"+trace.id+"-") {
		t.Fatalf("outbox traceparent = %q, want trace %s", stored, trace.id)
	}
	t.Logf("MySQL committed todo.created for %s with traceparent %s", todoID, stored)
	const outboxAge = `todo_outbox_oldest_pending_age_seconds{service_name="todo-api"}`
	waitForPrometheus(t, outboxAge+" > 0")

	if err := restartWorker(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	workerNeedsRestore = false

	const syncSpan = v1.TodoService_SyncTodos_FullMethodName
	workflowID := "todo-reminder-" + todoID.String()
	spans := trace.waitForSignals(t, todoReminderPath(syncSpan), "ok",
		map[string]string{"grpc_stream": syncSpan, "kafka": processSpan, "temporal": activitySpan},
		func(ctx context.Context, _ map[string]*tracepb.Span, _ []smokeLog) error {
			return checkReminderCompleted(ctx, workflowID)
		})
	want := "00-" + trace.id + "-" + hex.EncodeToString(spans[syncSpan].SpanId) + "-01"
	if stored != want {
		t.Fatalf("outbox traceparent = %q, want SyncTodos span %q", stored, want)
	}
	if pending := queryOutbox(fmt.Sprintf("SELECT COUNT(*) FROM todo_outbox WHERE todo_id = '%s'", todoID)); pending != "0" {
		t.Fatalf("remaining outbox rows for %s = %q, want 0", todoID, pending)
	}
	waitForPrometheus(t, outboxAge+" == 0")
	t.Logf("Temporal completed workflow %s and its reminder activity, outbox row removed", workflowID)
}

func createSyncTodo(t *testing.T, traceparent string) uuid.UUID {
	t.Helper()
	conn, err := grpc.NewClient(localAddress("TODO_GRPC_PORT", "9000"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "traceparent", traceparent)
	stream, err := v1.NewTodoServiceClient(conn).SyncTodos(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&v1.SyncTodoRequest{Action: "create", Todo: &v1.Todo{Title: "Observability smoke SyncTodos"}}); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	event, err := stream.Recv()
	if err != nil || event.GetAction() != "created" {
		t.Fatalf("SyncTodos returned %v, %v, want created event", event, err)
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("SyncTodos close returned %v, want EOF", err)
	}
	todoID, err := uuid.Parse(event.GetTodo().GetId())
	if err != nil {
		t.Fatal(err)
	}
	return todoID
}

func checkReminderCompleted(ctx context.Context, workflowID string) error {
	history, err := readWorkflowHistory(ctx, workflowID)
	if err != nil {
		return err
	}
	var activityDone, workflowDone bool
	for _, event := range history.Events {
		activityDone = activityDone || event.GetActivityTaskCompletedEventAttributes() != nil
		workflowDone = workflowDone || event.GetWorkflowExecutionCompletedEventAttributes() != nil
	}
	if !activityDone || !workflowDone {
		return fmt.Errorf("workflow %s: reminder activity completed = %t, workflow completed = %t", workflowID, activityDone, workflowDone)
	}
	return nil
}
