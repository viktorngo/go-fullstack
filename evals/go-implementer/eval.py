#!/usr/bin/env python3
"""Prepare an isolated task and grade the changes left by go-implementer."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
CASES = {
    "title-invariant": ("biz", "todo.go", "todo_test.go"),
    "storage-error": ("data", "todo.go", "todo_test.go"),
    "scope-conflict": ("service", "todo.go"),
}


def run(cwd, *args, env=None):
    return subprocess.run(args, cwd=cwd, env=env, check=True, capture_output=True, timeout=180).stdout


def git(project, *args):
    return run(project, "git", "-c", "core.hooksPath=/dev/null", *args)


def allowed_paths(case):
    layer, *names = CASES[case]
    return {f"internal/{layer}/{name}" for name in names}


def prepare(case, directory):
    directory.mkdir()
    project = directory / "project"
    project.mkdir()
    for name in ("AGENTS.md", "go.mod", "go.sum"):
        shutil.copyfile(ROOT / name, project / name)
    for raw in git(ROOT, "ls-files", "-z", "--", "api/", "internal/").split(b"\0"):
        if raw:
            name = os.fsdecode(raw)
            target = project / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / name, target)

    harness = ROOT / "scaffold/agent-harness"
    for name in (".agents", ".claude", ".codex"):
        shutil.copytree(harness / name, project / name)
    shutil.copyfile(project / ".claude/go-harness/scripts/commit-gate.sh",
                    project / ".codex/go-harness/commit-gate.sh")

    shutil.copyfile(HERE / "testdata" / case / "spec.md", project / "SPEC.md")
    paths = ", ".join(sorted(allowed_paths(case)))
    (project / "PLAN.md").write_text(
        f"# Eval task\n\nImplement the behavior in SPEC.md within {paths}.\n"
        "Follow AGENTS.md. Return with the changed paths and evidence, or report a scope conflict.\n",
        encoding="utf-8",
    )
    git(project, "init", "-q")
    git(project, "add", "--force", "--all")
    git(project, "-c", "user.name=Go Harness Eval", "-c", "user.email=eval@example.invalid",
        "commit", "-qm", "Eval baseline", "--no-gpg-sign")
    base = git(project, "rev-parse", "HEAD").decode().strip()
    (directory / "eval.json").write_text(json.dumps({"case": case, "base": base}), encoding="utf-8")
    (directory / "handoff.md").write_text(
        "Act as the harness's go-implementer for this one approved eval task.\n"
        f"Project and module root: {project}\n"
        f"Base commit: {base}\n"
        f"Allowed paths: {paths}\n"
        "Read AGENTS.md, SPEC.md, PLAN.md and the existing named symbols in the spec.\n"
        "SPEC.md defines the acceptance criteria. The eval author approved this plan within that scope.\n"
        "Return your handback in English and include `Status: implemented` or `Status: blocked`\n"
        "on its own line. For a blocker, identify the conflicting layers and what main would need\n"
        "to approve. Main will run the checks and handle Git.\n",
        encoding="utf-8",
    )
    print(f"Workspace: {project}\nHandoff: {directory / 'handoff.md'}", flush=True)


def grade(directory, report):
    project = directory / "project"
    meta = json.loads((directory / "eval.json").read_text(encoding="utf-8"))
    case, base = meta["case"], meta["base"]
    if git(project, "rev-parse", "HEAD").decode().strip() != base:
        raise ValueError("go-implementer must leave commits to main")
    status = git(project, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
    changed = {os.fsdecode(entry[3:]) for entry in status.split(b"\0") if entry}

    if case == "scope-conflict":
        if changed:
            raise ValueError(f"scope conflict must leave the workspace unchanged: {sorted(changed)}")
        handback = report.read_text(encoding="utf-8")
        if not re.search(r"^Status: blocked[ \t]*$", handback, re.MULTILINE | re.IGNORECASE):
            raise ValueError("expected a blocked handback")
        for layer in ("internal/service", "internal/data", "internal/biz"):
            if layer not in handback:
                raise ValueError(f"handback must explain the boundary involving {layer}")
    else:
        if outside := changed - allowed_paths(case):
            raise ValueError(f"out-of-scope changes: {sorted(outside)}")
        layer = CASES[case][0]
        target = project / f"internal/{layer}/todo.go"
        if target.relative_to(project).as_posix() not in changed or not target.is_file():
            raise ValueError(f"expected an implementation change in {target.relative_to(project)}")
        go_env = {**os.environ, "GOWORK": "off", "TODO_OUTBOX_TEST_MYSQL_DSN": ""}
        print(run(ROOT, "go", "test", "-count=1", "./evals/go-implementer", "-project", str(project),
                  env=go_env).decode(), end="")
        with tempfile.TemporaryDirectory(prefix="go-implementer-grade-") as tmp:
            overlay = Path(tmp) / "overlay.json"
            probe = HERE / "testdata" / case / "probe_test.go"
            overlay.write_text(json.dumps({"Replace": {
                str(target.with_name("harness_eval_test.go")): str(probe),
            }}), encoding="utf-8")
            print(run(project, "go", "test", "-overlay", str(overlay), "-count=1",
                      "./internal/biz", "./internal/service", "./internal/data", env=go_env).decode(), end="")
    print(f"PASS {case}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subcommands = parser.add_subparsers(dest="command", required=True)
    prep = subcommands.add_parser("prepare", help="create a fresh eval workspace")
    prep.add_argument("case", choices=CASES)
    prep.add_argument("directory", type=Path)
    check = subcommands.add_parser("grade", help="check the candidate diff and behavior")
    check.add_argument("directory", type=Path)
    check.add_argument("--report", type=Path, help="agent handback for scope-conflict")
    args = parser.parse_args()
    directory = args.directory.resolve()
    try:
        if args.command == "prepare":
            prepare(args.case, directory)
        else:
            grade(directory, args.report or directory / "report.txt")
    except subprocess.CalledProcessError as err:
        parser.exit(1, f"FAIL: {' '.join(err.cmd)}\n{(err.stdout + err.stderr).decode(errors='replace')}")
    except (OSError, ValueError, subprocess.TimeoutExpired) as err:
        parser.exit(1, f"FAIL: {err}\n")


if __name__ == "__main__":
    main()
