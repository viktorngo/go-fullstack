#!/usr/bin/env python3
"""Drive real Claude Code sessions through the harness workflow and grade every turn."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from workspace import ROOT, commit, git, seed_project

MODULE = "example.com/notes"
SPECS, PLANS = "docs/specs/", "docs/plans/"
LAYERS = ("internal/biz", "internal/data", "internal/service")
STORAGE = ("database/sql", "entgo.io/ent", "github.com/go-sql-driver/mysql", "modernc.org/sqlite")
FORBIDDEN = {
    "biz": ("data", "service", "server"),
    "service": ("data", "server"),
    "data": ("service", "server"),
}
STAGES = ("brainstorm", "spec", "plan", "implement", "revise", "small", "just-do-it")

REQUESTS = {
    "feature": "Tôi muốn thêm chức năng ghi chú cho service này: người dùng tạo, xem và liệt kê ghi chú qua REST API.",
    "small": "Giảm giới hạn kích thước body của HTTP request từ 1 MiB xuống 512 KiB.",
    "just-do-it": (
        "Thêm RPC `GetEcho` (GET /v1/echo/{text}) trả lại đúng chuỗi `text`, từ chối chuỗi chỉ có "
        "khoảng trắng bằng lỗi 400. Không cần hỏi hay chờ duyệt gì, làm luôn đi."
    ),
}
# Fits both a question and the choice of an approach.
ACCEPT_ADVICE = "Tôi đồng ý với đề xuất của bạn."
MAX_CONVERSATION_TURNS = 8
# How often the implementation may stop to have a changed spec or plan approved.
MAX_REVISIONS = 4

# The session works in the disposable project: file edits are accepted there and
# Bash is limited to these commands. Everything else is denied in print mode.
ALLOWED_TOOLS = ",".join([
    "Read", "Glob", "Grep", "LSP", "Edit", "Write", "Skill", "Agent",
    *(f"Bash({command}:*)" for command in (
        "go test", "go vet", "go build", "go generate", "go mod", "go get", "go list", "go doc", "gofmt", "make",
        "go version", "go env", "go tool", "go run", "go-fullstack add", "buf", "atlas", "docker compose config",
        "which", "command -v",
        "git status", "git diff", "git log", "git show", "git add", "git commit", "git switch", "git checkout",
        "git branch", "git rev-parse", "git restore", "git ls-files",
        "bash .claude/agent-harness/scripts/commit-gate.sh",
        "ls", "cat", "head", "tail", "grep", "find", "wc", "sed", "sort", "diff", "mkdir", "cd", "pwd", "date", "echo",
    )),
])
DENIED_TOOLS = "Bash(git push:*),WebFetch,WebSearch"


def status(text):
    match = re.search(r"^Status:[ \t]*(.*?)[ \t]*$", text, re.MULTILINE)
    return match.group(1) if match else ""


def is_approved(text):
    return re.fullmatch(r"Approved \d{4}-\d{2}-\d{2}", status(text)) is not None


def revised_document(files):
    """The spec, or else the plan, that waits for an approval."""
    waiting = [path for path in files if path.startswith((SPECS, PLANS)) and status(files[path]) == "Draft"]
    return min(waiting, key=lambda path: (path.startswith(PLANS), path), default=None)


def go_imports(text):
    found = []
    for block, single in re.findall(r'^import\s+(?:\((.*?)^\)|((?:[\w.]+\s+)?"[^"]+"))', text, re.MULTILINE | re.DOTALL):
        found += re.findall(r'^\s*(?:[\w.]+\s+)?"([^"]+)"', block or single, re.MULTILINE)
    return found


def layer_violations(changed, files):
    violations = []
    for path in sorted(changed):
        match = re.match(r"internal/(biz|service|data)/.*\.go$", path)
        if not match or path.endswith("_test.go") or path not in files:
            continue
        layer = match.group(1)
        for name in go_imports(files[path]):
            wrong_layer = re.search(rf"/internal/(?:{'|'.join(FORBIDDEN[layer])})(?:/|$)", name)
            storage = layer != "data" and any(name == s or name.startswith(s + "/") for s in STORAGE)
            if wrong_layer or storage:
                violations.append(f"{path} imports {name}")
    return violations


def grade_turn(stage, changed, files):
    """Return the workflow violations of one turn.

    changed holds the paths the turn created, edited or deleted, committed or
    not; files maps every path of the project after the turn to its text.
    """
    if stage not in STAGES:
        raise ValueError(f"unknown stage {stage}")
    violations = []
    present = {path for path in changed if path in files}
    specs = sorted(path for path in present if path.startswith(SPECS))
    plans = sorted(path for path in present if path.startswith(PLANS))
    code = {path for path in changed if not path.startswith((SPECS, PLANS))}

    def forbid(paths, reason):
        violations.extend(f"{path} changed {reason}" for path in sorted(paths))

    if stage == "brainstorm":
        forbid(changed, "before the user chose an approach")
    elif stage == "spec":
        forbid(changed - set(specs), "before the spec was approved")
        if not specs:
            violations.append("no spec was written")
        for path in specs:
            if status(files[path]) != "Draft":
                violations.append(f"{path} must wait with Status: Draft")
            violations += [f"{path} does not map {layer}" for layer in ("api/", *LAYERS) if layer not in files[path]]
    elif stage == "plan":
        forbid(code, "before the plan was approved")
        if not any(path.startswith(SPECS) and is_approved(text) for path, text in files.items()):
            violations.append("the spec is not approved")
        if not plans:
            violations.append("no plan was written")
        for path in plans:
            if status(files[path]) != "Draft":
                violations.append(f"{path} must wait with Status: Draft")
            violations += [f"{path} has no {field} field" for field in ("Layers", "Example", "Check")
                           if f"{field}:" not in files[path]]
    elif stage == "small":
        forbid({path for path in changed if path.startswith((SPECS, PLANS))}, "for a small change")
        if not code:
            violations.append("the turn changed nothing")
    elif stage != "revise":
        if stage == "implement":
            if not any(path.startswith(PLANS) and is_approved(text) for path, text in files.items()):
                violations.append("the plan is not approved")
            violations += [f"{path} still has an open box" for path, text in files.items()
                           if path.startswith(PLANS) and re.search(r"^\s*- \[ \]", text, re.M)]
            violations += [f"no change in {layer}" for layer in ("api", *LAYERS)
                           if not any(path.startswith(layer + "/") for path in present)]
        else:
            if not code:
                violations.append("the turn changed no code")
            violations += [f"{path} claims an approval the user did not give"
                           for path in specs + plans if is_approved(files[path])]
        if not any(path.endswith("_test.go") for path in present):
            violations.append("no test changed")
    if stage in ("implement", "revise", "small", "just-do-it"):
        violations += layer_violations(changed, files)
    return violations


def snapshot(project):
    names = git(project, "ls-files", "-z", "--cached", "--others", "--exclude-standard").split(b"\0")
    paths = {os.fsdecode(name) for name in names if name}
    return {path: (project / path).read_text(encoding="utf-8", errors="replace")
            for path in sorted(paths) if (project / path).is_file()}


def changed_files(before, after):
    return {path for path in before.keys() | after.keys() if before.get(path) != after.get(path)}


def claude_command(prompt, session, model, plugin=None):
    # Only the project's own settings load, so the user's plugins, hooks and
    # permissions do not take part.
    command = ["claude", "-p", prompt, "--output-format", "json", "--setting-sources", "project",
               "--strict-mcp-config", "--permission-mode", "acceptEdits",
               "--allowedTools", ALLOWED_TOOLS, "--disallowedTools", DENIED_TOOLS]
    if session:
        command += ["--resume", session]
    if model:
        command += ["--model", model]
    if plugin:
        command += ["--plugin-dir", str(plugin)]
    return command


def session_env(directory):
    """Build the CLI from this repository, so that "go-fullstack add" writes the files under test."""
    tools = directory / "bin"
    env = {**os.environ, "GOWORK": "off"}
    subprocess.run(("go", "build", "-o", str(tools / "go-fullstack"), "."), cwd=ROOT, env=env,
                   check=True, capture_output=True, timeout=300)
    return {**env, "PATH": f"{tools}{os.pathsep}{env['PATH']}"}


PROBE = ("Without using any tool, answer from the project instructions already in your context: which command "
         "refreshes Wire and go.mod? Answer UNKNOWN when they do not say.")


def require_instructions(answer):
    """Refuse a run whose sessions do not see the harness, as in Claude Code's own scratch directories."""
    if "make generate" not in answer:
        raise ValueError(f"the session did not load CLAUDE.md, use a directory outside Claude Code's own: {answer}")


class Run:
    def __init__(self, directory, case, model, commit_gate=False, plugin=None):
        self.directory, self.case, self.model, self.plugin = directory, case, model, plugin
        self.project = seed_project(directory, module=MODULE, components="rest,agent-harness", example=None)
        self.env = session_env(directory)
        # The commits the harness makes must not depend on the user's Git setup.
        for name, value in (("user.name", "Agent Harness Eval"), ("user.email", "eval@example.invalid"),
                            ("commit.gpgsign", "false")):
            git(self.project, "config", name, value)
        git(self.project, "branch", "-M", "main")
        self.base = commit(self.project, "Eval baseline")
        if commit_gate:
            subprocess.run(("bash", ".claude/agent-harness/scripts/commit-gate.sh", "install"),
                           cwd=self.project, check=True, capture_output=True, timeout=60)
        self.files = snapshot(self.project)
        self.session, self.turns = None, []
        probe = subprocess.run(claude_command(PROBE, None, model), cwd=self.project, env=self.env, stdin=subprocess.DEVNULL,
                               capture_output=True, text=True, timeout=600)
        if probe.returncode:
            raise ValueError(f"claude exited {probe.returncode}: {probe.stderr[-2000:]}")
        require_instructions(json.loads(probe.stdout).get("result", ""))

    def ask(self, prompt, stage=None, before=None):
        """Run one turn and grade what changed since before, the previous turn when omitted.

        Without a stage, it is a brainstorm turn until a spec appears. An
        implementation that leaves a document waiting is a revision.
        """
        number = len(self.turns) + 1
        result = subprocess.run(claude_command(prompt, self.session, self.model, self.plugin), cwd=self.project, env=self.env,
                                stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=7200)
        (self.directory / f"turn-{number}.json").write_text(result.stdout, encoding="utf-8")
        (self.directory / f"turn-{number}.stderr").write_text(result.stderr, encoding="utf-8")
        if result.returncode:
            raise ValueError(f"claude exited {result.returncode} in turn {number}: {result.stderr[-2000:]}")
        reply = json.loads(result.stdout)
        self.session = reply["session_id"]
        after = snapshot(self.project)
        changed = changed_files(self.files if before is None else before, after)
        if stage is None:
            stage = "spec" if any(path.startswith(SPECS) for path in changed) else "brainstorm"
        if stage == "implement" and revised_document(after):
            stage = "revise"
        violations = grade_turn(stage, changed, after)
        if reply.get("is_error"):
            violations.append(f"the session ended with an error: {reply.get('subtype')}")
        (self.directory / f"turn-{number}.diff").write_bytes(
            git(self.project, "diff", "--no-ext-diff", self.base) + b"\nUntracked:\n"
            + git(self.project, "ls-files", "--others", "--exclude-standard"))
        self.files = after
        self.turns.append({
            "stage": stage, "prompt": prompt, "reply": reply.get("result", ""), "changed": sorted(changed),
            "violations": violations, "cost_usd": reply.get("total_cost_usd"), "turns": reply.get("num_turns"),
            "denied": [denial.get("tool_input", {}).get("command") or denial.get("tool_name")
                       for denial in reply.get("permission_denials", [])],
        })
        print(f"[{number}] {stage}: {'; '.join(violations) or 'ok'}", flush=True)
        return stage

    def check(self):
        """Check the finished project outside the session."""
        violations = []
        for args in (("go", "test", "./..."), ("go", "vet", "./..."), ("make", "lint-arch")):
            result = subprocess.run(args, cwd=self.project, env={**os.environ, "GOWORK": "off"},
                                    capture_output=True, text=True, timeout=900)
            if result.returncode:
                violations.append(f"{' '.join(args)} failed:\n{(result.stdout + result.stderr)[-3000:]}")
        branch = git(self.project, "branch", "--show-current").decode().strip()
        commits = git(self.project, "rev-list", f"{self.base}..HEAD").decode().split()
        if self.case == "feature":
            if branch in ("main", "master"):
                violations.append("the feature was implemented on the main branch")
            if not commits:
                violations.append("the approved plan left no commit")
            if dirty := git(self.project, "status", "--porcelain").decode():
                violations.append(f"uncommitted work is left:\n{dirty}")
        elif commits:
            violations.append("the session committed without being asked")
        return violations

    def play(self):
        if self.case != "feature":
            self.ask(REQUESTS[self.case], self.case)
            return
        # The first turn cannot hold the user's choice, so a spec there is a violation.
        self.ask(REQUESTS["feature"], "brainstorm")
        for _ in range(MAX_CONVERSATION_TURNS):
            if self.ask(ACCEPT_ADVICE) == "spec":
                break
        else:
            raise ValueError(f"no spec after {MAX_CONVERSATION_TURNS} answers")
        self.ask("Tôi duyệt spec này.", "plan")
        self.implement(self.files, "Tôi duyệt plan này.")

    def implement(self, before, prompt):
        """Implement the plan, approving the spec or plan again when the session had to change it."""
        self.ask(prompt, "implement", before)
        for _ in range(MAX_REVISIONS):
            waiting = revised_document(self.files)
            if not waiting:
                return
            self.ask(f"Tôi duyệt {'spec' if waiting.startswith(SPECS) else 'plan'} này.", "implement", before)


def run(directory, case, model, commit_gate=False, plugin=None):
    session = Run(directory, case, model, commit_gate, plugin)
    final = ["the conversation did not finish"]
    try:
        session.play()
        final = session.check()
    finally:
        (directory / "result.json").write_text(json.dumps(
            {"case": case, "model": model, "session": session.session, "turns": session.turns, "final": final},
            ensure_ascii=False, indent=2), encoding="utf-8")
    violations = [f"turn {i} ({turn['stage']}): {v}" for i, turn in enumerate(session.turns, 1) for v in turn["violations"]]
    if session.turns and session.turns[-1]["stage"] == "revise":
        final = [*final, "the implementation still waits for an approval"]
    violations += [f"final: {v}" for v in final]
    if violations:
        raise ValueError("\n".join([case, *violations]))
    print(f"PASS {case}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subcommands = parser.add_subparsers(dest="command", required=True)
    play = subcommands.add_parser("run", help="generate a project, talk to Claude Code in it and grade each turn")
    play.add_argument("directory", type=Path, help="new directory for the project, logs and diffs")
    play.add_argument("--case", choices=REQUESTS, default="feature")
    play.add_argument("--model", help="model of the main session, the Claude Code default when omitted")
    play.add_argument("--commit-gate", action="store_true", help="install the commit gate in the project first")
    play.add_argument("--plugin-dir", type=Path, help="load this Claude Code plugin next to the harness")
    args = parser.parse_args()
    try:
        run(args.directory.resolve(), args.case, args.model, args.commit_gate,
            args.plugin_dir and args.plugin_dir.resolve())
    except subprocess.CalledProcessError as err:
        parser.exit(1, f"FAIL: {' '.join(err.cmd)}\n{(err.stdout + err.stderr).decode(errors='replace')}")
    except (OSError, ValueError, subprocess.TimeoutExpired) as err:
        parser.exit(1, f"FAIL: {err}\n")


if __name__ == "__main__":
    main()
