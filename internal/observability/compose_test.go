//go:build observability_e2e

package observability_test

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	v1 "github.com/go-kratos/kratos-layout/api/todo/v1"
	"github.com/google/uuid"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	parentSpanID   = "0123456789abcdef"
	createTodoSpan = "/todo.v1.TodoService/CreateTodo"
	processSpan    = "todo.events process"
	activitySpan   = "RunActivity:SendTodoReminder"
)

var client = &http.Client{Timeout: 5 * time.Second}

func TestComposeObservability(t *testing.T) {
	t.Run("Temporal_activity_fail", testTemporalActivityFailure)
	t.Run("Kafka_retry_DLQ", testKafkaRetryDLQ)

	for _, tc := range []struct{ name, stage, outcome string }{
		{"HTTP", "http", "ok"},
		{"gRPC", "grpc", "ok"},
		{"invalid_title", "http", "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := newSmokeTrace()
			if tc.stage == "grpc" {
				createGRPC(t, trace.traceparent())
			} else {
				title := "Observability smoke HTTP"
				if tc.outcome == "error" {
					title = ""
				}
				createHTTP(t, trace.traceparent(), title)
			}
			path := []string{createTodoSpan}
			expected := map[string]string{tc.stage: createTodoSpan}
			if tc.outcome == "ok" {
				path = todoReminderPath(createTodoSpan)
				expected["kafka"] = processSpan
				expected["temporal"] = activitySpan
			}
			trace.waitForSignals(t, path, tc.outcome, expected, nil)
		})
	}
	t.Run("gRPC_SyncTodos", testSyncTodosOutbox)
}

func todoReminderPath(apiSpan string) []string {
	return []string{apiSpan, "todo.events publish", "todo.events receive", processSpan,
		"StartWorkflow:TodoReminder", "RunWorkflow:TodoReminder", "StartActivity:SendTodoReminder", activitySpan}
}

func createHTTP(t *testing.T, traceparent, title string) string {
	t.Helper()
	want := http.StatusOK
	if title == "" {
		want = http.StatusBadRequest
	}
	body, err := json.Marshal(map[string]string{"title": title})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "http://" + localAddress("TODO_HTTP_PORT", "8000") + "/v1/todos/create"
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("traceparent", traceparent)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		t.Fatalf("HTTP response %s, want status %d", res.Status, want)
	}
	if want != http.StatusOK {
		return ""
	}
	var todo struct{ ID string }
	if err := json.NewDecoder(res.Body).Decode(&todo); err != nil {
		t.Fatal(err)
	}
	if todo.ID == "" {
		t.Fatal("CreateTodo response has no id")
	}
	return todo.ID
}

func createGRPC(t *testing.T, traceparent string) {
	t.Helper()
	conn, err := grpc.NewClient(localAddress("TODO_GRPC_PORT", "9000"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "traceparent", traceparent)
	_, err = v1.NewTodoServiceClient(conn).CreateTodo(ctx, &v1.CreateTodoRequest{Todo: &v1.Todo{Title: "Observability smoke gRPC"}})
	if err != nil {
		t.Fatal(err)
	}
}

type smokeTrace struct {
	id      string
	started time.Time
}

func newSmokeTrace() smokeTrace {
	return smokeTrace{id: strings.ReplaceAll(uuid.NewString(), "-", ""), started: time.Now()}
}

func (tr smokeTrace) traceparent() string {
	return "00-" + tr.id + "-" + parentSpanID + "-01"
}

type smokeLog struct {
	labels map[string]string
	body   string
}

type signalCheck func(context.Context, map[string]*tracepb.Span, []smokeLog) error

func (tr smokeTrace) waitForSignals(t *testing.T, path []string, outcome string, expected map[string]string, check signalCheck) map[string]*tracepb.Span {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		spans, err := tr.checkSignals(ctx, path, outcome, expected, check)
		if err == nil {
			t.Logf("trace %s has matching span IDs in Tempo, Loki and Prometheus", tr.id)
			return spans
		}
		select {
		case <-ctx.Done():
			t.Fatalf("trace %s: %v", tr.id, err)
		case <-ticker.C:
		}
	}
}

func (tr smokeTrace) checkSignals(ctx context.Context, path []string, outcome string, expected map[string]string, check signalCheck) (map[string]*tracepb.Span, error) {
	spans, err := tr.tempoPath(ctx, path)
	if err != nil {
		return nil, err
	}
	logs, err := tr.lokiLogs(ctx)
	if err != nil {
		return nil, err
	}
	exemplars, err := tr.prometheusExemplars(ctx, outcome)
	if err != nil {
		return nil, err
	}
	for stage, name := range expected {
		spanID := hex.EncodeToString(spans[name].SpanId)
		match := false
		for _, log := range logs {
			if log.body == "operation completed" && log.labels["stage"] == stage &&
				log.labels["outcome"] == outcome && log.labels["span_id"] == spanID {
				match = true
				break
			}
		}
		if !match || exemplars[stage] != spanID {
			return nil, fmt.Errorf("%s span %s: matching Loki log: %t, Prometheus exemplar span: %q", stage, spanID, match, exemplars[stage])
		}
	}
	if check != nil {
		if err := check(ctx, spans, logs); err != nil {
			return nil, err
		}
	}
	return spans, nil
}

func (tr smokeTrace) tempoPath(ctx context.Context, path []string) (map[string]*tracepb.Span, error) {
	var tempo struct{ Trace json.RawMessage }
	if err := grafanaJSON(ctx, "tempo/api/v2/traces/"+tr.id, nil, &tempo); err != nil {
		return nil, err
	}
	var trace tracepb.TracesData
	if err := protojson.Unmarshal(tempo.Trace, &trace); err != nil {
		return nil, err
	}
	var spans []*tracepb.Span
	for _, resource := range trace.ResourceSpans {
		for _, scope := range resource.ScopeSpans {
			spans = append(spans, scope.Spans...)
		}
	}
	byName := make(map[string]*tracepb.Span)
	parentID := parentSpanID
	for _, name := range path {
		for _, span := range spans {
			if span.Name == name && hex.EncodeToString(span.TraceId) == tr.id && hex.EncodeToString(span.ParentSpanId) == parentID {
				byName[name] = span
				break
			}
		}
		if byName[name] == nil {
			return nil, fmt.Errorf("Tempo is missing span %q with parent %s", name, parentID)
		}
		parentID = hex.EncodeToString(byName[name].SpanId)
	}
	return byName, nil
}

func (tr smokeTrace) lokiLogs(ctx context.Context) ([]smokeLog, error) {
	var loki struct {
		Data struct {
			Result []struct {
				Stream map[string]string
				Values [][2]string
			}
		}
	}
	if err := grafanaJSON(ctx, "loki/loki/api/v1/query_range", url.Values{
		"query": {`{service_name=~"todo-api|todo-worker"} | trace_id = "` + tr.id + `"`},
		"since": {"5m"},
	}, &loki); err != nil {
		return nil, err
	}
	var logs []smokeLog
	for _, result := range loki.Data.Result {
		if result.Stream["trace_id"] == tr.id {
			for _, value := range result.Values {
				logs = append(logs, smokeLog{labels: result.Stream, body: value[1]})
			}
		}
	}
	return logs, nil
}

func (tr smokeTrace) prometheusExemplars(ctx context.Context, outcome string) (map[string]string, error) {
	var prometheus struct {
		Data []struct {
			SeriesLabels map[string]string
			Exemplars    []struct{ Labels map[string]string }
		}
	}
	if err := grafanaJSON(ctx, "prometheus/api/v1/query_exemplars", url.Values{
		"query": {`todo_operation_duration_seconds_bucket{outcome="` + outcome + `"}`},
		"start": {strconv.FormatInt(tr.started.Unix(), 10)},
		"end":   {strconv.FormatInt(time.Now().Unix()+1, 10)},
	}, &prometheus); err != nil {
		return nil, err
	}
	exemplars := make(map[string]string)
	for _, series := range prometheus.Data {
		for _, sample := range series.Exemplars {
			if sample.Labels["trace_id"] == tr.id {
				exemplars[series.SeriesLabels["stage"]] = sample.Labels["span_id"]
			}
		}
	}
	return exemplars, nil
}

func waitForPrometheus(t *testing.T, query string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		var response struct {
			Status string
			Data   struct{ Result []json.RawMessage }
		}
		err := grafanaJSON(ctx, "prometheus/api/v1/query", url.Values{"query": {query}}, &response)
		if err == nil && response.Status == "success" && len(response.Data.Result) > 0 {
			t.Logf("Prometheus matched %s", query)
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("Prometheus query %q never matched (status %q, error %v)", query, response.Status, err)
		case <-ticker.C:
		}
	}
}

func grafanaJSON(ctx context.Context, path string, params url.Values, result any) error {
	endpoint := "http://" + localAddress("TODO_GRAFANA_PORT", "3000") + "/api/datasources/proxy/uid/" + path
	if len(params) != 0 {
		endpoint += "?" + params.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(result)
}

func localAddress(key, fallback string) string {
	port := os.Getenv(key)
	if port == "" {
		port = fallback
	}
	return "127.0.0.1:" + port
}
