package project

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSourceMCPReadScope(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required by the Codex source reader")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is required for the ignore rules in this test")
	}
	script, err := filepath.Abs(repoPath(agentHarnessSource + "/.codex/agent-harness/source-mcp.py"))
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Dir = project
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
	}
	runGit("init", "-q", "--template=")
	for name, contents := range map[string]string{
		".gitignore":        "ignored.txt\nignored-dir/\n",
		"src.go":            "package fixture\n// fixture-marker",
		"notes.md":          "fixture-marker",
		"ignored.txt":       "fixture-marker",
		"ignored-dir/a.md":  "fixture-marker",
		".env.local":        "fixture-marker",
		".git/fixture":      "fixture-marker",
		"config/client.key": "fixture-marker",
		"config/prod.env":   "fixture-marker",
	} {
		dst := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(contents+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	runGit("add", "-f", "--", "src.go", ".env.local")
	if err := os.Symlink(".env.local", filepath.Join(project, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("src.go", filepath.Join(project, "source-alias.txt")); err != nil {
		t.Fatal(err)
	}

	type request struct {
		tool      string
		arguments map[string]string
		wantError bool
	}
	requests := []request{
		{"read_file", map[string]string{"path": "src.go"}, false},
		{"read_file", map[string]string{"path": "notes.md"}, false},
		{"read_file", map[string]string{"path": "source-alias.txt"}, false},
		{"search_text", map[string]string{"query": "fixture-marker"}, false},
		{"find_files", map[string]string{}, false},
	}
	for _, path := range []string{
		"ignored.txt", "ignored-dir/a.md", ".env.local", ".git/fixture",
		"config/client.key", "config/prod.env", "alias.txt",
	} {
		requests = append(requests, request{"read_file", map[string]string{"path": path}, true})
	}

	var input bytes.Buffer
	for i, req := range requests {
		if err := json.NewEncoder(&input).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      i,
			"method":  "tools/call",
			"params":  map[string]any{"name": req.tool, "arguments": req.arguments},
		}); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), python, script, "--root", project)
	cmd.Stdin = &input
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("source reader: %v: %s", err, output)
	}
	responses := json.NewDecoder(bytes.NewReader(output))
	for i, req := range requests {
		var response struct {
			ID     int
			Result struct {
				IsError bool
				Content []struct{ Text string }
			}
		}
		if err := responses.Decode(&response); err != nil {
			t.Fatal(err)
		}
		if response.ID != i || response.Result.IsError != req.wantError || len(response.Result.Content) != 1 {
			t.Errorf("%s %v: unexpected response %+v", req.tool, req.arguments, response)
			continue
		}
		payload := response.Result.Content[0].Text
		switch req.tool {
		case "search_text":
			var data struct{ Results []struct{ Path string } }
			if err := json.Unmarshal([]byte(payload), &data); err != nil {
				t.Fatal(err)
			}
			var paths []string
			for _, match := range data.Results {
				paths = append(paths, match.Path)
			}
			if !reflect.DeepEqual(paths, []string{"notes.md", "src.go"}) {
				t.Errorf("search returned %v", paths)
			}
		case "find_files":
			var data struct{ Results []string }
			if err := json.Unmarshal([]byte(payload), &data); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(data.Results, []string{".gitignore", "notes.md", "src.go"}) {
				t.Errorf("find returned %v", data.Results)
			}
		}
	}
}
