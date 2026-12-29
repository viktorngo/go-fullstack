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
	smokeTopic  = "order.events"
	smokeDLQ    = "order.events.dlq"
	smokeGroup  = "boilerplate-smoke"
	smokeModule = "example.com/boilerplate-smoke/order"
	smokeSKU    = "SMOKE-DELIVERY"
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
	for _, database := range []string{DatabaseMySQL, DatabasePostgres} {
		t.Run("skeleton-stack-"+database, func(t *testing.T) {
			testSmokeSkeletonStack(t, ctx, cli, database)
		})
	}
	for _, framework := range []string{"react", "vue"} {
		t.Run(framework, func(t *testing.T) {
			testSmokeFrontend(t, ctx, cli, framework)
		})
	}
}

// TestSmokeSkeleton builds and tests the project without an example on each
// database. It needs network for Go modules but no Docker.
func TestSmokeSkeleton(t *testing.T) {
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	t.Setenv("GOWORK", "off")
	temp := t.TempDir()
	cli := filepath.Join(temp, "go-fullstack")
	buildSmokeCommand(t, ctx, repoRoot, "go", "build", "-o", cli, ".")
	for _, database := range []string{DatabaseMySQL, DatabasePostgres} {
		t.Run(database, func(t *testing.T) {
			testSmokeSkeleton(t, ctx, cli, database)
		})
	}
}

func testSmokeSkeleton(t *testing.T, ctx context.Context, cli, database string) {
	t.Helper()
	temp := t.TempDir()
	project := filepath.Join(temp, "skeleton")
	components := []string{"rest", "grpc", "consumer", "worker"}
	buildSmokeCommand(t, ctx, temp, cli, "new", "skeleton", "--module", "example.com/boilerplate-smoke/skeleton", "--components", strings.Join(components, ","), "--database", database)
	checkSmokeComponents(t, project, components)
	root, err := os.OpenRoot(project)
	smokeOK(t, err, "open generated project")
	defer root.Close()
	state, _, err := readManifest(root)
	smokeOK(t, err, "read generated manifest")
	if state.Example != exampleNone {
		t.Fatalf("default project example = %q, want %q", state.Example, exampleNone)
	}
	if state.Database != database {
		t.Fatalf("project database = %q, want %q", state.Database, database)
	}
	for _, name := range []string{"internal/biz/order.go", "internal/data/order.go", "internal/service/order.go", "api/order"} {
		if _, err := root.Stat(name); err == nil {
			t.Fatalf("default project contains Order path %s", name)
		}
	}
	buildSmokeCommand(t, ctx, project, "go", "build", "./...")
	buildSmokeCommand(t, ctx, project, "go", "test", "./...")
}

// testSmokeDelivery follows one order from REST through the outbox, Kafka and
// the consumer to its Temporal fulfillment workflow, on a REST-only project
// that later gains the consumer and worker with go-fullstack add.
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
	// The fixture's MySQL is a disposable container whose root has no password.
	dsn := "root@tcp(" + mysqlAddr + ")/order_smoke?parseTime=true&timeout=5s"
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
		"KRATOS_PAYMENT_SANDBOX=true",
	}
	stopREST := startSmokeServer(t, ctx, project, server, "rest", apiHealth, filepath.Join(temp, "rest-before.log"), config)
	var item struct {
		SKU       string `json:"sku"`
		Available int32  `json:"available"`
	}
	postSmokeFrontend(t, ctx, apiAddr, "/v1/inventory-items/"+smokeSKU+"/adjust", `{"sku":"`+smokeSKU+`","onHand":10,"unitPrice":"250"}`, &item)
	if item.SKU != smokeSKU || item.Available != 10 {
		t.Fatalf("AdjustStock returned %+v, want 10 available", item)
	}
	before := createSmokeOrder(t, ctx, apiAddr, "")
	// Without the consumer nothing relays the outbox: the PLACED event waits.
	checkSmokeSQL(t, ctx, db, before, 1)
	t.Logf("REST-only order %s saved to MySQL with its PLACED event in the outbox", before.ID)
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
	order := createSmokeOrder(t, ctx, apiAddr, traceID)
	checkSmokeSQL(t, ctx, db, order, 2)
	var eventID, eventType, traceparent string
	err = db.QueryRowContext(ctx, "SELECT event_id, event_type, JSON_UNQUOTE(JSON_EXTRACT(trace_headers, '$.traceparent')) FROM outbox WHERE aggregate_id = ?", order.ID).
		Scan(&eventID, &eventType, &traceparent)
	smokeOK(t, err, "read pending outbox event")
	if eventID == "" || eventType != "order.placed" || !strings.HasPrefix(traceparent, "00-"+traceID+"-") {
		t.Fatalf("wrong outbox event: id=%q type=%q traceparent=%q", eventID, eventType, traceparent)
	}
	t.Logf("REST saved order %s and outbox event %s before the consumer started", order.ID, eventID)

	startSmokeServer(t, ctx, project, server, "worker", workerHealth, filepath.Join(temp, "worker.log"), config)
	startSmokeServer(t, ctx, project, server, "consumer", consumerHealth, filepath.Join(temp, "consumer.log"), config)
	verifyCtx, finishVerify := context.WithTimeout(ctx, 2*time.Minute)
	defer finishVerify()
	waitSmokeOrderStatus(t, verifyCtx, apiAddr, order.ID, "ORDER_STATUS_RESERVED")
	var paid smokeOrder
	postSmokeFrontend(t, verifyCtx, apiAddr, "/v1/orders/"+order.ID+"/pay", `{"paymentReference":"sandbox:`+order.ID+`:`+order.Total+`"}`, &paid)
	if paid.Status != "ORDER_STATUS_PAID" {
		t.Fatalf("PayOrder returned %+v, want ORDER_STATUS_PAID", paid)
	}
	checkSmokeWorkflow(t, verifyCtx, temporalAddr, order.ID)
	waitSmokeOrderStatus(t, verifyCtx, apiAddr, order.ID, "ORDER_STATUS_FULFILLED")
	checkSmokeKafka(t, verifyCtx, kafka, admin, order, eventID, traceID)
	waitSmokeOutboxDrained(t, verifyCtx, db)
	t.Logf("order %s fulfilled; outbox drained and the reservation carried the original REST trace %s", order.ID, traceID)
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

// smokeComposeProject runs Docker Compose in dir under a unique project name.
// With an empty file Compose finds its files itself, which is the only way it
// also loads compose.override.yaml.
func smokeComposeProject(t *testing.T, dir, file string, env ...string) smokeCompose {
	t.Helper()
	project := "boilerplate-smoke-" + uuid.NewString()
	t.Logf("starting isolated Docker Compose project %s", project)
	compose := func(ctx context.Context, args ...string) (string, error) {
		global := []string{"compose", "-p", project}
		if file != "" {
			global = append(global, "-f", file)
		}
		cmd := exec.CommandContext(ctx, "docker", append(global, args...)...)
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

var smokeHTTP = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}

// createSmokeOrder places an order for two units of smokeSKU, continuing
// traceID when it is set.
func createSmokeOrder(t *testing.T, ctx context.Context, address, traceID string) smokeOrder {
	t.Helper()
	body := `{"lines":[{"sku":"` + smokeSKU + `","quantity":2}]}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+"/v1/orders/create", strings.NewReader(body))
	smokeOK(t, err, "build CreateOrder request")
	req.Header.Set("Content-Type", smokeProtoJSON)
	req.Header.Set("Accept", smokeProtoJSON)
	if traceID != "" {
		req.Header.Set("traceparent", "00-"+traceID+"-0123456789abcdef-01")
	}
	resp, err := smokeHTTP.Do(req)
	smokeOK(t, err, "call CreateOrder")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(resp.Body)
		t.Fatalf("CreateOrder returned %s: %s", resp.Status, detail)
	}
	var order smokeOrder
	smokeOK(t, json.NewDecoder(resp.Body).Decode(&order), "decode CreateOrder response")
	if _, err := uuid.Parse(order.ID); err != nil || order.Status != "ORDER_STATUS_PENDING" || order.Total != "500" {
		t.Fatalf("unexpected CreateOrder response: %+v", order)
	}
	return order
}

// waitSmokeOrderStatus polls GetOrder until the order reaches status.
func waitSmokeOrderStatus(t *testing.T, ctx context.Context, address, id, status string) {
	t.Helper()
	var last smokeOrder
	for {
		_, body := getSmokeFrontend(t, ctx, address, "/v1/orders/"+id, smokeProtoJSON)
		smokeOK(t, json.Unmarshal(body, &last), "decode GetOrder response")
		if last.Status == status {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("order %s did not reach %s: %v (last: %+v)", id, status, ctx.Err(), last)
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// checkSmokeSQL checks that MySQL holds order and that the outbox has pending
// rows waiting for the relay.
func checkSmokeSQL(t *testing.T, ctx context.Context, db *sql.DB, order smokeOrder, pending int) {
	t.Helper()
	var total int64
	smokeOK(t, db.QueryRowContext(ctx, "SELECT total FROM orders WHERE id = ?", order.ID).Scan(&total), "read saved order")
	var count int
	smokeOK(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count), "count outbox rows")
	if fmt.Sprint(total) != order.Total || count != pending {
		t.Fatalf("MySQL total %d, outbox rows %d; want %s and %d", total, count, order.Total, pending)
	}
}

// waitSmokeOutboxDrained waits until the relay has delivered every outbox row.
func waitSmokeOutboxDrained(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	for {
		var count int
		smokeOK(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM outbox").Scan(&count), "count outbox rows")
		if count == 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("outbox still holds %d rows: %v", count, ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// checkSmokeKafka reads order.events until it has seen the order's PLACED and
// RESERVED events. Both carry the REST trace: PLACED through the outbox row,
// RESERVED through the consumer, the workflow and its ReserveStock activity.
// The consumer must have committed past PLACED and the DLQ must stay empty.
func checkSmokeKafka(t *testing.T, ctx context.Context, kafka *kgo.Client, admin *kadm.Client, order smokeOrder, eventID, traceID string) {
	t.Helper()
	descriptor := smokeOrderEventDescriptor(t)
	var placed *kgo.Record
	seen := map[string]bool{}
	for !seen["order.placed"] || !seen["order.reserved"] {
		fetches := kafka.PollFetches(ctx)
		smokeOK(t, fetches.Err(), "read Kafka events")
		for _, record := range fetches.Records() {
			if string(record.Key) != order.ID {
				continue
			}
			event := dynamicpb.NewMessage(descriptor)
			smokeOK(t, proto.Unmarshal(record.Value, event), "decode Kafka OrderEvent")
			if got := event.Get(descriptor.Fields().ByName("order_id")).String(); got != order.ID {
				t.Fatalf("Kafka record keyed %s carries order %s", record.Key, got)
			}
			headers := make(map[string]string)
			for _, header := range record.Headers {
				headers[header.Key] = string(header.Value)
			}
			if headers["content-type"] != "application/x-protobuf" {
				t.Fatalf("unexpected Kafka headers: %v", headers)
			}
			typ := headers["event-type"]
			if typ == "order.placed" || typ == "order.reserved" {
				if !strings.HasPrefix(headers["traceparent"], "00-"+traceID+"-") {
					t.Fatalf("%s record does not continue trace %s: %v", typ, traceID, headers)
				}
			}
			if typ == "order.placed" {
				if headers["event-id"] != eventID {
					t.Fatalf("PLACED record event-id %q, want %q", headers["event-id"], eventID)
				}
				placed = record
			}
			seen[typ] = true
		}
	}
	for {
		offsets, err := admin.FetchOffsets(ctx, smokeGroup)
		response, exists := offsets.Lookup(smokeTopic, placed.Partition)
		if err == nil && exists && response.Err == nil && response.At > placed.Offset {
			t.Logf("Kafka partition %d carried PLACED event %s at offset %d; consumer committed %d", placed.Partition, eventID, placed.Offset, response.At)
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("consumer did not commit past Kafka offset %d: %v (last response: %+v, error: %v)", placed.Offset, ctx.Err(), response, err)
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

// checkSmokeWorkflow waits for the order's fulfillment workflow, whose id is
// the order id, and checks that it reserved the stock and fulfilled the order.
func checkSmokeWorkflow(t *testing.T, ctx context.Context, address, orderID string) {
	t.Helper()
	temporal, err := client.DialContext(ctx, client.Options{HostPort: address})
	smokeOK(t, err, "dial Temporal")
	defer temporal.Close()
	workflow := temporal.GetWorkflow(ctx, orderID, "")
	smokeOK(t, workflow.Get(ctx, nil), fmt.Sprintf("wait for Temporal workflow %s", orderID))
	history := temporal.GetWorkflowHistory(ctx, orderID, workflow.GetRunID(), false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
	var activities []string
	var completed int
	var workflowDone bool
	for history.HasNext() {
		event, err := history.Next()
		smokeOK(t, err, "read Temporal history")
		if attrs := event.GetActivityTaskScheduledEventAttributes(); attrs != nil {
			activities = append(activities, attrs.GetActivityType().GetName())
		}
		if event.GetActivityTaskCompletedEventAttributes() != nil {
			completed++
		}
		workflowDone = workflowDone || event.GetWorkflowExecutionCompletedEventAttributes() != nil
	}
	if !slices.Contains(activities, "ReserveStock") || !slices.Contains(activities, "FulfillOrder") || completed != len(activities) || !workflowDone {
		t.Fatalf("Temporal workflow %s: activities %v (%d completed), workflow completed=%t", orderID, activities, completed, workflowDone)
	}
	t.Logf("Temporal workflow %s completed activities %v", orderID, activities)
}

func smokeOK(t *testing.T, err error, operation string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", operation, err)
	}
}

// smokeOrderEventDescriptor describes the fields of order.v1.OrderEvent the
// smoke test reads. scaffold/base has no Order API package, so the generated
// project's wire format is decoded against this subset; other fields stay
// unknown.
func smokeOrderEventDescriptor(t *testing.T) protoreflect.MessageDescriptor {
	t.Helper()
	str := descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum()
	optional := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum()
	file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
		Name:    proto.String("smoke/order_event.proto"),
		Package: proto.String("order.v1"),
		Syntax:  proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("OrderEvent"), Field: []*descriptorpb.FieldDescriptorProto{
				{Name: proto.String("order_id"), JsonName: proto.String("orderId"), Number: proto.Int32(2), Type: str, Label: optional},
			}},
		},
	}, nil)
	smokeOK(t, err, "build the OrderEvent descriptor")
	return file.Messages().ByName("OrderEvent")
}
