package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"
)

type manifestProbe struct {
	HTTPGet struct {
		Path string `yaml:"path"`
		Port string `yaml:"port"`
	} `yaml:"httpGet"`
	PeriodSeconds    int `yaml:"periodSeconds"`
	FailureThreshold int `yaml:"failureThreshold"`
}

type manifestPodSpec struct {
	AutomountToken  *bool `yaml:"automountServiceAccountToken"`
	GraceSeconds    int   `yaml:"terminationGracePeriodSeconds"`
	SecurityContext struct {
		RunAsNonRoot bool `yaml:"runAsNonRoot"`
		RunAsUser    int  `yaml:"runAsUser"`
		RunAsGroup   int  `yaml:"runAsGroup"`
	} `yaml:"securityContext"`
	Containers []struct {
		Image string   `yaml:"image"`
		Args  []string `yaml:"args"`
		Ports []struct {
			Name          string `yaml:"name"`
			ContainerPort int    `yaml:"containerPort"`
		} `yaml:"ports"`
		Env []struct {
			Name  string `yaml:"name"`
			Value string `yaml:"value"`
		} `yaml:"env"`
		EnvFrom []struct {
			ConfigMapRef struct {
				Name string `yaml:"name"`
			} `yaml:"configMapRef"`
		} `yaml:"envFrom"`
		Resources struct {
			Requests map[string]string `yaml:"requests"`
			Limits   map[string]string `yaml:"limits"`
		} `yaml:"resources"`
		SecurityContext struct {
			ReadOnlyRootFilesystem   bool  `yaml:"readOnlyRootFilesystem"`
			AllowPrivilegeEscalation *bool `yaml:"allowPrivilegeEscalation"`
		} `yaml:"securityContext"`
		Readiness *manifestProbe `yaml:"readinessProbe"`
		Liveness  *manifestProbe `yaml:"livenessProbe"`
	} `yaml:"containers"`
}

type manifestObject struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name         string `yaml:"name"`
		GenerateName string `yaml:"generateName"`
	} `yaml:"metadata"`
	Data map[string]string `yaml:"data"`
	Spec struct {
		Template struct {
			Spec manifestPodSpec `yaml:"spec"`
		} `yaml:"template"`
		JobTemplate struct {
			Spec struct {
				Template struct {
					Spec manifestPodSpec `yaml:"spec"`
				} `yaml:"template"`
			} `yaml:"spec"`
		} `yaml:"jobTemplate"`
	} `yaml:"spec"`
}

func (o manifestObject) pod() manifestPodSpec {
	if o.Kind == "CronJob" {
		return o.Spec.JobTemplate.Spec.Template.Spec
	}
	return o.Spec.Template.Spec
}

func decodeManifests(t *testing.T, name string, content []byte) []manifestObject {
	t.Helper()
	var objects []manifestObject
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var object manifestObject
		err := decoder.Decode(&object)
		if errors.Is(err, io.EOF) {
			return objects
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		objects = append(objects, object)
	}
}

var deployComponents = []string{"rest", "grpc", "consumer", "worker", "cronjob", "frontend-react"}

func renderDeploy(t *testing.T, module, example string) map[string][]byte {
	t.Helper()
	files, err := render(append(slices.Clone(base), sourcePaths(deployComponents, example, DatabaseMySQL)...), deployComponents, module, example, DatabaseMySQL)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

var (
	imageUser       = regexp.MustCompile(`(?m)^USER (\d+:\d+)$`)
	healthAddr      = regexp.MustCompile(`components\.Health\(c, ":(\d+)"`)
	envPlaceholder  = regexp.MustCompile(`\$\{([A-Z0-9_]+):([^}]*)\}`)
	kubernetesLabel = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?-?$`)
	imageReference  = regexp.MustCompile(`^registry\.example\.com/[a-z0-9]+(-[a-z0-9]+)*(/(migration|frontend))?:latest$`)
)

// TestKubernetesManifests compares the manifests with the code and the config
// they deploy: modes, health ports, drain times and environment names.
func TestKubernetesManifests(t *testing.T) {
	for _, tt := range []struct{ module, example string }{
		{"example.com/shop", exampleNone},
		{"example.com/shop", exampleOrder},
		{"example.com/2_My.Service_", exampleNone},
	} {
		t.Run(tt.module+" "+tt.example, func(t *testing.T) {
			files := renderDeploy(t, tt.module, tt.example)
			var config struct {
				Server struct {
					DrainDelay  string `yaml:"drain_delay"`
					StopTimeout string `yaml:"stop_timeout"`
				} `yaml:"server"`
			}
			if err := yaml.Unmarshal(files["configs/config.yaml"], &config); err != nil {
				t.Fatal(err)
			}
			seconds := func(value string) int {
				d, err := time.ParseDuration(envPlaceholder.ReplaceAllString(value, "$2"))
				if err != nil {
					t.Fatal(err)
				}
				return int(d.Seconds())
			}
			drain, stop := seconds(config.Server.DrainDelay), seconds(config.Server.StopTimeout)

			manifests := map[string]string{"migrate": "deploy/kubernetes/migration/job.yaml"}
			for _, name := range deployComponents {
				manifests[processName(name)] = "deploy/kubernetes/" + processName(name) + ".yaml"
			}
			for mode, name := range manifests {
				content, ok := files[name]
				if !ok {
					t.Errorf("no %s", name)
					continue
				}
				objects := decodeManifests(t, name, content)
				for _, object := range objects {
					if object.Kind == "Secret" {
						t.Errorf("%s holds a Secret; refer to one instead", name)
					}
					if n := object.Metadata.Name + object.Metadata.GenerateName; !kubernetesLabel.MatchString(n) || len(n) > 58 {
						t.Errorf("%s: %q is not a Kubernetes name", name, n)
					}
				}
				i := slices.IndexFunc(objects, func(o manifestObject) bool { return len(o.pod().Containers) == 1 })
				if i < 0 {
					t.Errorf("%s runs no container", name)
					continue
				}
				pod := objects[i].pod()
				container := pod.Containers[0]
				if !slices.Equal(container.Args, []string{mode}) {
					t.Errorf("%s runs %q, want %q", name, container.Args, mode)
				}
				if !imageReference.MatchString(container.Image) {
					t.Errorf("%s: image %q", name, container.Image)
				}
				if !pod.SecurityContext.RunAsNonRoot || pod.AutomountToken == nil || *pod.AutomountToken ||
					!container.SecurityContext.ReadOnlyRootFilesystem ||
					container.SecurityContext.AllowPrivilegeEscalation == nil || *container.SecurityContext.AllowPrivilegeEscalation {
					t.Errorf("%s does not restrict the container", name)
				}
				// Kubernetes takes the user of the image but not its group, and
				// runs the process in the group root.
				if got, want := fmt.Sprintf("%d:%d", pod.SecurityContext.RunAsUser, pod.SecurityContext.RunAsGroup), imageUser.FindSubmatch(files["Dockerfile"]); want == nil || got != string(want[1]) {
					t.Errorf("%s runs as %s, the image as %s", name, got, want)
				}
				if container.Resources.Requests["cpu"] == "" || container.Resources.Limits["memory"] == "" {
					t.Errorf("%s sets no resources", name)
				}
				if objects[i].Kind != "Deployment" {
					continue
				}

				app := "cmd/server/components/" + mode + "/app.go"
				if mode == "frontend" {
					app = "cmd/server/components/spa/app.go"
				}
				want := healthAddr.FindSubmatch(files[app])
				if want == nil {
					t.Fatalf("%s serves no health address", app)
				}
				got := ""
				for _, port := range container.Ports {
					if port.Name == "health" {
						got = strings.TrimSpace(string(mustYAML(t, port.ContainerPort)))
					}
				}
				if got != string(want[1]) {
					t.Errorf("%s: health port %q, %s listens on %s", name, got, app, want[1])
				}
				if container.Readiness == nil || container.Readiness.HTTPGet.Path != "/readyz" || container.Readiness.HTTPGet.Port != "health" ||
					container.Liveness == nil || container.Liveness.HTTPGet.Path != "/livez" || container.Liveness.HTTPGet.Port != "health" {
					t.Errorf("%s does not probe /readyz and /livez", name)
					continue
				}
				if noticed := container.Readiness.PeriodSeconds * container.Readiness.FailureThreshold; noticed == 0 || noticed >= drain {
					t.Errorf("%s: a pod leaves the Service after %ds, but drains for %ds", name, noticed, drain)
				}
				if pod.GraceSeconds < drain+stop+5 {
					t.Errorf("%s: killed after %ds, needs %ds", name, pod.GraceSeconds, drain+stop+5)
				}
			}

			known := map[string]bool{"OTEL_EXPORTER_OTLP_ENDPOINT": true, "OTEL_RESOURCE_ATTRIBUTES": true}
			for name, content := range files {
				if strings.HasPrefix(name, "configs/") {
					for _, match := range envPlaceholder.FindAllSubmatch(content, -1) {
						known["KRATOS_"+string(match[1])] = true
					}
				}
			}
			settings := decodeManifests(t, "config.yaml", files["deploy/kubernetes/config.yaml"])
			if len(settings) != 1 || len(settings[0].Data) == 0 {
				t.Fatal("deploy/kubernetes/config.yaml is not one ConfigMap")
			}
			for key := range settings[0].Data {
				if !known[key] {
					t.Errorf("deploy/kubernetes/config.yaml sets %s, which nothing reads", key)
				}
			}
		})
	}
}

// TestKubernetesAPIRequiresOAuth2 checks that an API deployed from its manifest
// as rendered refuses to start instead of serving without tokens, and that
// oauth2.yaml sets what configs/oauth2.yaml reads.
func TestKubernetesAPIRequiresOAuth2(t *testing.T) {
	const oauth2Manifest = "deploy/kubernetes/oauth2.yaml"
	for _, example := range []string{exampleNone, exampleOrder} {
		for _, names := range [][]string{{"rest", "grpc"}, {"rest", "grpc", oauth2Component}} {
			t.Run(example+" "+strings.Join(names, ","), func(t *testing.T) {
				files, err := render(append(slices.Clone(base), sourcePaths(names, example, DatabaseMySQL)...), names, "example.com/shop", example, DatabaseMySQL)
				if err != nil {
					t.Fatal(err)
				}
				for _, api := range []string{"rest", "grpc"} {
					name := "deploy/kubernetes/" + api + ".yaml"
					container := decodeManifests(t, name, files[name])[0].pod().Containers[0]
					env := map[string]string{}
					for _, variable := range container.Env {
						env[variable.Name] = variable.Value
					}
					if env["KRATOS_OAUTH2_ENABLED"] != "true" {
						t.Errorf("%s does not turn OAuth2 on", name)
					}
					var sources []string
					for _, source := range container.EnvFrom {
						sources = append(sources, source.ConfigMapRef.Name)
					}
					if !slices.Contains(sources, "shop-oauth2") {
						t.Errorf("%s reads the ConfigMaps %q, not shop-oauth2", name, sources)
					}
				}
				content, ok := files[oauth2Manifest]
				if want := slices.Contains(names, oauth2Component); ok != want {
					t.Fatalf("%s rendered = %t, want %t", oauth2Manifest, ok, want)
				}
				if !ok {
					return
				}
				settings := decodeManifests(t, oauth2Manifest, content)
				if len(settings) != 1 || settings[0].Metadata.Name != "shop-oauth2" {
					t.Fatalf("%s is not the ConfigMap shop-oauth2", oauth2Manifest)
				}
				var read []string
				for _, match := range envPlaceholder.FindAllSubmatch(files["configs/oauth2.yaml"], -1) {
					if key := "KRATOS_" + string(match[1]); key != "KRATOS_OAUTH2_ENABLED" {
						read = append(read, key)
					}
				}
				slices.Sort(read)
				if got := slices.Sorted(maps.Keys(settings[0].Data)); !slices.Equal(got, read) {
					t.Errorf("%s sets %q, configs/oauth2.yaml reads %q", oauth2Manifest, got, read)
				}
			})
		}
	}
}

func mustYAML(t *testing.T, value any) []byte {
	t.Helper()
	content, err := yaml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

var (
	instrumentName = regexp.MustCompile(`"([a-z]+(?:\.[a-z]+)+)",\n\s*metric\.With`)
	promMetric     = regexp.MustCompile(`\b[a-z]+(?:_[a-z]+){2,}\b`)
)

// TestAlertsAndDashboardUseMetrics checks that every metric an alert or a panel
// queries is one that the generated code or the SQL pool records.
func TestAlertsAndDashboardUseMetrics(t *testing.T) {
	for _, example := range []string{exampleNone, exampleOrder} {
		t.Run(example, func(t *testing.T) {
			files := renderDeploy(t, "example.com/shop", example)
			recorded := []string{"db_sql_connection_", "go_"}
			for name, content := range files {
				if strings.HasSuffix(name, ".go") {
					for _, match := range instrumentName.FindAllSubmatch(content, -1) {
						recorded = append(recorded, strings.ReplaceAll(string(match[1]), ".", "_"))
					}
				}
			}
			queries := map[string][]string{}
			for name, content := range files {
				if !strings.HasPrefix(name, "deploy/observability/") {
					continue
				}
				var document any
				if err := yaml.Unmarshal(content, &document); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				if strings.HasSuffix(name, ".json") && !json.Valid(content) {
					t.Errorf("%s is not JSON", name)
				}
				queries[name] = expressions(document)
			}
			want := []string{"deploy/observability/alerts.yaml", "deploy/observability/dashboard.json"}
			if example == exampleOrder {
				want = append(want, "deploy/observability/outbox-alerts.yaml")
			}
			if got := slices.Sorted(maps.Keys(queries)); !slices.Equal(got, want) {
				t.Fatalf("deploy/observability holds %q, want %q", got, want)
			}
			for name, exprs := range queries {
				if len(exprs) == 0 {
					t.Errorf("%s queries nothing", name)
				}
				for _, expr := range exprs {
					metrics := promMetric.FindAllString(expr, -1)
					if len(metrics) == 0 {
						t.Errorf("%s: %q queries no metric", name, expr)
					}
					for _, metric := range metrics {
						if metric == "max_over_time" {
							continue
						}
						if !slices.ContainsFunc(recorded, func(prefix string) bool { return strings.HasPrefix(metric, prefix) }) {
							t.Errorf("%s queries %s, which nothing records", name, metric)
						}
					}
				}
			}
		})
	}
}

// expressions collects the value of every "expr" key.
func expressions(node any) []string {
	var found []string
	switch node := node.(type) {
	case map[string]any:
		for key, value := range node {
			if expr, ok := value.(string); ok && key == "expr" {
				found = append(found, expr)
				continue
			}
			found = append(found, expressions(value)...)
		}
	case []any:
		for _, value := range node {
			found = append(found, expressions(value)...)
		}
	}
	return found
}

func TestKubeName(t *testing.T) {
	for module, want := range map[string]string{
		"example.com/shop":                "shop",
		"example.com/2_My.Service_":       "app-2-my-service",
		"example.com/___":                 "app",
		"example.com/a--b":                "a-b",
		"x/" + strings.Repeat("abc-", 20): strings.TrimSuffix(strings.Repeat("abc-", 10), "-"),
	} {
		if got := kubeName(module); got != want {
			t.Errorf("kubeName(%q) = %q, want %q", module, got, want)
		}
	}
}

// TestDockerfileMakesAtlasExecutable: the Atlas image lets only "others" run
// its binary, so a process in the group root could not.
func TestDockerfileMakesAtlasExecutable(t *testing.T) {
	files := renderDeploy(t, "example.com/shop", exampleNone)
	if want := "COPY --chmod=0755 --from=arigaio/atlas:"; !bytes.Contains(files["Dockerfile"], []byte(want)) {
		t.Errorf("Dockerfile has no %q", want)
	}
}

// TestDashboardRatesSpanTwoExports: a process exports its metrics once a
// minute, and Grafana computes $__rate_interval as four times the step of the
// query. With the default step a rate would see a single sample and show nothing.
func TestDashboardRatesSpanTwoExports(t *testing.T) {
	var dashboard struct {
		Panels []struct {
			Title   string `json:"title"`
			Targets []struct {
				Interval string `json:"interval"`
			} `json:"targets"`
		} `json:"panels"`
	}
	if err := json.Unmarshal(renderDeploy(t, "example.com/shop", exampleNone)["deploy/observability/dashboard.json"], &dashboard); err != nil {
		t.Fatal(err)
	}
	if len(dashboard.Panels) == 0 {
		t.Fatal("the dashboard has no panel")
	}
	for _, panel := range dashboard.Panels {
		for _, target := range panel.Targets {
			if target.Interval != "1m" {
				t.Errorf("panel %q queries with the step %q, want 1m", panel.Title, target.Interval)
			}
		}
	}
}
