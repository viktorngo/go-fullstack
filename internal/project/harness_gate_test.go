package project

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// gateRepo is a Git repository with the harness and one small Go module.
type gateRepo struct {
	t   *testing.T
	dir string
	env []string
}

func newGateRepo(t *testing.T) *gateRepo {
	t.Helper()
	r := &gateRepo{t: t, dir: writeHarness(t)}
	r.env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
		"CLAUDE_PROJECT_DIR="+r.dir)
	r.write("go.mod", "module example.com/gate\n\ngo 1.24\n")
	r.write("a.go", "package gate\n\nfunc One() int { return 1 }\n")
	r.write("a_test.go", "package gate\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(One())\n\t}\n}\n")
	r.must("git", "init", "-q")
	r.must("git", "add", "-A")
	r.must("git", "commit", "-qm", "init")
	return r
}

func (r *gateRepo) write(name, content string) {
	r.t.Helper()
	file := filepath.Join(r.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0644); err != nil {
		r.t.Fatal(err)
	}
}

// run returns the combined output of a command in the repository.
func (r *gateRepo) run(stdin, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = r.dir, r.env, strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r *gateRepo) must(name string, args ...string) string {
	r.t.Helper()
	out, err := r.run("", name, args...)
	if err != nil {
		r.t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return out
}

func (r *gateRepo) gate(args ...string) (string, error) {
	return r.run("", "bash", append([]string{claudeCommitGate}, args...)...)
}

func (r *gateRepo) wantGate(ok bool, want string, args ...string) {
	r.t.Helper()
	out, err := r.gate(args...)
	if (err == nil) != ok || !strings.Contains(out, want) {
		r.t.Fatalf("gate %v: err = %v, want ok %t and %q in:\n%s", args, err, ok, want, out)
	}
}

// change stages an edit and prepares it, returning the approval line.
func (r *gateRepo) change(name, content string, prepare ...string) string {
	r.t.Helper()
	r.write(name, content)
	r.must("git", "add", name)
	out, err := r.gate(append([]string{"prepare"}, prepare...)...)
	match := regexp.MustCompile(`Reviewer approval line: (.+)`).FindStringSubmatch(out)
	if err != nil || match == nil {
		r.t.Fatalf("prepare: %v\n%s", err, out)
	}
	return match[1]
}

// review delivers a reviewer's final report through the SubagentStop hook and
// returns the message the hook shows to the user.
func (r *gateRepo) review(report string) string {
	r.t.Helper()
	return r.hook(map[string]any{"hook_event_name": "SubagentStop", "last_assistant_message": report})
}

func (r *gateRepo) hook(payload map[string]any) string {
	r.t.Helper()
	payload["agent_type"], payload["agent_id"], payload["cwd"] = "project-reviewer", "a1", r.dir
	input, err := json.Marshal(payload)
	if err != nil {
		r.t.Fatal(err)
	}
	cmd := exec.Command("bash", ".claude/agent-harness/hooks/review-complete.sh")
	cmd.Dir, cmd.Env, cmd.Stdin = r.dir, r.env, bytes.NewReader(input)
	out, err := cmd.Output()
	var reply struct{ SystemMessage string }
	if err != nil {
		r.t.Fatalf("hook: %v\n%s", err, out)
	}
	if err := json.Unmarshal(out, &reply); err != nil {
		r.t.Fatalf("hook output %q: %v", out, err)
	}
	return reply.SystemMessage
}

const gateChange = "package gate\n\nfunc One() int { return 2 - 1 }\n"

func TestGateApprovalFlow(t *testing.T) {
	r := newGateRepo(t)
	r.wantGate(true, "Installed", "install")
	r.write("notes.md", "notes\n")
	r.must("git", "add", "notes.md")
	r.must("git", "commit", "-qm", "docs need no review")

	r.write("a.go", gateChange)
	r.must("git", "add", "a.go")
	if out, err := r.run("", "git", "commit", "-qm", "x"); err == nil || !strings.Contains(out, "prepare") {
		t.Fatalf("commit before prepare: %v\n%s", err, out)
	}
	line := r.change("a.go", gateChange)
	r.wantGate(false, "project-reviewer", "guard")
	r.wantGate(false, "start Claude Code from the project root", "guard")
	r.wantGate(false, "project-reviewer", "check")
	if message := r.review("No findings.\n\n" + line); message != "" {
		t.Fatalf("approval reported %q", message)
	}
	r.wantGate(false, "commit-gate.sh check", "guard")
	r.wantGate(true, "checks passed", "check")
	r.wantGate(true, "", "guard")

	r.write("a.go", gateChange+"\nfunc Two() int { return 2 }\n")
	r.must("git", "add", "a.go")
	r.wantGate(false, "prepare", "guard")
	r.write("a.go", gateChange)
	r.must("git", "add", "a.go")
	r.must("git", "commit", "-qm", "approved")

	r.review(r.change("a.go", "package gate\n\nfunc One() int { return 3 }\n"))
	r.wantGate(false, "FAIL", "check")
	r.wantGate(false, "commit-gate.sh check", "guard")
}

func TestGateRevokesApproval(t *testing.T) {
	r := newGateRepo(t)
	line := r.change("a.go", gateChange)
	r.review(line)
	r.wantGate(true, "", "check")
	if message := r.review("One finding: a.go:3 is wrong."); !strings.Contains(message, "withdrawn") {
		t.Fatalf("message = %q", message)
	}
	r.wantGate(false, "project-reviewer", "guard")
	r.review(line)
	r.wantGate(false, "commit-gate.sh check", "guard")

	// A resumed reviewer's new report counts, not its earlier handback.
	handback := map[string]any{"hook_event_name": "PostToolUse", "tool_name": "SubagentHandback", "tool_input": map[string]any{"message": line}}
	if message := r.hook(handback); message != "" {
		t.Fatalf("handback reported %q", message)
	}
	if message := r.review("Report delivered."); message != "" {
		t.Fatalf("approval by handback reported %q", message)
	}
	r.wantGate(true, "", "check")
	r.review("Found a problem after all.")
	r.wantGate(false, "project-reviewer", "guard")

	// A late approval of a replaced snapshot leaves the current one alone.
	current := r.change("a.go", gateChange+"\nfunc Two() int { return 2 }\n")
	r.review(current)
	if message := r.review(line); !strings.Contains(message, "another snapshot") {
		t.Fatalf("message = %q", message)
	}
	r.wantGate(true, "", "check")
}

func TestGateAcceptsWrappedPass(t *testing.T) {
	r := newGateRepo(t)
	line := r.change("a.go", gateChange)
	for _, report := range []string{"`" + line + "`", "**" + line + "**", line + "  \r\n", "**`" + line + "`** ", "```\n" + line + "\n```\n"} {
		r.review("not yet")
		r.wantGate(false, "project-reviewer", "guard")
		if message := r.review(report); message != "" {
			t.Errorf("%q reported %q", report, message)
		}
		r.wantGate(false, "commit-gate.sh check", "guard")
	}
	for _, report := range []string{line + " with one finding", "Not " + line, "> " + line, line + "\nBut fix a.go first.", strings.Replace(line, "PASS", "pass", 1), ""} {
		r.review(line)
		if message := r.review(report); !strings.Contains(message, "not recorded") {
			t.Errorf("%q reported %q", report, message)
		}
		r.wantGate(false, "project-reviewer", "guard")
	}
}

func TestGateInstallUpgrades(t *testing.T) {
	r := newGateRepo(t)
	hook := filepath.Join(r.dir, ".git/hooks/pre-commit")
	script, err := os.ReadFile(filepath.Join(r.dir, claudeCommitGate))
	if err != nil {
		t.Fatal(err)
	}
	const marker = "# Agent Harness Kit pre-commit hook and staged-review workflow.\n"
	r.write(".git/hooks/pre-commit", "#!/bin/bash\n"+marker+"exit 1\n")
	r.wantGate(true, "Updated", "install")
	info, err := os.Stat(hook)
	if err != nil || info.Mode().Perm()&0111 == 0 {
		t.Fatalf("hook is not executable: %v, %v", info, err)
	}
	if got, err := os.ReadFile(hook); err != nil || !bytes.Equal(got, script) {
		t.Fatalf("hook was not updated: %v", err)
	}
	r.wantGate(true, "already installed", "install")

	const own = "#!/bin/sh\n# mentions Agent Harness Kit pre-commit hook and staged-review workflow.\n"
	r.write(".git/hooks/pre-commit", own)
	r.wantGate(false, "left intact", "install")
	if got, err := os.ReadFile(hook); err != nil || string(got) != own {
		t.Fatalf("own hook = %q, %v", got, err)
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	r.write("shared-hook", "#!/bin/bash\n"+marker)
	if err := os.Symlink(filepath.Join(r.dir, "shared-hook"), hook); err != nil {
		t.Fatal(err)
	}
	r.wantGate(false, "left intact", "install")
	if target, err := os.Readlink(hook); err != nil || filepath.Base(target) != "shared-hook" {
		t.Fatalf("symlink = %q, %v", target, err)
	}
}

func TestGateCoversProto(t *testing.T) {
	r := newGateRepo(t)
	r.write("api/v1/a.proto", "syntax = \"proto3\";\n")
	r.must("git", "add", "api")
	r.wantGate(false, "prepare", "guard")
	r.review(r.change("api/v1/a.proto", "syntax = \"proto3\";\n\npackage v1;\n"))
	r.wantGate(true, "checks passed", "check")
	r.wantGate(true, "", "guard")
}

func TestGateRunsArchLint(t *testing.T) {
	for _, tc := range []struct {
		name, makefile string
		ok             bool
		want           string
	}{
		{"passes", "lint-arch:\n\t@echo arch-lint-ran\n", true, "arch-lint-ran"},
		{"fails", "lint-arch: deps\n\t@false\ndeps:\n", false, "agent-harness: make lint-arch failed in .; the first run downloads the tool and needs network access."},
		{"no target", ".PHONY: lint-arch\ntest:\n\t@false\n", true, "checks passed"},
		{"variable", "lint-arch := x\n", true, "checks passed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newGateRepo(t)
			r.write("Makefile", tc.makefile)
			r.must("git", "add", "Makefile")
			r.review(r.change("a.go", gateChange))
			r.wantGate(tc.ok, tc.want, "check")
		})
	}
	r := newGateRepo(t)
	r.write("Makefile", "lint-arch:\n\t@false\n")
	r.must("git", "add", "Makefile")
	r.review(r.change("a.go", gateChange, "--", "echo", "own check"))
	r.wantGate(true, "own check", "check")
}

func TestReviewHookReportsMissingJQ(t *testing.T) {
	r := newGateRepo(t)
	r.env = append(r.env, "PATH="+toolPath(t, "bash", "cat", "dirname"))
	if message := r.review("x"); !strings.Contains(message, "jq") {
		t.Fatalf("message = %q", message)
	}
}

// toolPath returns a directory holding only the named tools, to use as PATH.
func toolPath(t *testing.T, tools ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range tools {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}
