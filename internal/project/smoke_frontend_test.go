//go:build boilerplate_e2e

package project

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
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
		"ORDER_FRONTEND_"+strings.ToUpper(framework)+"_PORT=0",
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
	wantServices := []string{frontend, "migrate", "mysql", "rest", "temporal"}
	if got := slices.Sorted(maps.Keys(config.Services)); !slices.Equal(got, wantServices) {
		t.Fatalf("configured services %v, want %v", got, wantServices)
	}
	selected := config.Services[frontend]
	if selected.Build.Target != frontend || selected.Environment["FRONTEND_ORDER_API"] != "http://rest:8000" {
		t.Fatalf("frontend build target %q and REST URL %q, want %q and http://rest:8000",
			selected.Build.Target, selected.Environment["FRONTEND_ORDER_API"], frontend)
	}

	upCtx, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	runSmokeCompose(t, upCtx, compose, "up", "--build", "-d", "--wait", "--wait-timeout", "100")
	services := strings.Fields(runSmokeCompose(t, ctx, compose, "ps", "--all", "--services"))
	slices.Sort(services)
	if !slices.Equal(services, wantServices) {
		t.Fatalf("started services %v, want %v", services, wantServices)
	}
	address := runSmokeCompose(t, ctx, compose, "port", frontend, "3000")
	_, page := getSmokeFrontend(t, ctx, address, "/todos/today", "text/html")
	bundle := smokeBundle.FindSubmatch(page)
	if bundle == nil {
		t.Fatalf("frontend HTML has no built JavaScript bundle: %s", page)
	}
	contentType, javascript := getSmokeFrontend(t, ctx, address, string(bundle[1]), "application/javascript")
	if !strings.Contains(contentType, "javascript") || !bytes.Contains(javascript, []byte("/v1/todos/create")) ||
		!bytes.Contains(javascript, []byte("/v1/todos/list")) {
		t.Fatalf("frontend bundle %s with content type %q is missing the Todo REST client", bundle[1], contentType)
	}

	todo := createSmokeTodo(t, ctx, address, "Compose "+framework+" Todo", smokeProtoJSON, "")
	_, body := getSmokeFrontend(t, ctx, address, "/v1/todos/list", smokeProtoJSON)
	var result struct {
		Todos []smokeTodo `json:"todos"`
	}
	smokeOK(t, json.Unmarshal(body, &result), "decode ListTodos response")
	if !slices.Contains(result.Todos, todo) {
		t.Fatalf("ListTodos returned %v, want saved Todo %+v", result.Todos, todo)
	}
	t.Logf("%s served its SPA and created and read Todo %s through internal REST", frontend, todo.ID)
}

// testSmokeSkeletonFrontend serves the default intro page through Compose. The
// default project has no Todo API, so the bundle must not call one.
func testSmokeSkeletonFrontend(t *testing.T, ctx context.Context, cli string) {
	t.Helper()
	temp := t.TempDir()
	project := filepath.Join(temp, "skeleton")
	const frontend = "frontend-react"
	components := []string{"rest", frontend}
	buildSmokeCommand(t, ctx, temp, cli, "new", "skeleton", "--module", "example.com/boilerplate-smoke/skeleton", "--components", strings.Join(components, ","))
	checkSmokeComponents(t, project, components)
	compose := smokeComposeProject(t, project, composeFile, "SKELETON_HTTP_PORT=0", "SKELETON_FRONTEND_REACT_PORT=0")
	upCtx, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	runSmokeCompose(t, upCtx, compose, "up", "--build", "-d", "--wait", "--wait-timeout", "100")
	services := strings.Fields(runSmokeCompose(t, ctx, compose, "ps", "--all", "--services"))
	slices.Sort(services)
	if want := []string{frontend, "mysql", "rest"}; !slices.Equal(services, want) {
		t.Fatalf("started services %v, want %v", services, want)
	}
	address := runSmokeCompose(t, ctx, compose, "port", frontend, "3000")
	_, page := getSmokeFrontend(t, ctx, address, "/", "text/html")
	bundle := smokeBundle.FindSubmatch(page)
	if bundle == nil {
		t.Fatalf("frontend HTML has no built JavaScript bundle: %s", page)
	}
	_, javascript := getSmokeFrontend(t, ctx, address, string(bundle[1]), "application/javascript")
	if !bytes.Contains(javascript, []byte("generated with go-fullstack")) || bytes.Contains(bytes.ToLower(javascript), []byte("/v1/todos")) {
		t.Fatalf("frontend bundle %s is not the Todo-free intro page", bundle[1])
	}
	t.Logf("%s served the default intro page", frontend)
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
