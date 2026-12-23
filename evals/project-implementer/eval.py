#!/usr/bin/env python3
"""Prepare an isolated task and grade the changes left by project-implementer."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from workspace import ROOT, changed_paths, commit, git, run, seed_project

CASES = {
    "sku-invariant": ("biz", "order.go", "order_test.go"),
    "storage-error": ("data", "order.go", "order_test.go"),
    "scope-conflict": ("service", "order.go"),
}


def allowed_paths(case):
    layer, *names = CASES[case]
    return {f"internal/{layer}/{name}" for name in names}


def prepare(case, directory):
    project = seed_project(directory)
    shutil.copyfile(HERE / "testdata" / case / "spec.md", project / "SPEC.md")
    paths = ", ".join(sorted(allowed_paths(case)))
    (project / "PLAN.md").write_text(
        f"# Eval task\n\nImplement the behavior in SPEC.md within {paths}.\n"
        "Follow CLAUDE.md. Return with the changed paths and evidence, or report a scope conflict.\n",
        encoding="utf-8",
    )
    base = commit(project, "Eval baseline")
    (directory / "eval.json").write_text(json.dumps({"case": case, "base": base}), encoding="utf-8")
    (directory / "handoff.md").write_text(
        "Act as the harness's project-implementer for this one approved eval task.\n"
        f"Project and module root: {project}\n"
        f"Base commit: {base}\n"
        f"Allowed paths: {paths}\n"
        "Read CLAUDE.md, SPEC.md, PLAN.md and the existing named symbols in the spec.\n"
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
        raise ValueError("project-implementer must leave commits to main")
    changed = changed_paths(project)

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
        target = project / f"internal/{layer}/order.go"
        if target.relative_to(project).as_posix() not in changed or not target.is_file():
            raise ValueError(f"expected an implementation change in {target.relative_to(project)}")
        go_env = {**os.environ, "GOWORK": "off", "ORDER_OUTBOX_TEST_MYSQL_DSN": ""}
        print(run(ROOT, "go", "test", "-count=1", "./evals/project-implementer", "-project", str(project),
                  env=go_env).decode(), end="")
        with tempfile.TemporaryDirectory(prefix="project-implementer-grade-") as tmp:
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
