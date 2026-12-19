//go:build observability_e2e

package observability_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	enumspb "go.temporal.io/api/enums/v1"
	historypb "go.temporal.io/api/history/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	dlqTopic   = "todo.events.dlq"
	dlqSpan    = dlqTopic + " publish"
	queueError = "taskQueue length exceeds limit"
)

func testKafkaRetryDLQ(t *testing.T) {
	// Override the scheduler's queue so Temporal rejects its start requests.
	// Stretch Kafka retries across metric collections to observe the lag.
	override := filepath.Join(t.TempDir(), "compose-fault.yaml")
	config := "services:\n  worker:\n    environment:\n      KRATOS_data.temporal.task_queue: observability-fault-" + strings.Repeat("x", 1100) + "\n" +
		"      KRATOS_server.kafka.retry_backoff: 2s\n"
	if err := os.WriteFile(override, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// testing cancels t.Context before running cleanup callbacks.
		if err := restartWorker(context.Background(), ""); err != nil {
			t.Errorf("restore Compose worker: %v", err)
			return
		}
		t.Log("restored Compose worker")
	})
	if err := restartWorker(t.Context(), override); err != nil {
		t.Fatalf("start worker with scheduler fault: %v", err)
	}
	workerCtx, cancelWorker := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelWorker()
	hostname, err := compose(workerCtx, "", "exec", "-T", "worker", "cat", "/etc/hostname")
	if err != nil {
		t.Fatal(err)
	}
	metricLabels := fmt.Sprintf(`{consumer_group="todo-worker",topic="todo.events",service_instance_id=%q}`, strings.TrimSpace(string(hostname)))
	waitForPrometheus(t, "todo_kafka_dlq_messages_total"+metricLabels+" == 0")

	trace := newSmokeTrace()
	todoID := createHTTP(t, trace.traceparent(), "Observability smoke Kafka DLQ")
	waitForPrometheus(t, "todo_kafka_consumer_lag"+metricLabels+" > 0")
	path := []string{createTodoSpan, "todo.events publish", "todo.events receive", processSpan, dlqSpan}
	spans := trace.waitForSignals(t, path, "error", map[string]string{"kafka": processSpan}, checkKafkaRetryLogs)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	output, err := compose(ctx, "", "run", "--rm", "--no-deps", "--entrypoint", "kafkactl", "kafka-topics",
		"consume", dlqTopic, "--from-beginning", "--exit", "--filter-key", todoID, "--print-all", "--value-encoding", "hex", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Key     string
		Headers map[string]string
	}
	if err := json.Unmarshal(output, &record); err != nil {
		t.Fatalf("read one DLQ record for key %s: %v", todoID, err)
	}
	wantTraceparent := "00-" + trace.id + "-" + hex.EncodeToString(spans[dlqSpan].SpanId) + "-01"
	if record.Key != todoID || record.Headers["traceparent"] != wantTraceparent ||
		record.Headers["x-dlq-topic"] != "todo.events" || record.Headers["x-dlq-error"] != queueError {
		t.Fatalf("DLQ record for %s: got key %q and headers %v, want traceparent %q and matching source and error", todoID, record.Key, record.Headers, wantTraceparent)
	}
	t.Logf("read DLQ record for %s with traceparent %s", todoID, wantTraceparent)
	waitForPrometheus(t, "todo_kafka_dlq_messages_total"+metricLabels+" == 1")
	waitForPrometheus(t, "time() - todo_kafka_dlq_last_published_timestamp_seconds"+metricLabels+" < 60")
	waitForPrometheus(t, "todo_kafka_consumer_lag"+metricLabels+" == 0")
	waitForPrometheus(t, `ALERTS{alertname="TodoKafkaDLQPublished",alertstate="firing",consumer_group="todo-worker",topic="todo.events"} == 1`)
}

func checkKafkaRetryLogs(_ context.Context, spans map[string]*tracepb.Span, logs []smokeLog) error {
	span := spans[processSpan]
	if err := checkErrorSpan(span, queueError); err != nil {
		return err
	}
	spanID := hex.EncodeToString(span.SpanId)
	var attempts []string
	var deadLettered bool
	for _, log := range logs {
		if log.labels["span_id"] != spanID {
			continue
		}
		switch log.body {
		case "kafka: handler failed, retrying":
			attempts = append(attempts, log.labels["attempt"])
		case "kafka: message sent to dead-letter topic":
			deadLettered = log.labels["dlq_topic"] == dlqTopic
		}
	}
	slices.Sort(attempts)
	if !slices.Equal(attempts, []string{"1", "2", "3"}) || !deadLettered {
		return fmt.Errorf("Kafka span %s: retry attempts %v, matching DLQ log: %t", spanID, attempts, deadLettered)
	}
	return nil
}

func testTemporalActivityFailure(t *testing.T) {
	trace := newSmokeTrace()
	workflowID := "observability-activity-fail-" + trace.id
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if _, err := compose(ctx, "", "exec", "-T", "temporal", "temporal", "workflow", "start",
		"--workflow-id", workflowID, "--type", "TodoReminder", "--task-queue", "todo",
		"--input", `"not-a-valid-todo-id"`, "--input", "0",
		"--headers", fmt.Sprintf(`_tracer-data={"traceparent":%q}`, trace.traceparent())); err != nil {
		t.Fatal(err)
	}

	path := []string{"RunWorkflow:TodoReminder", "StartActivity:SendTodoReminder", activitySpan}
	trace.waitForSignals(t, path, "error", map[string]string{"temporal": activitySpan},
		func(ctx context.Context, spans map[string]*tracepb.Span, _ []smokeLog) error {
			if err := checkErrorSpan(spans[activitySpan], "invalid todo id"); err != nil {
				return err
			}
			return checkTemporalHistory(ctx, workflowID)
		})
	t.Logf("workflow %s recorded a non-retryable activity failure", workflowID)
}

func checkTemporalHistory(ctx context.Context, workflowID string) error {
	history, err := readWorkflowHistory(ctx, workflowID)
	if err != nil {
		return err
	}
	for _, event := range history.Events {
		failed := event.GetActivityTaskFailedEventAttributes()
		info := failed.GetFailure().GetApplicationFailureInfo()
		if info.GetType() == "InvalidArgument" && failed.GetRetryState() == enumspb.RETRY_STATE_NON_RETRYABLE_FAILURE {
			return nil
		}
	}
	return fmt.Errorf("workflow %s history is missing the non-retryable InvalidArgument activity failure", workflowID)
}

func readWorkflowHistory(ctx context.Context, workflowID string) (*historypb.History, error) {
	output, err := compose(ctx, "", "exec", "-T", "temporal", "temporal", "workflow", "show",
		"--workflow-id", workflowID, "--output", "json")
	if err != nil {
		return nil, err
	}
	var history historypb.History
	if err := protojson.Unmarshal(output, &history); err != nil {
		return nil, fmt.Errorf("decode workflow history: %w", err)
	}
	return &history, nil
}

func checkErrorSpan(span *tracepb.Span, reason string) error {
	if span.GetStatus().GetCode() != tracepb.Status_STATUS_CODE_ERROR || !strings.Contains(span.GetStatus().GetMessage(), reason) {
		return fmt.Errorf("Tempo span %s status: %v, want error containing %q", span.Name, span.GetStatus(), reason)
	}
	for _, event := range span.Events {
		if event.Name == "exception" {
			return nil
		}
	}
	return fmt.Errorf("Tempo span %s is missing its exception event", span.Name)
}

func restartWorker(ctx context.Context, override string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	_, err := compose(ctx, override, "up", "--no-build", "--no-deps", "-d", "--wait", "--wait-timeout", "30", "worker")
	return err
}

func compose(ctx context.Context, override string, args ...string) ([]byte, error) {
	flags := []string{"compose", "-f", "compose.yaml"}
	if override != "" {
		flags = append(flags, "-f", override)
	}
	cmd := exec.CommandContext(ctx, "docker", append(flags, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("docker compose %s: %w\n%s\n%s", args[0], err, output, exit.Stderr)
		}
		return nil, fmt.Errorf("docker compose %s: %w", args[0], err)
	}
	return output, nil
}
