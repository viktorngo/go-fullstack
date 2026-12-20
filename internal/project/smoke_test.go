//go:build boilerplate_e2e

package project

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

const (
	smokeTopic  = "todo.events"
	smokeDLQ    = "todo.events.dlq"
	smokeGroup  = "boilerplate-smoke"
	smokeModule = "example.com/boilerplate-smoke/todo"
)

func TestSmokeBoilerplate(t *testing.T) {
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	t.Setenv("GOWORK", "off")
	cli := filepath.Join(t.TempDir(), "go-fullstack")
	buildSmokeCommand(t, ctx, repoRoot, "go", "build", "-o", cli, ".")
	t.Run("delivery", func(t *testing.T) {
		testSmokeDelivery(t, ctx, cli)
	})
	t.Run("skeleton-react", func(t *testing.T) {
		testSmokeSkeletonFrontend(t, ctx, cli)
	})
	for _, framework := range []string{"react", "vue"} {
		t.Run(framework, func(t *testing.T) {
			testSmokeFrontend(t, ctx, cli, framework)
		})
	}
}

// TestSmokeSkeleton builds and tests the default project, which has no Todo
// example. It needs network for Go modules but no Docker.
func TestSmokeSkeleton(t *testing.T) {
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	t.Setenv("GOWORK", "off")
	temp := t.TempDir()
	cli := filepath.Join(temp, "go-fullstack")
	buildSmokeCommand(t, ctx, repoRoot, "go", "build", "-o", cli, ".")
	project := filepath.Join(temp, "skeleton")
	components := []string{"rest", "grpc", "consumer", "worker"}
	buildSmokeCommand(t, ctx, temp, cli, "new", "skeleton", "--module", "example.com/boilerplate-smoke/skeleton", "--components", strings.Join(components, ","))
	checkSmokeComponents(t, project, components)
	root, err := os.OpenRoot(project)
	smokeOK(t, err, "open generated project")
	defer root.Close()
	state, _, err := readManifest(root)
	smokeOK(t, err, "read generated manifest")
	if state.Example != exampleNone {
		t.Fatalf("default project example = %q, want %q", state.Example, exampleNone)
	}
	for _, name := range []string{"internal/biz/todo.go", "internal/data/todo.go", "internal/service/todo.go", "api/todo"} {
		if _, err := root.Stat(name); err == nil {
			t.Fatalf("default project contains Todo path %s", name)
		}
	}
	buildSmokeCommand(t, ctx, project, "go", "build", "./...")
	buildSmokeCommand(t, ctx, project, "go", "test", "./...")
}

func testSmokeDelivery(t *testing.T, ctx context.Context, cli string) {
	t.Helper()
	temp := t.TempDir()
	project := filepath.Join(temp, "example")
	server := filepath.Join(temp, "server")
	buildSmokeCommand(t, ctx, temp, cli, "new", "example", "--module", smokeModule, "--components", "rest", "--example", "order")
	checkSmokeComponents(t, project, []string{"rest"})
	buildSmokeCommand(t, ctx, project, "go", "build", "-o", server, "./cmd/server")

	ports := smokeAddresses(t, 5)
	kafkaAddr, apiAddr, apiHealth, consumerHealth, workerHealth := ports[0], ports[1], ports[2], ports[3], ports[4]
	mysqlAddr, temporalAddr := startSmokeStack(t, ctx, project, kafkaAddr)
	dsn := "todo:smoke-todo@tcp(" + mysqlAddr + ")/todo?parseTime=true&timeout=5s"
	db, err := sql.Open("mysql", dsn)
	smokeOK(t, err, "open test MySQL")
	t.Cleanup(func() { db.Close() })
	kafka, err := kgo.NewClient(
		kgo.SeedBrokers(kafkaAddr),
		kgo.ConsumeTopics(smokeTopic),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	smokeOK(t, err, "create Kafka probe")
	t.Cleanup(kafka.Close)
	admin := kadm.NewClient(kafka)
	setupCtx, finishSetup := context.WithTimeout(ctx, 30*time.Second)
	topics, err := admin.CreateTopics(setupCtx, 3, 1, nil, smokeTopic, smokeDLQ)
	finishSetup()
	smokeOK(t, err, "create Kafka topics")
	smokeOK(t, topics.Error(), "create Kafka topics")

	// Use the generated config loader so app modes exercise their normal wiring.
	override := filepath.Join(project, "configs", "zz-smoke.yaml")
	overrideContent := []byte("server:\n  health_addr: ${HEALTH_ADDR}\n")
	smokeOK(t, os.WriteFile(override, overrideContent, 0644), "write test config")
	config := []string{
		"KRATOS_DATABASE_SOURCE=" + dsn, "KRATOS_HTTP_ADDR=" + apiAddr,
		"KRATOS_KAFKA_BROKERS=" + kafkaAddr, "KRATOS_KAFKA_GROUP=" + smokeGroup,
		"KRATOS_TEMPORAL_HOST_PORT=" + temporalAddr, "KRATOS_TEMPORAL_TASK_QUEUE=" + smokeGroup,
		"KRATOS_TODO_REMINDER_DELAY=1s",
	}
	stopREST := startSmokeServer(t, ctx, project, server, "rest", apiHealth, filepath.Join(temp, "rest-before.log"), config)
	before := createSmokeTodo(t, ctx, apiAddr, "REST before add", "application/json", "")
	checkSmokeSQL(t, ctx, db, before, 0)
	t.Logf("REST-only Todo %s saved to MySQL with an empty outbox", before.ID)
	stopREST()

	buildSmokeCommand(t, ctx, project, cli, "add", "consumer", "worker")
	checkSmokeComponents(t, project, []string{"rest", "consumer", "worker"})
	current, err := os.ReadFile(override)
	smokeOK(t, err, "read test config after add")
	if !bytes.Equal(current, overrideContent) {
		t.Fatal("go-fullstack add changed existing config")
	}
	buildSmokeCommand(t, ctx, project, "go", "build", "-o", server, "./cmd/server")
	startSmokeServer(t, ctx, project, server, "rest", apiHealth, filepath.Join(temp, "rest-after.log"), config)

	traceID := strings.ReplaceAll(uuid.NewString(), "-", "")
	todo := createSmokeTodo(t, ctx, apiAddr, "REST through Kafka to Temporal", "application/json", traceID)
	checkSmokeSQL(t, ctx, db, todo, 1)
	var eventID, eventType, traceparent string
	err = db.QueryRowContext(ctx, "SELECT event_id, event_type, JSON_UNQUOTE(JSON_EXTRACT(trace_headers, '$.traceparent')) FROM todo_outbox WHERE todo_id = ?", todo.ID).
		Scan(&eventID, &eventType, &traceparent)
	smokeOK(t, err, "read pending outbox event")
	if eventID == "" || eventType != "todo.created" || !strings.HasPrefix(traceparent, "00-"+traceID+"-") {
		t.Fatalf("wrong outbox event: id=%q type=%q traceparent=%q", eventID, eventType, traceparent)
	}
	t.Logf("REST saved Todo %s and outbox event %s before the consumer started", todo.ID, eventID)

	workerLog := filepath.Join(temp, "worker.log")
	startSmokeServer(t, ctx, project, server, "worker", workerHealth, workerLog, config)
	startSmokeServer(t, ctx, project, server, "consumer", consumerHealth, filepath.Join(temp, "consumer.log"), config)
	verifyCtx, finishVerify := context.WithTimeout(ctx, time.Minute)
	defer finishVerify()
	checkSmokeKafka(t, verifyCtx, kafka, admin, todo, eventID, traceID)
	checkSmokeWorkflow(t, verifyCtx, temporalAddr, todo.ID)
	checkSmokeSQL(t, verifyCtx, db, todo, 0)
	logs, err := os.ReadFile(workerLog)
	smokeOK(t, err, "read worker log")
	if !slices.ContainsFunc(strings.Split(string(logs), "\n"), func(line string) bool {
		return strings.Contains(line, `msg="todo reminder"`) && strings.Contains(line, "todo_id="+todo.ID) &&
			strings.Contains(line, "trace_id="+traceID)
	}) {
		t.Fatalf("worker log has no reminder for Todo %s with trace %s", todo.ID, traceID)
	}
	t.Logf("outbox drained and reminder logged with the original REST trace %s", traceID)
}

func checkSmokeComponents(t *testing.T, project string, want []string) {
	t.Helper()
	root, err := os.OpenRoot(project)
	smokeOK(t, err, "open generated project")
	defer root.Close()
	state, _, err := readManifest(root)
	smokeOK(t, err, "read generated manifest")
	if !slices.Equal(state.Components, want) {
		t.Fatalf("installed components %v, want %v", state.Components, want)
	}
	t.Logf("installed components: %s", strings.Join(state.Components, ", "))
}

func smokeAddresses(t *testing.T, count int) []string {
	t.Helper()
	addresses := make([]string, 0, count)
	for range count {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		smokeOK(t, err, "allocate local port")
		defer listener.Close()
		addresses = append(addresses, listener.Addr().String())
	}
	return addresses
}

func startSmokeStack(t *testing.T, ctx context.Context, project, kafkaAddr string) (mysql, temporal string) {
	t.Helper()
	fixture, err := filepath.Abs("testdata/smoke.compose.yaml")
	smokeOK(t, err, "locate Compose fixture")
	_, port, err := net.SplitHostPort(kafkaAddr)
	smokeOK(t, err, "get Kafka port")
	compose := smokeComposeProject(t, project, fixture, "SMOKE_KAFKA_PORT="+port, "SMOKE_PROJECT_DIR="+project)
	upCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	if output, err := compose(upCtx, "up", "-d", "--wait", "--wait-timeout", "100", "mysql", "kafka", "temporal"); err != nil {
		t.Fatalf("start MySQL, Kafka and Temporal: %v\n%s", err, output)
	}
	if output, err := compose(upCtx, "run", "--rm", "migrate"); err != nil {
		t.Fatalf("apply migrations: %v\n%s", err, output)
	}
	mysql, err = compose(upCtx, "port", "mysql", "3306")
	smokeOK(t, err, "read MySQL address")
	temporal, err = compose(upCtx, "port", "temporal", "7233")
	smokeOK(t, err, "read Temporal address")
	return mysql, temporal
}

type smokeCompose func(context.Context, ...string) (string, error)

func smokeComposeProject(t *testing.T, dir, file string, env ...string) smokeCompose {
	t.Helper()
	project := "boilerplate-smoke-" + uuid.NewString()
	t.Logf("starting isolated Docker Compose project %s", project)
	compose := func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-p", project, "-f", file}, args...)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), env...)
		output, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(output)), err
	}
	t.Cleanup(func() {
		if t.Failed() {
			logCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			logs, _ := compose(logCtx, "logs", "--no-color", "--tail", "60")
			cancel()
			t.Logf("Docker Compose logs:\n%s", logs)
		}
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		if output, err := compose(cleanupCtx, "down", "--volumes", "--rmi", "local", "--timeout", "10"); err != nil {
			t.Errorf("clean up Compose project %s: %v\n%s", project, err, output)
		}
	})
	return compose
}

func buildSmokeCommand(t *testing.T, ctx context.Context, dir, name string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", filepath.Base(name), strings.Join(args, " "), err, output)
	}
	if len(output) != 0 {
		t.Logf("%s", bytes.TrimSpace(output))
	}
}

func startSmokeServer(t *testing.T, ctx context.Context, project, binary, mode, health, logPath string, config []string) func() {
	t.Helper()
	file, err := os.Create(logPath)
	smokeOK(t, err, "open "+mode+" log")
	cmd := exec.Command(binary, mode)
	cmd.Dir = project
	cmd.Stdout, cmd.Stderr = file, file
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "KRATOS") || strings.HasPrefix(entry, "OTEL_")
	})
	cmd.Env = append(cmd.Env, config...)
	cmd.Env = append(cmd.Env, "KRATOS_HEALTH_ADDR="+health)
	err = cmd.Start()
	file.Close()
	smokeOK(t, err, "start "+mode)
	done := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(done)
	}()
	stop := sync.OnceFunc(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if waitErr != nil {
			t.Errorf("%s exited: %v", mode, waitErr)
		}
	})
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			contents, _ := os.ReadFile(logPath)
			t.Logf("%s:\n%s", filepath.Base(logPath), contents)
		}
	})
	readyCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(readyCtx, http.MethodGet, "http://"+health+"/readyz", nil)
		smokeOK(t, err, "build readiness request")
		resp, err := smokeHTTP.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return stop
			}
		}
		select {
		case <-done:
			t.Fatalf("%s exited before becoming ready: %v", mode, waitErr)
		case <-readyCtx.Done():
			t.Fatalf("%s did not become ready at %s: %v", mode, health, readyCtx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}

type smokeTodo struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

var smokeHTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}

func createSmokeTodo(t *testing.T, ctx context.Context, address, title, mediaType, traceID string) smokeTodo {
	t.Helper()
	body, err := json.Marshal(smokeTodo{Title: title})
	smokeOK(t, err, "encode CreateTodo request")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+"/v1/todos/create", bytes.NewReader(body))
	smokeOK(t, err, "build CreateTodo request")
	req.Header.Set("Content-Type", mediaType)
	req.Header.Set("Accept", mediaType)
	if traceID != "" {
		req.Header.Set("traceparent", "00-"+traceID+"-0123456789abcdef-01")
	}
	resp, err := smokeHTTP.Do(req)
	smokeOK(t, err, "call CreateTodo")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(resp.Body)
		t.Fatalf("CreateTodo returned %s: %s", resp.Status, detail)
	}
	var todo smokeTodo
	smokeOK(t, json.NewDecoder(resp.Body).Decode(&todo), "decode CreateTodo response")
	if _, err := uuid.Parse(todo.ID); err != nil || todo.Title != title {
		t.Fatalf("unexpected CreateTodo response: %+v", todo)
	}
	return todo
}

func checkSmokeSQL(t *testing.T, ctx context.Context, db *sql.DB, todo smokeTodo, pending int) {
	t.Helper()
	var title string
	smokeOK(t, db.QueryRowContext(ctx, "SELECT title FROM todos WHERE id = ?", todo.ID).Scan(&title), "read saved Todo")
	var count int
	smokeOK(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM todo_outbox").Scan(&count), "count outbox rows")
	if title != todo.Title || count != pending {
		t.Fatalf("MySQL title %q, outbox rows %d; want %q and %d", title, count, todo.Title, pending)
	}
}

func checkSmokeKafka(t *testing.T, ctx context.Context, kafka *kgo.Client, admin *kadm.Client, todo smokeTodo, eventID, traceID string) {
	t.Helper()
	fetches := kafka.PollRecords(ctx, 1)
	smokeOK(t, fetches.Err(), "read Kafka event")
	records := fetches.Records()
	if len(records) != 1 {
		t.Fatalf("Kafka event count %d, want 1", len(records))
	}
	record := records[0]
	event := dynamicpb.NewMessage(smokeTodoEventDescriptor(t))
	smokeOK(t, proto.Unmarshal(record.Value, event), "decode Kafka TodoEvent")
	fields := event.Descriptor().Fields()
	item := event.Get(fields.ByName("todo")).Message()
	itemFields := item.Descriptor().Fields()
	if string(record.Key) != todo.ID || item.Get(itemFields.ByName("id")).String() != todo.ID ||
		item.Get(itemFields.ByName("title")).String() != todo.Title || event.Get(fields.ByName("action")).String() != "created" {
		t.Fatalf("unexpected Kafka message: key=%q event=%v", record.Key, event)
	}
	headers := make(map[string]string)
	for _, header := range record.Headers {
		headers[header.Key] = string(header.Value)
	}
	if headers["event-id"] != eventID || headers["event-type"] != "todo.created" || headers["content-type"] != "application/x-protobuf" ||
		!strings.HasPrefix(headers["traceparent"], "00-"+traceID+"-") {
		t.Fatalf("unexpected Kafka headers: %v", headers)
	}
	for {
		offsets, err := admin.FetchOffsets(ctx, smokeGroup)
		response, exists := offsets.Lookup(smokeTopic, record.Partition)
		if err == nil && exists && response.Err == nil && response.At == record.Offset+1 {
			t.Logf("Kafka partition %d carried event %s at offset %d; consumer committed %d", record.Partition, eventID, record.Offset, response.At)
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("consumer did not commit Kafka offset %d: %v (last response: %+v, error: %v)", record.Offset+1, ctx.Err(), response, err)
		case <-time.After(250 * time.Millisecond):
		}
	}
	dlq, err := admin.ListEndOffsets(ctx, smokeDLQ)
	smokeOK(t, err, "read DLQ offsets")
	smokeOK(t, dlq.Error(), "read DLQ offsets")
	if len(dlq[smokeDLQ]) != 3 {
		t.Fatalf("expected a 3-partition DLQ, got %v", dlq)
	}
	dlq.Each(func(offset kadm.ListedOffset) {
		if offset.Offset != 0 {
			t.Errorf("DLQ partition %d has end offset %d, want 0", offset.Partition, offset.Offset)
		}
	})
}

func checkSmokeWorkflow(t *testing.T, ctx context.Context, address, todoID string) {
	t.Helper()
	temporal, err := client.DialContext(ctx, client.Options{HostPort: address})
	smokeOK(t, err, "dial Temporal")
	defer temporal.Close()
	workflowID := "todo-reminder-" + todoID
	workflow := temporal.GetWorkflow(ctx, workflowID, "")
	smokeOK(t, workflow.Get(ctx, nil), fmt.Sprintf("wait for Temporal workflow %s", workflowID))
	history := temporal.GetWorkflowHistory(ctx, workflowID, workflow.GetRunID(), false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	var activityName string
	var activityDone, workflowDone bool
	for history.HasNext() {
		event, err := history.Next()
		smokeOK(t, err, "read Temporal history")
		if attrs := event.GetActivityTaskScheduledEventAttributes(); attrs != nil {
			activityName = attrs.GetActivityType().GetName()
		}
		activityDone = activityDone || event.GetActivityTaskCompletedEventAttributes() != nil
		workflowDone = workflowDone || event.GetWorkflowExecutionCompletedEventAttributes() != nil
	}
	if activityName != "SendTodoReminder" || !activityDone || !workflowDone {
		t.Fatalf("Temporal workflow %s: activity %q completed=%t, workflow completed=%t", workflowID, activityName, activityDone, workflowDone)
	}
	t.Logf("Temporal workflow %s and activity %s completed", workflowID, activityName)
}

func smokeOK(t *testing.T, err error, operation string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", operation, err)
	}
}

// smokeTodoEventDescriptor describes the fields of todo.v1.TodoEvent the smoke
// test reads. scaffold/base has no Todo API package, so the generated project's
// wire format is decoded against this subset; other fields stay unknown.
func smokeTodoEventDescriptor(t *testing.T) protoreflect.MessageDescriptor {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	msg := descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	optional := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:    proto.String("smoke/todo_event.proto"),
		Package: proto.String("todo.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Todo"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("id"), JsonName: proto.String("id"), Number: proto.Int32(1), Type: str, Label: optional},
				{Name: proto.String("title"), JsonName: proto.String("title"), Number: proto.Int32(2), Type: str, Label: optional},
			}},
			{Name: proto.String("TodoEvent"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("action"), JsonName: proto.String("action"), Number: proto.Int32(1), Type: str, Label: optional},
				{Name: proto.String("todo"), JsonName: proto.String("todo"), Number: proto.Int32(2), Type: msg, Label: optional, TypeName: proto.String(".todo.v1.Todo")},
			}},
		},
	}, nil)
	smokeOK(t, err, "build the TodoEvent descriptor")
	return file.Messages().ByName("TodoEvent")
}
