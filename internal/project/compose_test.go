package project

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestRenderComposeServiceSelection(t *testing.T) {
	for _, tc := range []struct {
		name  string
		modes []string
		want  []string
	}{
		// The order example's cronjob recovers stale orders in the database.
		{"cronjob", []string{"cronjob"}, []string{"cronjob", "migrate", "mysql", "temporal"}},
		{"frontend only", []string{"frontend-vue"}, []string{"frontend"}},
		{"vanilla frontend", []string{"frontend-vanilla"}, []string{"frontend"}},
		{"REST and React", []string{"rest", "frontend-react"}, []string{"frontend", "migrate", "mysql", "rest", "temporal"}},
		{"gRPC", []string{"grpc"}, []string{"grpc", "migrate", "mysql", "temporal"}},
		{"consumer", []string{"consumer"}, []string{"consumer", "kafka", "kafka-topics", "migrate", "mysql", "temporal"}},
		{"worker", []string{"worker"}, []string{"migrate", "mysql", "temporal", "worker"}},
		{"REST and Vue", []string{"rest", "frontend-vue"}, []string{"frontend", "migrate", "mysql", "rest", "temporal"}},
		{"REST and vanilla", []string{"rest", "frontend-vanilla"}, []string{"frontend", "migrate", "mysql", "rest", "temporal"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := readComposeModel(t, tc.modes)
			if services := slices.Sorted(maps.Keys(model.Services)); !slices.Equal(services, tc.want) {
				t.Fatalf("services = %v, want %v", services, tc.want)
			}
			for _, mode := range tc.modes {
				if isFrontendComponent(mode) {
					testFrontendCompose(t, model.Services[processName(mode)], slices.Contains(tc.modes, "rest"))
				}
			}
		})
	}
}

func TestRenderComposeOrdersDatabaseStartup(t *testing.T) {
	model := readComposeModel(t, []string{"rest", "grpc", "consumer", "worker"})
	for _, test := range []struct{ service, dependency, condition string }{
		{"migrate", "mysql", "service_healthy"},
		{"rest", "migrate", "service_completed_successfully"},
		{"grpc", "migrate", "service_completed_successfully"},
		{"consumer", "migrate", "service_completed_successfully"},
		{"consumer", "kafka-topics", "service_completed_successfully"},
		{"consumer", "temporal", "service_healthy"},
		{"worker", "temporal", "service_healthy"},
		{"worker", "migrate", "service_completed_successfully"},
	} {
		deps, _ := model.Services[test.service]["depends_on"].(map[string]any)
		dependency, _ := deps[test.dependency].(map[string]any)
		if dependency["condition"] != test.condition {
			t.Errorf("%s depends_on %s = %v, want %s", test.service, test.dependency, dependency, test.condition)
		}
	}
}

// TestComposeTemporalByExample checks every mode that builds a Temporal
// client reaches the temporal service: in the order example REST and gRPC
// signal the fulfillment workflow, so they need it even without a worker,
// while the skeleton keeps Temporal to the worker and its consumer.
func TestComposeTemporalByExample(t *testing.T) {
	for _, tc := range []struct {
		example string
		modes   []string
		want    []string // modes that depend on temporal
	}{
		{exampleOrder, []string{"rest"}, []string{"rest"}},
		{exampleOrder, []string{"grpc", "frontend-vanilla"}, []string{"grpc"}},
		{exampleOrder, []string{"rest", "grpc", "consumer", "worker", "cronjob"}, []string{"consumer", "cronjob", "grpc", "rest", "worker"}},
		{exampleNone, []string{"cronjob"}, nil},
		{exampleNone, []string{"worker", "cronjob"}, []string{"cronjob", "worker"}},
		{exampleNone, []string{"rest", "grpc", "consumer"}, nil},
		{exampleNone, []string{"rest", "grpc", "consumer", "worker", "cronjob"}, []string{"consumer", "cronjob", "grpc", "rest", "worker"}},
	} {
		t.Run(tc.example+" "+strings.Join(tc.modes, ","), func(t *testing.T) {
			data, err := renderComposeFor(tc.modes, true, tc.example, "example.com/acme/shop", DatabaseMySQL)
			if err != nil {
				t.Fatal(err)
			}
			var model composeModel
			if err := yaml.Unmarshal(data, &model); err != nil {
				t.Fatal(err)
			}
			if _, ok := model.Services["temporal"]; ok != (len(tc.want) != 0) {
				t.Errorf("temporal service present = %v, want %v", ok, len(tc.want) != 0)
			}
			var got []string
			for _, mode := range tc.modes {
				service := model.Services[mode]
				deps, _ := service["depends_on"].(map[string]any)
				env, _ := service["environment"].(map[string]any)
				dependency, _ := deps["temporal"].(map[string]any)
				_, hasEnv := env["KRATOS_TEMPORAL_HOST_PORT"]
				if (dependency != nil) != hasEnv {
					t.Errorf("%s: temporal dependency %v but KRATOS_TEMPORAL_HOST_PORT present = %v", mode, dependency, hasEnv)
				}
				if dependency != nil {
					if dependency["condition"] != "service_healthy" || env["KRATOS_TEMPORAL_HOST_PORT"] != "temporal:7233" {
						t.Errorf("%s: temporal dependency %v, host %v", mode, dependency, env["KRATOS_TEMPORAL_HOST_PORT"])
					}
					got = append(got, mode)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("modes on temporal = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestComposePassesOAuth2ConfigToAPIs(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		names := []string{"rest", "grpc", "consumer"}
		if enabled {
			names = append(names, oauth2Component)
		}
		model := readComposeModel(t, names)
		if _, exists := model.Services[oauth2Component]; exists {
			t.Error("oauth2 should not have a Compose service")
		}
		for _, name := range []string{"rest", "grpc", "consumer"} {
			env, _ := model.Services[name]["environment"].(map[string]any)
			for _, key := range []string{
				"KRATOS_OAUTH2_ENABLED", "KRATOS_OAUTH2_JWKS_URL", "KRATOS_OAUTH2_ISSUER",
				"KRATOS_OAUTH2_AUDIENCE", "KRATOS_OAUTH2_SIGNING_ALG",
			} {
				if _, ok := env[key]; ok != (enabled && isAPIComponent(name)) {
					t.Errorf("oauth2 selected = %v: %s %s is present = %v", enabled, name, key, ok)
				}
			}
		}
	}
}

// TestComposePaymentSandbox: the local stack of the order example has no
// payment gateway, so its APIs run with the sandbox. No other mode takes the
// variable, and neither does the skeleton.
func TestComposePaymentSandbox(t *testing.T) {
	names := []string{"rest", "grpc", "consumer", "worker", "cronjob"}
	for _, example := range []string{exampleOrder, exampleNone} {
		data, err := renderComposeFor(names, true, example, "example.com/service", DatabaseMySQL)
		if err != nil {
			t.Fatal(err)
		}
		var model composeModel
		if err := yaml.Unmarshal(data, &model); err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			env, _ := model.Services[name]["environment"].(map[string]any)
			var want any
			if example == exampleOrder && isAPIComponent(name) {
				want = "${KRATOS_PAYMENT_SANDBOX:-true}"
			}
			if got := env["KRATOS_PAYMENT_SANDBOX"]; got != want {
				t.Errorf("example %s: %s KRATOS_PAYMENT_SANDBOX = %v, want %v", example, name, got, want)
			}
		}
	}
}

func readComposeModel(t *testing.T, names []string) composeModel {
	t.Helper()
	data, err := renderCompose(names, true)
	if err != nil {
		t.Fatal(err)
	}
	var model composeModel
	if err := yaml.Unmarshal(data, &model); err != nil {
		t.Fatal(err)
	}
	return model
}

func testFrontendCompose(t *testing.T, service map[string]any, withREST bool) {
	t.Helper()
	build, _ := service["build"].(map[string]any)
	if build["target"] != "frontend" {
		t.Fatalf("frontend build target = %v, want frontend", build["target"])
	}
	env, _ := service["environment"].(map[string]any)
	deps, _ := service["depends_on"].(map[string]any)
	if withREST {
		if env["FRONTEND_API"] != "http://rest:8000" || deps["rest"] == nil {
			t.Fatalf("frontend environment = %v, dependencies = %v", env, deps)
		}
	} else if env["FRONTEND_API"] != "${FRONTEND_API:-http://host.docker.internal:8000}" || len(deps) != 0 {
		t.Fatalf("standalone frontend environment = %v, dependencies = %v", env, deps)
	}
}

// TestComposeEnvPrefixByExample checks the example's Compose variables use the
// ORDER prefix, its database and topics are named order, and nothing of the
// template's todo placeholder survives.
func TestComposeEnvPrefixByExample(t *testing.T) {
	data, err := renderComposeFor([]string{"rest", "grpc", "consumer", "frontend-react"}, false, exampleOrder, templateModule, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	compose := string(data)
	for _, want := range []string{"${ORDER_HTTP_PORT:-8000}", "${ORDER_GRPC_PORT:-9000}", "${ORDER_FRONTEND_PORT:-3000}", "127.0.0.1:${ORDER_MYSQL_PORT:-13306}:3306", "${ORDER_SWAGGER_ENABLED:-}", "FRONTEND_API"} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose lacks %s:\n%s", want, compose)
		}
	}
	for _, want := range []string{"MYSQL_DATABASE: order", "KAFKA_TOPICS: order.events order.events.dlq"} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose lacks %q:\n%s", want, compose)
		}
	}
	if strings.Contains(strings.ToLower(compose), "todo") {
		t.Errorf("compose still mentions todo:\n%s", compose)
	}
}

// TestComposeSkeletonBackends checks that every skeleton mode built on the data
// layer gets the backends of the installed components, so a mode can use the
// database, Kafka or Temporal without a Compose override.
func TestComposeSkeletonBackends(t *testing.T) {
	data, err := renderComposeFor([]string{"rest", "grpc", "consumer", "worker", "cronjob"}, true, exampleNone, "example.com/acme/shop", DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	var model composeModel
	if err := yaml.Unmarshal(data, &model); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"rest", "grpc", "consumer", "worker", "cronjob"} {
		want := []string{"migrate", "temporal"}
		if mode == "consumer" {
			want = []string{"kafka-topics", "migrate", "temporal"}
		}
		deps, _ := model.Services[mode]["depends_on"].(map[string]any)
		if got := slices.Sorted(maps.Keys(deps)); !slices.Equal(got, want) {
			t.Errorf("%s depends_on %v, want %v", mode, got, want)
		}
		env, _ := model.Services[mode]["environment"].(map[string]any)
		if env["KRATOS_DATABASE_DRIVER"] != "mysql" {
			t.Errorf("%s: KRATOS_DATABASE_DRIVER = %v, want mysql", mode, env["KRATOS_DATABASE_DRIVER"])
		}
		for _, name := range []string{"KRATOS_DATABASE_SOURCE", "KRATOS_KAFKA_BROKERS", "KRATOS_TEMPORAL_HOST_PORT"} {
			if env[name] == nil {
				t.Errorf("%s has no %s", mode, name)
			}
		}
	}

	// The skeleton declares no topic; the project lists its own in an override.
	topics, _ := model.Services["kafka-topics"]["environment"].(map[string]any)
	if value, ok := topics["KAFKA_TOPICS"]; !ok || value != "" {
		t.Errorf("KAFKA_TOPICS = %v (set: %v), want an empty value to override", value, ok)
	}
}

// TestComposeCronjobDatabaseByExample checks the order example's cronjob
// reaches the database while a skeleton with only a cronjob has no data layer
// and needs none, and that without the migrate job no mode waits for the
// one-shot cronjob, which has no readiness check.
func TestComposeCronjobDatabaseByExample(t *testing.T) {
	data, err := renderComposeFor([]string{"cronjob"}, true, exampleNone, "example.com/acme/shop", DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	var skeleton composeModel
	if err := yaml.Unmarshal(data, &skeleton); err != nil {
		t.Fatal(err)
	}
	if services := slices.Sorted(maps.Keys(skeleton.Services)); !slices.Equal(services, []string{"cronjob"}) {
		t.Fatalf("skeleton cronjob services = %v, want [cronjob]", services)
	}

	data, err = renderComposeFor([]string{"cronjob", "rest"}, false, exampleOrder, "example.com/acme/shop", DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	var model composeModel
	if err := yaml.Unmarshal(data, &model); err != nil {
		t.Fatal(err)
	}
	for service, want := range map[string][]string{
		"cronjob": {"mysql", "rest", "temporal"},
		"rest":    {"mysql", "temporal"},
	} {
		deps, _ := model.Services[service]["depends_on"].(map[string]any)
		if got := slices.Sorted(maps.Keys(deps)); !slices.Equal(got, want) {
			t.Errorf("%s depends_on %v, want %v", service, got, want)
		}
		env, _ := model.Services[service]["environment"].(map[string]any)
		if env["KRATOS_DATABASE_SOURCE"] == nil {
			t.Errorf("%s has no KRATOS_DATABASE_SOURCE", service)
		}
	}
}

// TestComposeImagesUseLatest keeps the pulled Compose images on latest. A
// pinned temporalio/temporal:1.6.2 bundled a UI whose Content-Security-Policy
// Chrome 158 and later block, so the Temporal page stayed blank.
func TestComposeImagesUseLatest(t *testing.T) {
	template, err := readBase("compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/smoke.compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string][]byte{"compose.yaml": template, "smoke.compose.yaml": fixture} {
		var model composeModel
		if err := yaml.Unmarshal(data, &model); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for name, service := range model.Services {
			image, _ := service["image"].(string)
			// Services built from the project; Atlas, which must match the version
			// the migration image in the Dockerfile copies; and PostgreSQL, whose
			// data directory belongs to one major version.
			if image == "" || service["build"] != nil || strings.HasPrefix(image, "todo-service:") || strings.HasPrefix(image, "arigaio/atlas:") || image == "postgres:17" {
				continue
			}
			if !strings.HasSuffix(image, ":latest") {
				t.Errorf("%s: service %s uses %s, want the latest tag", file, name, image)
			}
		}
	}
}

// TestComposeSkipsDrainDelay checks the services that wait for a load balancer
// on SIGTERM do not slow down "docker compose down", which has none.
func TestComposeSkipsDrainDelay(t *testing.T) {
	model := readComposeModel(t, []string{"rest", "grpc", "consumer", "worker", "frontend-react"})
	for _, service := range []string{"rest", "grpc", "frontend"} {
		env, _ := model.Services[service]["environment"].(map[string]any)
		if env["KRATOS_DRAIN_DELAY"] != "0s" {
			t.Errorf("%s environment = %v, want KRATOS_DRAIN_DELAY=0s", service, env)
		}
	}
}

// TestPostgresCompose checks that a PostgreSQL project gets the PostgreSQL
// service, migrations and settings in place of the MySQL ones.
func TestPostgresCompose(t *testing.T) {
	data, err := renderComposeFor([]string{"rest", "worker", "cronjob"}, true, exampleNone, "example.com/acme/demo", DatabasePostgres)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "mysql") {
		t.Errorf("compose mentions MySQL:\n%s", data)
	}
	var model composeModel
	if err := yaml.Unmarshal(data, &model); err != nil {
		t.Fatal(err)
	}
	if _, ok := model.Volumes["postgres-data"]; !ok || len(model.Volumes) != 1 {
		t.Errorf("volumes = %v, want only postgres-data", model.Volumes)
	}
	postgres := model.Services["postgres"]
	if postgres["image"] != "postgres:17" {
		t.Errorf("postgres image = %v", postgres["image"])
	}
	if got, want := fmt.Sprint(postgres["ports"]), "[127.0.0.1:${DEMO_POSTGRES_PORT:-15432}:5432]"; got != want {
		t.Errorf("postgres ports = %s, want %s", got, want)
	}
	const source = "postgres://demo@postgres:5432/demo?sslmode=disable"
	migrate := model.Services["migrate"]
	if env, _ := migrate["environment"].(map[string]any); env["ATLAS_DATABASE_URL"] != source {
		t.Errorf("migrate environment = %v", migrate["environment"])
	}
	if deps, _ := migrate["depends_on"].(map[string]any); len(deps) != 1 || deps["postgres"] == nil {
		t.Errorf("migrate depends on %v, want only postgres", migrate["depends_on"])
	}
	for _, name := range []string{"rest", "worker", "cronjob"} {
		env, _ := model.Services[name]["environment"].(map[string]any)
		if env["KRATOS_DATABASE_DRIVER"] != "postgres" || env["KRATOS_DATABASE_SOURCE"] != source {
			t.Errorf("%s environment = %v", name, env)
		}
		if _, ok := env["ATLAS_DATABASE_URL"]; ok {
			t.Errorf("%s gets the URL of the migration account", name)
		}
	}

	// Without migrations the modes wait for the database itself.
	data, err = renderComposeFor([]string{"rest"}, false, exampleNone, "example.com/acme/demo", DatabasePostgres)
	if err != nil {
		t.Fatal(err)
	}
	model = composeModel{}
	if err := yaml.Unmarshal(data, &model); err != nil {
		t.Fatal(err)
	}
	if deps, _ := model.Services["rest"]["depends_on"].(map[string]any); deps["postgres"] == nil {
		t.Errorf("rest depends on %v, want postgres", deps)
	}
}

// TestNoneCompose: without a database the modes still get Kafka and Temporal,
// and wait only for services the file has.
func TestNoneCompose(t *testing.T) {
	// The database decides, whatever the caller found out about migrations.
	for _, withMigrations := range []bool{false, true} {
		data, err := renderComposeFor([]string{"rest", "consumer", "worker", "cronjob"}, withMigrations, exampleNone, "example.com/acme/demo", DatabaseNone)
		if err != nil {
			t.Fatal(err)
		}
		if found := regexp.MustCompile(`(?i)mysql|postgres|migrat|KRATOS_DATABASE|ATLAS`).Find(data); found != nil {
			t.Errorf("compose mentions %s:\n%s", found, data)
		}
		var model composeModel
		if err := yaml.Unmarshal(data, &model); err != nil {
			t.Fatal(err)
		}
		if len(model.Volumes) != 0 {
			t.Errorf("volumes = %v, want none", model.Volumes)
		}
		for name, service := range model.Services {
			deps, _ := service["depends_on"].(map[string]any)
			for dep := range deps {
				if model.Services[dep] == nil {
					t.Errorf("%s depends on %s, which the file does not have", name, dep)
				}
			}
		}
		for _, name := range []string{"rest", "consumer", "worker", "cronjob"} {
			env, _ := model.Services[name]["environment"].(map[string]any)
			for _, key := range []string{"KRATOS_KAFKA_BROKERS", "KRATOS_TEMPORAL_HOST_PORT"} {
				if env[key] == nil {
					t.Errorf("%s has no %s: %v", name, key, env)
				}
			}
		}
	}
}
