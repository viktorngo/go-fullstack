//go:build boilerplate_e2e

package project

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const smokeProtoJSON = "application/protojson"

var smokeBundle = regexp.MustCompile(`src="(/assets/[^" ]+\.js)"`)

func testSmokeFrontend(t *testing.T, ctx context.Context, cli, framework string) {
	t.Helper()
	temp := t.TempDir()
	project := filepath.Join(temp, "example")
	frontend := "frontend-" + framework
	components := []string{"rest", frontend}
	buildSmokeCommand(t, ctx, temp, cli, "new", "example", "--module", smokeModule, "--components", strings.Join(components, ","), "--example", "order")
	checkSmokeComponents(t, project, components)

	compose := smokeComposeProject(t, project, composeFile,
		"ORDER_HTTP_PORT=0",
		"ORDER_MYSQL_PORT=0",
		"ORDER_TEMPORAL_UI_PORT=0",
		"ORDER_FRONTEND_PORT=0",
	)
	var config struct {
		Services map[string]struct {
			Build struct {
				Target string `json:"target"`
			} `json:"build"`
			Environment map[string]string `json:"environment"`
		} `json:"services"`
	}
	configJSON := runSmokeCompose(t, ctx, compose, "config", "--format", "json")
	smokeOK(t, json.Unmarshal([]byte(configJSON), &config), "read generated Compose model")
	// The order example's REST mode signals the fulfillment workflow.
	wantServices := []string{"frontend", "migrate", "mysql", "rest", "temporal"}
	if got := slices.Sorted(maps.Keys(config.Services)); !slices.Equal(got, wantServices) {
		t.Fatalf("configured services %v, want %v", got, wantServices)
	}
	selected := config.Services["frontend"]
	if selected.Build.Target != "frontend" || selected.Environment["FRONTEND_API"] != "http://rest:8000" {
		t.Fatalf("frontend build target %q and REST URL %q, want frontend and http://rest:8000",
			selected.Build.Target, selected.Environment["FRONTEND_API"])
	}

	upCtx, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	runSmokeCompose(t, upCtx, compose, "up", "--build", "-d", "--wait", "--wait-timeout", "100")
	services := strings.Fields(runSmokeCompose(t, ctx, compose, "ps", "--all", "--services"))
	slices.Sort(services)
	if !slices.Equal(services, wantServices) {
		t.Fatalf("started services %v, want %v", services, wantServices)
	}
	address := runSmokeCompose(t, ctx, compose, "port", "frontend", "3000")
	// A deep link to an order page serves the SPA, which routes on the path.
	_, page := getSmokeFrontend(t, ctx, address, "/orders/0193a1b2-0000-7000-8000-000000000000", "text/html")
	bundle := smokeBundle.FindSubmatch(page)
	if bundle == nil {
		t.Fatalf("frontend HTML has no built JavaScript bundle: %s", page)
	}
	contentType, javascript := getSmokeFrontend(t, ctx, address, string(bundle[1]), "application/javascript")
	for _, path := range []string{"/v1/orders/create", "/v1/orders/list", "/v1/orders/{id}/pay", "/v1/inventory-items/list"} {
		if !strings.Contains(contentType, "javascript") || !bytes.Contains(javascript, []byte(path)) {
			t.Fatalf("frontend bundle %s with content type %q is missing the Order REST client path %s", bundle[1], contentType, path)
		}
	}

	// The SPA's calls go through its /v1/ proxy: stock a SKU, place an order
	// for it and read the order back, as the pages do.
	sku := "SMOKE-" + strings.ToUpper(framework)
	var item struct {
		SKU       string `json:"sku"`
		Available int32  `json:"available"`
		UnitPrice string `json:"unitPrice"`
	}
	postSmokeFrontend(t, ctx, address, "/v1/inventory-items/"+sku+"/adjust",
		`{"sku":"`+sku+`","onHand":5,"unitPrice":"1234567"}`, &item)
	if item.SKU != sku || item.Available != 5 || item.UnitPrice != "1234567" {
		t.Fatalf("AdjustStock returned %+v, want 5 available at 1234567", item)
	}
	var order smokeOrder
	postSmokeFrontend(t, ctx, address, "/v1/orders/create", `{"lines":[{"sku":"`+sku+`","quantity":2}]}`, &order)
	if order.ID == "" || order.Total != "2469134" {
		t.Fatalf("CreateOrder returned %+v, want an id and total 2469134 as an int64 string", order)
	}
	_, body := getSmokeFrontend(t, ctx, address, "/v1/orders/list", smokeProtoJSON)
	var result struct {
		Orders []smokeOrder `json:"orders"`
	}
	smokeOK(t, json.Unmarshal(body, &result), "decode ListOrders response")
	if !slices.ContainsFunc(result.Orders, func(o smokeOrder) bool { return o.ID == order.ID }) {
		t.Fatalf("ListOrders returned %v, want placed order %s", result.Orders, order.ID)
	}
	t.Logf("%s served its SPA and placed and read order %s through internal REST", frontend, order.ID)
}

// testSmokeSkeletonStack takes a project without an example, on the given
// database, through its first API: it adds
// a proto, a service, a topic and an SPA that imports the generated SDK, then
// builds every image and runs every mode through Compose. "go test ./..." in the
// project passes even when an image does not build or a mode cannot start.
func testSmokeSkeletonStack(t *testing.T, ctx context.Context, cli, database string) {
	t.Helper()
	temp := t.TempDir()
	project := filepath.Join(temp, "skeleton")
	const frontend = "frontend-react"
	components := []string{"rest", "grpc", "consumer", "worker", "cronjob", frontend}
	buildSmokeCommand(t, ctx, temp, cli, "new", "skeleton", "--module", "example.com/boilerplate-smoke/skeleton", "--components", strings.Join(components, ","), "--database", database)
	checkSmokeComponents(t, project, components)
	addSmokeGreeter(t, ctx, project)
	compose := smokeComposeProject(t, project, "", "SKELETON_HTTP_PORT=0", "SKELETON_GRPC_PORT=0", "SKELETON_MYSQL_PORT=0", "SKELETON_POSTGRES_PORT=0", "SKELETON_TEMPORAL_UI_PORT=0", "SKELETON_FRONTEND_PORT=0")
	upCtx, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	// The cronjob ends by itself, which "up --wait" reports as a failure.
	runSmokeCompose(t, upCtx, compose, "up", "--build", "-d", "--wait", "--wait-timeout", "100", "rest", "grpc", "consumer", "worker", "frontend")
	services := strings.Fields(runSmokeCompose(t, ctx, compose, "ps", "--all", "--services"))
	slices.Sort(services)
	want := []string{"consumer", "frontend", "grpc", "kafka", "kafka-topics", "migrate", database, "rest", "temporal", "worker"}
	slices.Sort(want)
	if !slices.Equal(services, want) {
		t.Fatalf("started services %v, want %v", services, want)
	}
	if state := runSmokeCompose(t, ctx, compose, "ps", "--all", "--format", "{{.State}} {{.ExitCode}}", "migrate"); state != "exited 0" {
		t.Fatalf("migrate %s, want exit code 0", state)
	}
	// Readiness includes the database. The health port is not published.
	ready := runSmokeCompose(t, ctx, compose, "exec", "-T", "rest", "bash", "-ec",
		`exec 3<>/dev/tcp/127.0.0.1/8081; printf 'GET /readyz HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n' >&3; read -r _ status _ <&3; echo "$status"`)
	if ready != "200" {
		t.Fatalf("GET /readyz of rest returned %s, want 200", ready)
	}
	runSmokeCompose(t, upCtx, compose, "up", "--build", "-d", "cronjob")
	for {
		state := runSmokeCompose(t, upCtx, compose, "ps", "--all", "--format", "{{.State}} {{.ExitCode}}", "cronjob")
		if state == "exited 0" {
			break
		}
		if strings.HasPrefix(state, "exited") {
			t.Fatalf("cronjob %s, want exit code 0", state)
		}
		time.Sleep(500 * time.Millisecond)
	}
	topics := runSmokeCompose(t, ctx, compose, "logs", "--no-log-prefix", "kafka-topics")
	for _, topic := range []string{"greeting.events", "greeting.events.dlq"} {
		if !slices.Contains(strings.Split(topics, "\n"), "topic created: "+topic) {
			t.Fatalf("kafka-topics did not create %s:\n%s", topic, topics)
		}
	}
	address := runSmokeCompose(t, ctx, compose, "port", "frontend", "3000")
	_, page := getSmokeFrontend(t, ctx, address, "/", "text/html")
	bundle := smokeBundle.FindSubmatch(page)
	if bundle == nil {
		t.Fatalf("frontend HTML has no built JavaScript bundle: %s", page)
	}
	_, javascript := getSmokeFrontend(t, ctx, address, string(bundle[1]), "application/javascript")
	if !bytes.Contains(javascript, []byte("generated with go-fullstack")) || bytes.Contains(javascript, []byte("/v1/orders")) {
		t.Fatalf("frontend bundle %s is not the example-free intro page", bundle[1])
	}
	if !bytes.Contains(javascript, []byte("/v1/hello")) {
		t.Fatalf("frontend bundle %s has no call of the generated SDK", bundle[1])
	}
	_, body := getSmokeFrontend(t, ctx, address, "/v1/hello?name=smoke", smokeProtoJSON)
	var reply struct {
		Message string `json:"message"`
	}
	smokeOK(t, json.Unmarshal(body, &reply), "decode SayHello response")
	if reply.Message != "Hello smoke" {
		t.Fatalf("SayHello through the frontend proxy returned %q", reply.Message)
	}
	t.Logf("%s served the intro page and called the first API through internal REST on %s", frontend, database)
}

// addSmokeGreeter adds a first API to a skeleton project the way its README
// describes, and declares a topic in compose.override.yaml.
func addSmokeGreeter(t *testing.T, ctx context.Context, project string) {
	t.Helper()
	readme, err := os.ReadFile(filepath.Join(project, "README.md"))
	smokeOK(t, err, "read generated README")
	files := map[string]string{
		"api/greeter/v1/greeter.proto": `syntax = "proto3";

package greeter.v1;

import "google/api/annotations.proto";

option go_package = "example.com/boilerplate-smoke/skeleton/api/greeter/v1;v1";

service GreeterService {
  rpc SayHello(SayHelloRequest) returns (SayHelloReply) {
    option (google.api.http) = {get: "/v1/hello"};
  }
}

message SayHelloRequest {
  string name = 1;
}

message SayHelloReply {
  string message = 1;
}
`,
		"internal/service/greeter.go": `package service

import (
	"context"

	v1 "example.com/boilerplate-smoke/skeleton/api/greeter/v1"
)

type GreeterService struct {
	v1.UnimplementedGreeterServiceServer
}

func (GreeterService) SayHello(_ context.Context, req *v1.SayHelloRequest) (*v1.SayHelloReply, error) {
	return &v1.SayHelloReply{Message: "Hello " + req.GetName()}, nil
}
`,
		"compose.override.yaml": `services:
  kafka-topics:
    environment:
      KAFKA_TOPICS: greeting.events greeting.events.dlq
`,
	}
	for _, name := range []string{"buf.api.yaml", "buf.gen.yaml", "buf.lock", "openapi.go"} {
		files[name] = fencedAfter(t, string(readme), name)
	}
	for name, content := range files {
		path := filepath.Join(project, filepath.FromSlash(name))
		smokeOK(t, os.MkdirAll(filepath.Dir(path), 0755), "create directory of "+name)
		smokeOK(t, os.WriteFile(path, []byte(content), 0644), "write "+name)
	}
	replaceSmokeText(t, filepath.Join(project, "internal", "server", "http.go"),
		"import (\n", "import (\n\tgreeterv1 \"example.com/boilerplate-smoke/skeleton/api/greeter/v1\"\n\t\"example.com/boilerplate-smoke/skeleton/internal/service\"\n",
		"\treturn srv\n", "\tgreeterv1.RegisterGreeterServiceHTTPServer(srv.Server, service.GreeterService{})\n\treturn srv\n")
	replaceSmokeText(t, filepath.Join(project, "web", "src", "main.tsx"),
		"import { createRoot } from 'react-dom/client';\n",
		"import { createRoot } from 'react-dom/client';\n\nimport { greeterServiceSayHello } from './api/generated';\n\nvoid greeterServiceSayHello({ query: { name: 'smoke' } });\n")
	buildSmokeCommand(t, ctx, project, "make", "client-ts")
	buildSmokeCommand(t, ctx, project, "go", "mod", "tidy")
	buildSmokeCommand(t, ctx, project, "go", "test", "./...")
}

// replaceSmokeText replaces old, new pairs in a file; each old text must occur
// exactly once.
func replaceSmokeText(t *testing.T, path string, pairs ...string) {
	t.Helper()
	content, err := os.ReadFile(path)
	smokeOK(t, err, "read "+path)
	text := string(content)
	for i := 0; i < len(pairs); i += 2 {
		if strings.Count(text, pairs[i]) != 1 {
			t.Fatalf("%s has %d occurrences of %q, want 1", path, strings.Count(text, pairs[i]), pairs[i])
		}
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	smokeOK(t, os.WriteFile(path, []byte(text), 0644), "write "+path)
}

type smokeOrder struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Total  string `json:"total"`
}

func postSmokeFrontend(t *testing.T, ctx context.Context, address, path, body string, reply any) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+address+path, strings.NewReader(body))
	smokeOK(t, err, "build frontend POST request")
	req.Header.Set("Content-Type", smokeProtoJSON)
	req.Header.Set("Accept", smokeProtoJSON)
	resp, err := smokeHTTP.Do(req)
	smokeOK(t, err, "POST "+path)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	smokeOK(t, err, "read POST "+path+" response")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST %s returned %s: %s", path, resp.Status, data)
	}
	smokeOK(t, json.Unmarshal(data, reply), "decode POST "+path+" response")
}

func runSmokeCompose(t *testing.T, ctx context.Context, compose smokeCompose, args ...string) string {
	t.Helper()
	output, err := compose(ctx, args...)
	if err != nil {
		t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return output
}

func getSmokeFrontend(t *testing.T, ctx context.Context, address, path, accept string) (string, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+path, nil)
	smokeOK(t, err, "build frontend GET request")
	req.Header.Set("Accept", accept)
	resp, err := smokeHTTP.Do(req)
	smokeOK(t, err, "GET "+path)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	smokeOK(t, err, "read GET "+path+" response")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned %s: %s", path, resp.Status, body)
	}
	return resp.Header.Get("Content-Type"), body
}
