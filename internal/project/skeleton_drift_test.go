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
// block starts lead lines above the line whose trimmed text equals first and
// ends at the next line whose trimmed text equals last (inclusive) or before
// (exclusive). With neither set, the hunk is every line whose trimmed text
// equals first (at least one). A block's first line must be unique in the file
// so the allow-list cannot match by accident. Blank lines are ignored.
type hunk struct {
	first, last, before string
	lead                int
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

// skeletonDrift covers every Todo-free file that is a copy of a Todo file with
// the Todo parts cut out. The key is the generated path; driftPair finds the
// two files.
var skeletonDrift = map[string]driftRule{
	"cmd/server/components/rest/app.go": {
		// Todo readiness checks the Todo repo; the skeleton pings the database.
		replace: [][2]string{{"data.Readiness(d)", "data.ConfiguredTodoReadiness(d)"}},
	},
	"cmd/server/components/grpc/app.go": {
		replace: [][2]string{{"data.Readiness(d)", "data.ConfiguredTodoReadiness(d)"}},
	},
	"cmd/server/components/worker/app.go": {
		replace: [][2]string{{"data.Readiness(d)", "data.ConfiguredTodoReadiness(d)"}},
	},
	"cmd/server/components/consumer/app.go": {
		// Todo also runs its outbox relay next to the consumer.
		replace: [][2]string{
			{"ks *kafka.Server) *kratos.App {", "ks *kafka.Server, relay *data.TodoOutboxRelay, orderRelay *data.OrderOutboxRelay) *kratos.App {"},
			{"data.Readiness(d), ks.Ready), ks)", "data.TodoReadiness(d), ks.Ready, relay.Ready, orderRelay.Ready), ks, relay, orderRelay)"},
		},
	},
	"cmd/server/components/worker/wire.go": {
		// Todo lists its constructors; the skeleton uses the layer sets.
		realOnly:     []hunk{{first: "data.NewData,", last: "service.NewOrderActivities,"}},
		skeletonOnly: []hunk{{first: "// Each layer exports a ProviderSet; register new constructors there.", last: "wire.NewSet(data.ProviderSet, biz.ProviderSet, service.ProviderSet),"}},
	},
	"cmd/server/components/cronjob/app.go": {
		// The example's job expires stale orders; the skeleton's is a placeholder.
		replace: [][2]string{
			{`"github.com/viktorngo/go-fullstack/internal/biz"`, `"github.com/viktorngo/go-fullstack/internal/service"`},
			{"job *biz.MaintenanceUsecase)", "job *service.OrderExpiryJob)"},
			{"kratos.BeforeStart(job.Run),", "kratos.BeforeStart(job.ExpireStaleOrders),"},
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
			{first: "data.NewTodoOutboxRelay,", last: "data.NewOrderOutboxRelay,"},
		},
		skeletonOnly: []hunk{{first: "// Each layer exports a ProviderSet; register new constructors there.", last: "wire.NewSet(data.ProviderSet, biz.ProviderSet, service.ProviderSet),"}},
	},
	"internal/conf/conf.proto": {
		// The Todo fields are reserved so their numbers are never reused.
		replace: [][2]string{
			{"// Task queue workflows run on", "// Task queue the todo workflows run on"},
			{"    reserved 3;\n", ""},
			{"    reserved 2;\n", ""},
		},
		realOnly: []hunk{
			{first: "// Topic carrying todo change events, consumed by TodoEventHandler.", last: "string todo_events_topic = 3;"},
			{first: "// Topic carrying order events, consumed by OrderEventHandler: each", last: "string order_events_topic = 8;"},
			{first: "// Cronjob configures the one-shot jobs of the cronjob mode. The schedule", last: "}"},
			{first: "Cronjob cronjob = 7;"},
			{first: "// Topic receiving todo change events.", last: "string todo_events_topic = 2;"},
			{first: "// Topic the order outbox relay delivers order.v1.OrderEvent records to,", last: "string order_events_topic = 3;"},
			{first: "// Delay before the reminder workflow checks an unfinished todo.", last: "google.protobuf.Duration reminder_delay = 4;"},
			{first: "// How long the fulfillment workflow of a reserved order waits for", last: "google.protobuf.Duration payment_timeout = 5;"},
			{first: "// How often WatchOrder reads a watched order. Defaults to 2 seconds.", last: "google.protobuf.Duration order_watch_interval = 4;"},
		},
	},
	// The example registers its constructors in the layer sets.
	"internal/biz/biz.go": {
		replace: [][2]string{{"wire.NewSet()", "wire.NewSet(NewTodoUsecase, NewOrderUsecase, NewInventoryUsecase)"}},
	},
	"internal/service/service.go": {
		replace: [][2]string{{"wire.NewSet()", "wire.NewSet(NewTodoService, NewOrderService, NewInventoryService)"}},
	},
	"internal/data/providers.go": {
		realOnly: []hunk{{first: "NewConfiguredTodoRepo,", last: "NewOrderWorkflowSignaler,"}},
	},
	"internal/observability/operation.go": {
		replace: [][2]string{
			{`otel.Meter("{{SERVICE_NAME}}")`, `otel.Meter("todo-service")`},
			{`"operation.duration"`, `"todo.operation.duration"`},
		},
	},
	"internal/transport/kafka/metrics.go": {
		replace: [][2]string{
			{`otel.Meter("{{SERVICE_NAME}}")`, `otel.Meter("todo-service")`},
			{`"kafka.`, `"todo.kafka.`},
		},
	},
	"internal/server/grpc.go": {
		replace: [][2]string{
			{
				"NewGRPCServer(c *conf.Server, auth *OAuth2Authorizer)",
				"NewGRPCServer(c *conf.Server, todo *service.TodoService, orders *service.OrderService, inventory *service.InventoryService, auth *OAuth2Authorizer)",
			},
			// The example gives requests without OAuth2 its local caller.
			{"recoverMiddleware, auth.middleware)", "recoverMiddleware, auth.middleware, localCaller(auth))"},
			{"recoverMiddleware, auth.middleware,\n", "recoverMiddleware, auth.middleware, localCaller(auth),\n"},
		},
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: `v1 "github.com/viktorngo/go-fullstack/api/todo/v1"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: "v1.RegisterTodoServiceServer(srv, todo)", last: "orderv1.RegisterInventoryServiceServer(srv, inventory)"},
		},
		skeletonOnly: []hunk{{first: "// Register generated gRPC services here: v1.Register<Resource>ServiceServer(srv, svc)."}},
	},
	"internal/server/http.go": {
		replace: [][2]string{{
			"NewHTTPServer(c *conf.Server, auth *OAuth2Authorizer)",
			"NewHTTPServer(c *conf.Server, todo *service.TodoService, orders *service.OrderService, inventory *service.InventoryService, auth *OAuth2Authorizer)",
		}},
		realOnly: []hunk{
			{first: `"strings"`},
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: `v1 "github.com/viktorngo/go-fullstack/api/todo/v1"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: `"google.golang.org/protobuf/reflect/protoreflect"`},
			{first: `"google.golang.org/protobuf/reflect/protoregistry"`},
			{first: "srv.registerTodo(todo)", last: "orderv1.RegisterInventoryServiceHTTPServer(srv.Server, inventory)"},
			{first: "localCaller(auth),"},
			// registerTodo and the blank line after it.
			{first: "func (s *HTTPServer) registerTodo(todo v1.TodoServiceHTTPServer) {", before: "type httpPayloadReader struct {"},
		},
		skeletonOnly: []hunk{{
			first: "// Register generated HTTP services here: v1.Register<Resource>ServiceHTTPServer(srv.Server, svc).",
			last:  "// Bind bidirectional streaming methods first with registerBoundedWebSocket.",
		}},
	},
	"internal/server/http_test.go": {
		// The skeleton keeps the transport tests and drops the Todo API tests.
		replace: [][2]string{{`"application/yaml", "openapi:"},`, `"application/yaml", "/v1/todos/list:"},`}},
		realOnly: []hunk{
			{first: `"errors"`},
			{first: `v1 "github.com/viktorngo/go-fullstack/api/todo/v1"`},
			{first: "type streamingTodoService struct {", before: "func TestSwaggerUI(t *testing.T) {"},
			{first: "func TestTodoStreamingRoutes(t *testing.T) {", before: "func TestWebSocketPayloadLimit(t *testing.T) {"},
			{first: "func TestHTTPShutdownClosesWebSocket(t *testing.T) {", before: "func TestHTTPStopWithExpiredContextAndNoWebSocket(t *testing.T) {"},
		},
	},
	"internal/server/kafka.go": {
		replace: [][2]string{
			{"// NewKafkaServer creates the consumer server. It registers no handler yet.", "// NewKafkaServer creates the consumer server and registers topic handlers."},
			{"NewKafkaServer(c *conf.Server, logger *slog.Logger)", "NewKafkaServer(c *conf.Server, logger *slog.Logger, todoEvents *service.TodoEventHandler, orderEvents *service.OrderEventHandler)"},
			{"// Register topic handlers here: srv.Handle(topic, handler.Handle<Event>).", "srv.Handle(kc.GetTodoEventsTopic(), todoEvents.HandleTodoEvent)\n\tsrv.Handle(kc.GetOrderEventsTopic(), orderEvents.HandleOrderEvent)"},
		},
		realOnly: []hunk{{first: `"github.com/viktorngo/go-fullstack/internal/service"`}},
	},
	"internal/server/temporal.go": {
		replace: [][2]string{
			{"// NewTemporalServer creates the workflow worker. It registers no workflow or", "// NewTemporalServer creates the workflow worker and registers workflows and"},
			{"// activity yet.", "// activities."},
			{"NewTemporalServer(c *conf.Server, tc client.Client)", "NewTemporalServer(c *conf.Server, tc client.Client, todoActivities *service.TodoActivities, orderActivities *service.OrderActivities)"},
		},
		realOnly: []hunk{
			{first: `"github.com/viktorngo/go-fullstack/internal/biz"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: `"go.temporal.io/sdk/workflow"`},
			{first: "srv.RegisterWorkflowWithOptions(service.TodoReminderWorkflow, workflow.RegisterOptions{", last: "srv.RegisterActivity(orderActivities)"},
		},
		skeletonOnly: []hunk{{first: "// Register workflows and activities here: srv.RegisterWorkflowWithOptions(...), srv.RegisterActivity(...)."}},
	},
	"internal/server/oauth2.go": {
		// Security code: the example's scope table differs, and the example
		// requires sub and hands the token's subject and scopes to the
		// handlers as the caller.
		replace: [][2]string{
			{`!slices.Contains(strings.Split(claims.Scope, " "), scope)`, "!slices.Contains(scopes, scope)"},
			{
				"\"Access token lacks the required scope\"))\n\t\t}\n\t\treturn next(ctx, req)",
				"\"Access token lacks the required scope\"))\n\t\t}\n\t\treturn next(service.NewCallerContext(ctx, service.Caller{Subject: claims.Subject, Scopes: scopes}), req)",
			},
		},
		realOnly: []hunk{
			{first: `orderv1 "github.com/viktorngo/go-fullstack/api/order/v1"`},
			{first: `v1 "github.com/viktorngo/go-fullstack/api/todo/v1"`},
			{first: `"github.com/viktorngo/go-fullstack/internal/service"`},
			{first: "// RFC 9068 requires sub; it is the customer the request runs for.", last: `scopes := strings.Split(claims.Scope, " ")`},
			{first: "case v1.TodoService_GetTodo_FullMethodName, v1.TodoService_ListTodos_FullMethodName, v1.TodoService_WatchTodos_FullMethodName:", last: `return "inventory.write"`},
		},
		skeletonOnly: []hunk{{first: "// Map each operation to the scope your project defines, e.g.", last: "// An operation without a scope is rejected for every token."}},
	},
	"internal/server/oauth2_test.go": {
		replace: [][2]string{
			{`oauth2TestAudience = "api"`, `oauth2TestAudience = "todo-api"`},
			{`"test-key"`, `"todo-key"`},
			{`"api.read"`, `"todo.read"`},
		},
		// The example's tokens carry the subject its oauth2.go requires.
		realOnly: []hunk{{first: `Subject:   "customer-a",`}},
	},
	"internal/server/spa.go": {
		replace: [][2]string{{"FRONTEND_API", "FRONTEND_ORDER_API"}},
	},
	"internal/server/spa_test.go": {
		replace: [][2]string{
			{"Intro SPA", "Todo SPA"},
			{"/v1/items/create", "/v1/todos/create"},
			{`{"title":"Item"}`, `{"title":"Todo"}`},
			{"FRONTEND_API", "FRONTEND_ORDER_API"},
			{"/pages/today", "/todos/today"},
		},
	},
	"configs/consumer.yaml": {
		replace: [][2]string{
			{"${KAFKA_GROUP:{{SERVICE_NAME}}-consumer}", "${KAFKA_GROUP:todo-consumer}"},
			// The order example retries longer, within one poll (see the comment there).
			{"max_retries: 3", "max_retries: 4"},
			{"retry_backoff: 0.2s", "retry_backoff: 1s"},
		},
		realOnly: []hunk{
			{first: "# Retries must end inside one poll's processing budget, 3/4 of the group", last: "# reserved (a no-op); events other than PLACED are ignored."},
			{first: "todo_events_topic: ${KAFKA_TODO_EVENTS_TOPIC:todo.events}"},
			{first: "order_events_topic: ${KAFKA_ORDER_EVENTS_TOPIC:order.events}"},
			{first: "# The consumer starts the fulfillment workflow of each placed order on", last: "task_queue: ${TEMPORAL_TASK_QUEUE:todo}"},
		},
	},
	"configs/worker.yaml": {
		replace:  [][2]string{{"${TEMPORAL_TASK_QUEUE:{{SERVICE_NAME}}}", "${TEMPORAL_TASK_QUEUE:todo}"}},
		realOnly: []hunk{{first: "reminder_delay: ${TODO_REMINDER_DELAY:86400s}"}},
	},
	"Dockerfile": {
		// No Todo SDK or migrations without a resource.
		realOnly: []hunk{
			{first: "COPY clients/typescript/ ./clients/typescript/"},
			{first: "COPY web/todo.css web/todos.ts web/order.css web/orders.ts web/order-view.ts web/list-page.ts web/tsconfig.json ./web/"},
			{first: "FROM runtime AS migration", last: `CMD ["migrate"]`},
		},
		skeletonOnly: []hunk{
			{first: "# Each SPA tsconfig extends this shared file."},
			{first: "COPY web/tsconfig.json ./web/"},
		},
	},
	"Makefile": {
		// make api is a no-op until the first proto exists.
		skeletonOnly: []hunk{
			{first: "# The project ships without proto files, so there is nothing to generate yet.", last: "# README.md (Add your first resource) has their content."},
			{first: "@if [ -f buf.api.yaml ] && [ -f buf.gen.yaml ]; then \\", last: "fi"},
		},
		realOnly: []hunk{{first: "buf generate --config buf.api.yaml --template buf.gen.yaml"}},
	},
	".gitlab-ci.yml": {
		realOnly: []hunk{{first: "mysql-outbox:", last: "- go test -count=1 -run '^TestMySQLOutboxReplicasSkipLockedTodo$' ./internal/data"}},
	},
	"openapi-ts.config.mjs": {
		realOnly: []hunk{{first: "parser: {", before: "plugins: ["}},
	},
	"web/.lint/package.json":               {replace: [][2]string{{`"frontend-lint"`, `"order-frontend-lint"`}}},
	"web/.lint/package-lock.json":          {replace: [][2]string{{`"frontend-lint"`, `"order-frontend-lint"`}}},
	"web/frontend/package.json":            {replace: [][2]string{{`"name": "frontend"`, `"name": "order-frontend"`}}},
	"web/frontend/package-lock.json":       {replace: [][2]string{{`"name": "frontend"`, `"name": "order-frontend"`}}},
	"web/frontend-react/package.json":      {replace: [][2]string{{`"name": "frontend-react"`, `"name": "order-frontend-react"`}}},
	"web/frontend-react/package-lock.json": {replace: [][2]string{{`"name": "frontend-react"`, `"name": "order-frontend-react"`}}},
	"web/frontend-vue/package.json":        {replace: [][2]string{{`"name": "frontend-vue"`, `"name": "todo-frontend-vue"`}}},
	"web/frontend-vue/package-lock.json":   {replace: [][2]string{{`"name": "frontend-vue"`, `"name": "todo-frontend-vue"`}}},
	"web/frontend/index.html":              introIndexHTML,
	"web/frontend-react/index.html":        introIndexHTML,
	"web/frontend-vue/index.html":          todoIndexHTML,
	"web/frontend-vue/src/main.ts": {
		realOnly: []hunk{{first: "import '../../todo.css';"}},
	},
	"web/.lint/eslint.config.mjs": {
		// Without the Order SDK there is no SDK path or adapter file to allow.
		replace: [][2]string{
			{"const useAdapter = 'Do not call the network directly from SPA code. Add an API client module and allow it in web/.lint/eslint.config.mjs.';",
				"const useAdapter = 'Call the generated Order SDK through web/orders.ts.';"},
			{"patterns: [httpImport],", "patterns: [httpImport, { regex: `^${sdkPath}`, message: useAdapter }],"},
			{"source.value=/${httpPackages}/", "source.value=/${restrictedModule}/"},
			{"arguments.0.value=/${httpPackages}/", "arguments.0.value=/${restrictedModule}/"},
		},
		realOnly: []hunk{
			{first: "const useSdk = 'Import endpoint functions from the generated SDK entry point.';"},
			{first: "const sdkPath = String.raw`(?:.*\\x2F)?clients\\x2Ftypescript(?:\\x2F|$)`;"},
			{first: "const restrictedModule = `${httpPackages}|^${sdkPath}`;"},
			{first: "files: ['web/orders.ts', 'web/todos.ts'],", before: "];", lead: 1},
		},
	},
	"web/.lint/eslint.test.mjs": {
		replace: [][2]string{
			{"/v1/items/list", "/v1/orders/list"},
			{"test('frontend requests go through an adapter'", "test('frontend requests go through the generated SDK'"},
		},
		realOnly: []hunk{
			{first: `['web/frontend/src/main.ts', 'import "../../../clients/typescript/generated/index.js"', 'no-restricted-imports'],`},
			{first: `['web/orders.ts', 'import "../clients/typescript/generated/client.gen.js"', 'no-restricted-imports'],`},
			{first: `['web/orders.ts', 'import { orderServiceListOrders } from "../clients/typescript/generated/index.js"'],`},
			{first: `['web/frontend/src/main.ts', 'import { listOrders } from "../../orders.js"'],`},
		},
	},
}

// introIndexHTML: the intro page carries its own title and inline style.
var introIndexHTML = driftRule{
	realOnly:     []hunk{{first: "<title>Orders</title>"}},
	skeletonOnly: []hunk{{first: "<title>{{SERVICE_NAME}}</title>", last: "</style>"}},
}

// todoIndexHTML is introIndexHTML for the SPAs still on the Todo pages.
var todoIndexHTML = driftRule{
	realOnly:     []hunk{{first: "<title>Todos</title>"}},
	skeletonOnly: introIndexHTML.skeletonOnly,
}

// skeletonRewrites are variants written from scratch rather than copied, so a
// line-by-line comparison would only restate them. Each needs a reason.
var skeletonRewrites = map[string]string{
	"README.md":                                  "documents the empty skeleton, not Todo",
	"internal/data/data.go":                      "optional driver without an ent client; covered by TestSkeletonBuilds",
	"internal/openapi/openapi.go":                "empty OpenAPI document until the first proto",
	"web/frontend/src/main.ts":                   "intro page instead of the Order pages",
	"web/frontend-react/src/main.tsx":            "intro page instead of the Order pages",
	"web/frontend-vue/src/App.vue":               "intro page instead of the Todo list",
	"cmd/server/components/rest/wire_gen.go":     "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/grpc/wire_gen.go":     "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/consumer/wire_gen.go": "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/worker/wire_gen.go":   "generated by Wire; TestSkeletonWiresProviderSets",
	"cmd/server/components/cronjob/wire_gen.go":  "generated by Wire from the example's own injector",
	"cmd/server/grpc_trace_test.go":              "base traces a fake gRPC stream; the Todo form traces SyncTodos into the outbox",
	"internal/server/oauth2_grpc_test.go":        "base checks rejections on a fake service; the Todo form checks the Todo and order scope tables and order ownership",
	"internal/server/oauth2_http_test.go":        "base checks rejections on fake routes; the Todo form checks the Todo and order scope tables and order ownership",
}

// driftPair returns the Todo file and the Todo-free copy compared for target:
// the Todo form lives in the overlay, the Todo-free form in baseDir.
func driftPair(target string) (real, skeleton string) {
	return overlayPath(target), realSource(repoRoot, target)
}

// overlayPath is the Todo overlay file for target, with or without ".tmpl".
func overlayPath(target string) string {
	p := filepath.Join(repoPath(exampleOverlayDir), target)
	if fileExists(p) {
		return p
	}
	return p + ".tmpl"
}

// overlayReplacements lists the generated paths whose Todo overlay file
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

// realSource is the baseDir template file for target, with or without ".tmpl".
func realSource(root, target string) string {
	p := filepath.Join(root, baseDir, target)
	if fileExists(p) {
		return p
	}
	return p + ".tmpl"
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
		start := starts[0] - h.lead
		if start < 0 {
			return nil, fmt.Errorf("allow-listed hunk %q leads past the top of the file", h.first)
		}
		lines = slices.Delete(lines, start, end)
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
		skeleton, err := os.ReadFile(skeletonPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkDrift(string(real), string(skeleton), rule); err != nil {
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
		skeleton, err := os.ReadFile(skeletonPath)
		if err != nil {
			t.Fatal(err)
		}
		copyPath := filepath.Join(t.TempDir(), filepath.Base(src))
		// Insert a line after the first shared line (line 1 is never Todo-only).
		lines := strings.Split(string(real), "\n")
		mutated := slices.Insert(lines, 1, "drift")
		if err := os.WriteFile(copyPath, []byte(strings.Join(mutated, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		edited, err := os.ReadFile(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		if checkDrift(string(edited), string(skeleton), rule) == nil {
			t.Errorf("%s: an edit to a copy of %s went unnoticed", target, src)
		}
	}

	// A change to the token checks in a copy of the Todo oauth2.go must be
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
