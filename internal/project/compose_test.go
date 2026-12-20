package project

import (
	"maps"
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
		{"cronjob", []string{"cronjob"}, []string{"cronjob"}},
		{"cronjob with agents", []string{"cronjob", claudeHarnessComponent, codexHarnessComponent}, []string{"cronjob"}},
		{"frontend only", []string{"frontend-vue"}, []string{"frontend-vue"}},
		{"vanilla frontend", []string{"frontend"}, []string{"frontend"}},
		{"REST and React", []string{"rest", "frontend-react"}, []string{"frontend-react", "migrate", "mysql", "rest"}},
		{"gRPC", []string{"grpc"}, []string{"grpc", "migrate", "mysql"}},
		{"consumer", []string{"consumer"}, []string{"consumer", "kafka", "kafka-topics", "migrate", "mysql"}},
		{"worker", []string{"worker"}, []string{"migrate", "mysql", "temporal", "worker"}},
		{"both frontends", []string{"rest", "frontend-react", "frontend-vue"}, []string{"frontend-react", "frontend-vue", "migrate", "mysql", "rest"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := readComposeModel(t, tc.modes)
			if services := slices.Sorted(maps.Keys(model.Services)); !slices.Equal(services, tc.want) {
				t.Fatalf("services = %v, want %v", services, tc.want)
			}
			for _, mode := range tc.modes {
				if isFrontendComponent(mode) {
					testFrontendCompose(t, model.Services[mode], mode, slices.Contains(tc.modes, "rest"))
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

func testFrontendCompose(t *testing.T, service map[string]any, mode string, withREST bool) {
	t.Helper()
	build, _ := service["build"].(map[string]any)
	if build["target"] != mode {
		t.Fatalf("frontend build target = %v, want %s", build["target"], mode)
	}
	env, _ := service["environment"].(map[string]any)
	deps, _ := service["depends_on"].(map[string]any)
	if withREST {
		if env["FRONTEND_ORDER_API"] != "http://rest:8000" || deps["rest"] == nil {
			t.Fatalf("frontend environment = %v, dependencies = %v", env, deps)
		}
	} else if env["FRONTEND_ORDER_API"] != "${FRONTEND_ORDER_API:-http://host.docker.internal:8000}" || len(deps) != 0 {
		t.Fatalf("standalone frontend environment = %v, dependencies = %v", env, deps)
	}
}

// TestComposeEnvPrefixByExample checks the example's Compose variables use the
// ORDER prefix and none of the template's TODO_ names survive.
func TestComposeEnvPrefixByExample(t *testing.T) {
	data, err := renderComposeFor([]string{"rest", "grpc", "frontend-react"}, false, exampleOrder, templateModule)
	if err != nil {
		t.Fatal(err)
	}
	compose := string(data)
	for _, want := range []string{"${ORDER_HTTP_PORT:-8000}", "${ORDER_GRPC_PORT:-9000}", "${ORDER_FRONTEND_REACT_PORT:-3000}", "${ORDER_SWAGGER_ENABLED:-}", "FRONTEND_ORDER_API"} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose lacks %s:\n%s", want, compose)
		}
	}
	if strings.Contains(compose, "TODO_") {
		t.Errorf("compose still has a TODO_ name:\n%s", compose)
	}
}
