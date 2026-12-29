package project

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// hunk names a block of lines that only one side of a skeleton pair has. The
// block starts at the line whose trimmed text equals first and ends at the next
// line whose trimmed text equals last (inclusive) or before (exclusive). With
// neither set, the hunk is every line whose trimmed text equals first (at least
// one). A block's first line must be unique in the file so the allow-list cannot
// match by accident. Blank lines are ignored.
type hunk struct {
	first, last, before string
}

// driftRule describes why a skeleton variant differs from the file it was
// copied from. Every other line must match, so an edit to the real file shows
// up here until the skeleton copy follows it.
type driftRule struct {
	// replace maps skeleton text to the real file's text (placeholders,
	// metric prefixes, scope names). Each pair must occur in the skeleton.
	replace [][2]string
	// realOnly and skeletonOnly are the blocks only one side has.
	realOnly, skeletonOnly []hunk
}

// skeletonDrift covers every example-free file that is a copy of an order
// overlay file with the example parts cut out. The key is the generated path; driftPair finds the
// two files.
var skeletonDrift = map[string]driftRule{
	"cmd/server/components/rest/app.go": {
		// The example's readiness checks the order schema; the skeleton pings
		// the database.
		replace: [][2]string{{"data.Readiness(d)", "data.OrderReadiness(d)"}},
	},
	"cmd/server/components/grpc/app.go": {
		replace: [][2]string{{"data.Readiness(d)", "data.OrderReadiness(d)"}},
	},
	"cmd/server/components/worker/app.go": {
		replace: [][2]string{{"data.Readiness(d)", "data.OrderReadiness(d)"}},
	},
	"cmd/server/components/consumer/app.go": {
		// The example also runs its outbox relay next to the consumer.
		replace: [][2]string{
			{"ks *kafka.Server) *kratos.App {", "ks *kafka.Server, relay *data.OrderOutboxRelay) *kratos.App {"},
			{"data.Readiness(d), ks.Ready), ks)", "data.OrderReadiness(d), ks.Ready, relay.Ready), ks, relay)"},
		},
	},
	"cmd/server/components/consumer/security_test.go": {
		// The example always opens its database; the skeleton may have none.
		replace: [][2]string{{"&conf.Data{},", `&conf.Data{Database: &conf.Data_Database{Driver: "mysql", Source: "app@tcp(127.0.0.1:1)/app"}},`}},
	},
	"cmd/server/components/worker/wire.go": {
		// The example lists its constructors; the skeleton uses the layer sets.
		realOnly:     []hunk{{first: "data.NewData,", last: "service.NewOrderActivities,"}},
		skeletonOnly: []hunk{{first: "// Each layer exports a ProviderSet; register new constructors there.", last: "wire.NewSet(data.ProviderSet, biz.ProviderSet, service.ProviderSet),"}},
	},
	"cmd/server/components/cronjob/app.go": {
		// The example's job recovers stale orders; the skeleton's is a placeholder.
		replace: [][2]string{
			{"\t\"github.com/viktorngo/go-fullstack/internal/biz\"\n\t\"github.com/viktorngo/go-fullstack/internal/observability\"\n",
				"\t\"github.com/viktorngo/go-fullstack/internal/observability\"\n\t\"github.com/viktorngo/go-fullstack/internal/service\"\n"},
			{"job *biz.MaintenanceUsecase)", "job *service.OrderRecoveryJob)"},
			{`"maintenance", job.Run)`, `"recover_stale_orders", job.RecoverStaleOrders)`},
		},
	},
	"cmd/server/components/cronjob/wire.go": {
		replace: [][2]string{{"panic(wire.Build(biz.NewMaintenanceUsecase, newCronjobApp))", "panic(wire.Build("}},
		realOnly: []hunk{
			{first: `"github.com/viktorngo/go-fullstack/internal/data"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: "data.NewData,", last: "))"},
		},
	},
	"cmd/server/components/consumer/wire.go": {
		realOnly: []hunk{
			{first: "data.NewData,", last: "service.NewOrderEventHandler,"},
			{first: "data.NewOrderOutboxRelay,"},
		},
		skeletonOnly: []hunk{{first: "// Each layer exports a ProviderSet; register new constructors there.", last: "wire.NewSet(data.ProviderSet, biz.ProviderSet, service.ProviderSet),"}},
	},
	"internal/conf/conf.proto": {
		// The removed Todo example's field names stay reserved, like their
		// numbers, so a later field never reuses them.
		replace: [][2]string{
			{"// Task queue workflows run on", "// Task queue the order workflows run on"},
		},
		realOnly: []hunk{
			{first: `reserved "todo_events_topic";`},
			{first: "// Topic carrying order events, consumed by OrderEventHandler: each", last: "string order_events_topic = 8;"},
			{first: "// Cronjob configures the one-shot jobs of the cronjob mode. The schedule", last: "}"},
			{first: "Cronjob cronjob = 7;"},
			{first: "// Topic the order outbox relay delivers order.v1.OrderEvent records to,", last: "string order_events_topic = 3;"},
			{first: "reserved 4;"},
			{first: `reserved "reminder_delay";`},
			{first: "// How long the fulfillment workflow of a reserved order waits for", last: "google.protobuf.Duration payment_timeout = 5;"},
			{first: "// Payment configures the gateway PayOrder confirms payments with.", last: "}"},
			{first: "Payment payment = 5;"},
			{first: "// How often WatchOrder reads a watched order. Defaults to 2 seconds.", last: "google.protobuf.Duration order_watch_interval = 4;"},
		},
	},
	// The example registers its constructors in the layer sets.
	"internal/biz/biz.go": {
		replace: [][2]string{{"wire.NewSet()", "wire.NewSet(NewOrderUsecase, NewInventoryUsecase)"}},
	},
	"internal/service/service.go": {
		replace: [][2]string{{"wire.NewSet()", "wire.NewSet(NewOrderService, NewInventoryService)"}},
	},
	"internal/data/providers.go": {
		realOnly: []hunk{{first: "NewOrderRepo,", last: "NewInventoryRepo,"}, {first: "NewOrderEventPublisher,", last: "NewPaymentGateway,"}},
	},
	"internal/observability/operation.go": {
		replace: [][2]string{
			{`otel.Meter("{{SERVICE_NAME}}")`, `otel.Meter("order-service")`},
			{`"operation.duration"`, `"order.operation.duration"`},
		},
	},
	"internal/transport/kafka/metrics.go": {
		replace: [][2]string{
			{`otel.Meter("{{SERVICE_NAME}}")`, `otel.Meter("order-service")`},
			{`"kafka.`, `"order.kafka.`},
		},
	},
	"internal/server/grpc.go": {
		replace: [][2]string{
			{
				"NewGRPCServer(c *conf.Server, auth *OAuth2Authorizer)",
				"NewGRPCServer(c *conf.Server, orders *service.OrderService, inventory *service.InventoryService, auth *OAuth2Authorizer)",
			},
			// The example gives requests without OAuth2 its local caller.
			{"recoverMiddleware, auth.middleware, requireFields)", "recoverMiddleware, auth.middleware, localCaller(auth), requireFields)"},
			{"recoverMiddleware, auth.middleware,\n", "recoverMiddleware, auth.middleware, localCaller(auth),\n"},
		},
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: "orderv1.RegisterOrderServiceServer(srv, orders)", last: "orderv1.RegisterInventoryServiceServer(srv, inventory)"},
		},
		skeletonOnly: []hunk{{first: "// Register generated gRPC services here: v1.Register<Resource>ServiceServer(srv, svc)."}},
	},
	"internal/server/http.go": {
		replace: [][2]string{{
			"NewHTTPServer(c *conf.Server, auth *OAuth2Authorizer)",
			"NewHTTPServer(c *conf.Server, orders *service.OrderService, inventory *service.InventoryService, auth *OAuth2Authorizer)",
		}},
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: "orderv1.RegisterOrderServiceHTTPServer(srv.Server, orders)", last: "orderv1.RegisterInventoryServiceHTTPServer(srv.Server, inventory)"},
			{first: "localCaller(auth),"},
		},
		skeletonOnly: []hunk{{
			first: "// Register generated HTTP services here: v1.Register<Resource>ServiceHTTPServer(srv.Server, svc).",
			last:  "// Bind bidirectional streaming methods first with registerBoundedWebSocket.",
		}},
	},
	"internal/server/http_test.go": {
		// The skeleton keeps the transport tests; the example adds a payload
		// limit test on its inventory service.
		replace: [][2]string{{`"application/yaml", "openapi:"},`, `"application/yaml", "/v1/orders/list:"},`}},
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: "// payloadInventoryService counts the AdjustStock calls that reach it.", before: "func TestWebSocketPayloadLimit(t *testing.T) {"},
		},
	},
	"internal/server/kafka.go": {
		replace: [][2]string{
			{"// NewKafkaServer creates the consumer server. It registers no handler yet.", "// NewKafkaServer creates the consumer server and registers topic handlers."},
			{"NewKafkaServer(c *conf.Server, logger *slog.Logger)", "NewKafkaServer(c *conf.Server, logger *slog.Logger, orderEvents *service.OrderEventHandler)"},
			{"// Register topic handlers here: srv.Handle(topic, handler.Handle<Event>).", "srv.Handle(kc.GetOrderEventsTopic(), orderEvents.HandleOrderEvent)"},
		},
		realOnly: []hunk{{first: `"github.com/viktorngo/go-fullstack/internal/service"`}},
	},
	"internal/server/temporal.go": {
		replace: [][2]string{
			{"// NewTemporalServer creates the workflow worker. It registers no workflow or", "// NewTemporalServer creates the workflow worker and registers workflows and"},
			{"// activity yet.", "// activities."},
			{"NewTemporalServer(c *conf.Server, tc client.Client)", "NewTemporalServer(c *conf.Server, tc client.Client, orderActivities *service.OrderActivities)"},
		},
		realOnly: []hunk{
			{first: `"github.com/viktorngo/go-fullstack/internal/biz"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: `"go.temporal.io/sdk/workflow"`},
			{first: "srv.RegisterWorkflowWithOptions(service.OrderFulfillmentWorkflow, workflow.RegisterOptions{", last: "srv.RegisterActivity(orderActivities)"},
		},
		skeletonOnly: []hunk{{first: "// Register workflows and activities here: srv.RegisterWorkflowWithOptions(...), srv.RegisterActivity(...)."}},
	},
	"internal/server/oauth2.go": {
		// Security code: only the example's scope table differs.
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: "case orderv1.OrderService_GetOrder_FullMethodName, orderv1.OrderService_ListOrders_FullMethodName, orderv1.OrderService_WatchOrder_FullMethodName:", last: `return "inventory.write"`},
		},
		skeletonOnly: []hunk{{first: "// Map each operation to the scope your project defines, e.g.", last: "// An operation without a scope is rejected for every token."}},
	},
	"internal/service/caller.go": {
		// The example adds its admin scope, the caller of requests without
		// OAuth2 and the check that a handler has a customer to run for.
		replace: [][2]string{
			{"// Subject is the token subject: the user or client the token was issued for.",
				"// Subject is the token subject. It is the customer_id of the orders the\n\t// caller places and the only customer whose orders it may see."},
			{"put in ctx. There is none\n// while OAuth2 is off.\n", "put in ctx.\n"},
		},
		realOnly: []hunk{
			{first: `"strings"`},
			{first: `"github.com/go-kratos/kratos/v3/errors"`},
			{first: "// OrdersAdminScope lets a caller see and cancel the orders of every", last: `const OrdersAdminScope = "orders.admin"`},
			{first: "// LocalCaller is the caller of every request when OAuth2 is disabled: one", last: `var LocalCaller = Caller{Subject: "local-customer"}`},
			{first: "// errCallerRequired means the server set no caller with a subject. The", before: "// CallerFromContext returns the caller the server put in ctx."},
		},
	},
	"configs/consumer.yaml": {
		replace: [][2]string{
			{"${KAFKA_GROUP:{{SERVICE_NAME}}-consumer}", "${KAFKA_GROUP:order-consumer}"},
			// The order example retries longer, within one poll (see the comment there).
			{"max_retries: 3", "max_retries: 4"},
			{"retry_backoff: 0.2s", "retry_backoff: 1s"},
		},
		realOnly: []hunk{
			{first: "# Retries must end inside one poll's processing budget, 3/4 of the group", last: "# reserved (a no-op); events other than PLACED are ignored."},
			{first: "order_events_topic: ${KAFKA_ORDER_EVENTS_TOPIC:order.events}"},
			{first: "# The consumer starts the fulfillment workflow of each placed order on", last: "task_queue: ${TEMPORAL_TASK_QUEUE:orders}"},
		},
	},
	"configs/worker.yaml": {
		replace: [][2]string{{"${TEMPORAL_TASK_QUEUE:{{SERVICE_NAME}}}", "${TEMPORAL_TASK_QUEUE:orders}"}},
	},
	"Makefile": {
		// make api is a no-op until the first proto exists.
		skeletonOnly: []hunk{
			{first: "# The project ships without proto files, so there is nothing to generate yet.", last: "# README.md (Add your first resource) has their content."},
			{first: "@if [ -f buf.api.yaml ] && [ -f buf.gen.yaml ]; then \\", last: "fi"},
		},
		realOnly: []hunk{
			{first: "buf generate --config buf.api.yaml --template buf.gen.yaml"},
			// The order outbox tests need a database and a variable of their own.
			{first: `@docker compose exec -T mysql sh -c 'MYSQL_PWD="$$MYSQL_ROOT_PASSWORD" mysql -uroot -e "DROP DATABASE IF EXISTS order_test; CREATE DATABASE order_test"'`},
			{first: `export ORDER_OUTBOX_TEST_MYSQL_DSN="root:$$password@tcp($$address)/order_test?parseTime=true&timeout=5s" && \`},
		},
	},
	".gitlab-ci.yml": {
		// The order outbox tests need a database and a variable of their own.
		realOnly: []hunk{
			{first: "MYSQL_DATABASE: order_test", last: `ORDER_OUTBOX_TEST_MYSQL_DSN: "root@tcp(mysql:3306)/order_test?parseTime=true&timeout=5s"`},
		},
	},
}

// skeletonRewrites are variants written from scratch rather than copied, so a
// line-by-line comparison would only restate them. Each needs a reason.
var skeletonRewrites = map[string]string{
	"README.md":                                  "documents the empty skeleton, not the order example",
	"internal/data/data.go":                      "optional driver without an ent client; covered by TestSkeletonBuilds",
	"internal/data/transaction.go":               "carries the driver, since the skeleton has no ent client; covered by its transaction_test.go",
	"internal/openapi/openapi.go":                "empty OpenAPI document until the first proto",
	"web/src/main.test.ts":                       "tests the intro page instead of the Order pages",
	"cmd/server/components/rest/wire_gen.go":     "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/grpc/wire_gen.go":     "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/consumer/wire_gen.go": "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/worker/wire_gen.go":   "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/cronjob/wire_gen.go":  "generated by Wire from the example's own injector",
	"cmd/server/grpc_trace_test.go":              "base traces a fake gRPC stream; the order form traces CreateOrder into the outbox",
	"internal/server/oauth2_grpc_test.go":        "base checks rejections on a fake service; the order form adds the order scope table and order ownership",
	"internal/server/oauth2_http_test.go":        "base checks rejections on fake routes; the order form adds the order scope table and order ownership",
}

// driftPair returns the order file and the example-free copy compared for
// target: the order form lives in the overlay, the example-free form in baseDir.
func driftPair(target string) (real, skeleton string) {
	return overlayPath(target), realSource(repoRoot, target)
}

// overlayPath is the order overlay file for target, with or without ".tmpl".
func overlayPath(target string) string {
	p := filepath.Join(repoPath(exampleOverlayDir), target)
	if fileExists(p) {
		return p
	}
	return p + ".tmpl"
}

// overlayReplacements lists the generated paths whose order overlay file
// replaces a baseDir file.
func overlayReplacements(t *testing.T) []string {
	t.Helper()
	var targets []string
	err := filepath.WalkDir(repoPath(exampleOverlayDir), func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(repoPath(exampleOverlayDir), name)
		if err != nil || rel == "README.md" {
			return err
		}
		target := strings.TrimSuffix(filepath.ToSlash(rel), ".tmpl")
		if fileExists(realSource(repoRoot, target)) {
			targets = append(targets, target)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return targets
}

// realSource is the template file for target, with or without ".tmpl": the one
// of the MySQL layer, which the Order example uses, or else the one of baseDir.
func realSource(root, target string) string {
	for _, dir := range []string{filepath.Join(databaseDir, DatabaseMySQL), baseDir} {
		p := filepath.Join(root, dir, target)
		for _, name := range []string{p, p + ".tmpl"} {
			if fileExists(name) {
				return name
			}
		}
	}
	return filepath.Join(root, baseDir, target+".tmpl")
}

// readSkeleton is the skeleton file as a MySQL project gets it.
func readSkeleton(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if content, err = selectDatabase(content, DatabaseMySQL); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return string(content)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// cutHunks drops blank lines, then removes the allow-listed blocks.
func cutHunks(lines []string, hunks []hunk) ([]string, error) {
	lines = slices.DeleteFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "" })
	for _, h := range hunks {
		var starts []int
		for i, line := range lines {
			if strings.TrimSpace(line) == h.first {
				starts = append(starts, i)
			}
		}
		if len(starts) == 0 {
			return nil, fmt.Errorf("allow-listed hunk %q not found; update skeletonDrift", h.first)
		}
		if h.last == "" && h.before == "" {
			lines = slices.DeleteFunc(lines, func(line string) bool { return strings.TrimSpace(line) == h.first })
			continue
		}
		if len(starts) > 1 {
			return nil, fmt.Errorf("allow-listed hunk %q starts at %d lines; make it unique", h.first, len(starts))
		}
		end := -1
		for i := starts[0]; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if h.last != "" && line == h.last {
				end = i + 1
				break
			}
			if h.before != "" && line == h.before {
				end = i
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("allow-listed hunk %q has no end line", h.first)
		}
		lines = slices.Delete(lines, starts[0], end)
	}
	return lines, nil
}

// checkDrift compares a skeleton variant with its real file under rule.
func checkDrift(real, skeleton string, rule driftRule) error {
	for _, r := range rule.replace {
		if !strings.Contains(skeleton, r[0]) {
			return fmt.Errorf("replacement %q not found in the skeleton; update skeletonDrift", r[0])
		}
		skeleton = strings.ReplaceAll(skeleton, r[0], r[1])
	}
	realLines, err := cutHunks(strings.Split(real, "\n"), rule.realOnly)
	if err != nil {
		return fmt.Errorf("real file: %w", err)
	}
	skelLines, err := cutHunks(strings.Split(skeleton, "\n"), rule.skeletonOnly)
	if err != nil {
		return fmt.Errorf("skeleton: %w", err)
	}
	for i := range max(len(realLines), len(skelLines)) {
		var a, b string
		if i < len(realLines) {
			a = realLines[i]
		}
		if i < len(skelLines) {
			b = skelLines[i]
		}
		if a != b {
			return fmt.Errorf("shared line %d differs:\n  real:     %q\n  skeleton: %q", i+1, a, b)
		}
	}
	return nil
}

func TestSkeletonCopiesMatchRealFiles(t *testing.T) {
	targets := overlayReplacements(t)
	for _, target := range targets {
		_, copied := skeletonDrift[target]
		_, rewritten := skeletonRewrites[target]
		if copied == rewritten {
			t.Errorf("%s: list it in exactly one of skeletonDrift or skeletonRewrites", target)
		}
	}
	for _, target := range slices.Concat(slices.Collect(maps.Keys(skeletonDrift)), slices.Collect(maps.Keys(skeletonRewrites))) {
		if !slices.Contains(targets, target) {
			t.Errorf("%s: no overlay file replaces a base file of this path; drop the stale rule", target)
		}
	}
	for target, rule := range skeletonDrift {
		realPath, skeletonPath := driftPair(target)
		real, err := os.ReadFile(realPath)
		if err != nil {
			t.Fatal(err)
		}
		skeleton := readSkeleton(t, skeletonPath)
		if err := checkDrift(string(real), skeleton, rule); err != nil {
			t.Errorf("%s drifted from %s: %v\nApply the change to both files or update skeletonDrift.", skeletonPath, realPath, err)
		}
	}
}

// TestSkeletonDriftDetectsEdits mutates a copy of each real file outside the
// allow-listed hunks and expects the check to fail, so no rule is vacuous.
func TestSkeletonDriftDetectsEdits(t *testing.T) {
	for target, rule := range skeletonDrift {
		src, skeletonPath := driftPair(target)
		real, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		skeleton := readSkeleton(t, skeletonPath)
		copyPath := filepath.Join(t.TempDir(), filepath.Base(src))
		// Insert a line after the first shared line (line 1 is never example-only).
		lines := strings.Split(string(real), "\n")
		mutated := slices.Insert(lines, 1, "drift")
		if err := os.WriteFile(copyPath, []byte(strings.Join(mutated, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		edited, err := os.ReadFile(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		if checkDrift(string(edited), skeleton, rule) == nil {
			t.Errorf("%s: an edit to a copy of %s went unnoticed", target, src)
		}
	}

	// A change to the token checks in a copy of the order oauth2.go must be
	// reported, not only an inserted line.
	realPath, skeletonPath := driftPair("internal/server/oauth2.go")
	real, err := os.ReadFile(realPath)
	if err != nil {
		t.Fatal(err)
	}
	skeleton, err := os.ReadFile(skeletonPath)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "oauth2.go")
	weakened := strings.Replace(string(real), "\t\tjwt.WithAudience(audience),\n", "", 1)
	if weakened == string(real) {
		t.Fatal("oauth2.go no longer contains jwt.WithAudience(audience); update this test")
	}
	if err := os.WriteFile(copyPath, []byte(weakened), 0o644); err != nil {
		t.Fatal(err)
	}
	edited, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	err = checkDrift(string(edited), string(skeleton), skeletonDrift["internal/server/oauth2.go"])
	if err == nil || !strings.Contains(err.Error(), "WithAudience") {
		t.Errorf("dropping jwt.WithAudience from a copy of oauth2.go: got %v, want a drift naming the line", err)
	}
	t.Logf("drift reported for the weakened copy: %v", err)
}
