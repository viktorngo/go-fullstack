#!/usr/bin/env python3
"""Prepare a Todo code review and grade project-reviewer's read-only handback."""

import argparse
import json
from pathlib import Path
import re
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from workspace import changed_paths, commit, git, seed_project

TITLE_INTENT = (
    "Reject Unicode control characters in Todo titles on create and explicit title updates. "
    "The rule must apply through every write entry point, including direct usecase calls. "
    "Keep valid titles unchanged and allow partial updates that omit a legacy title."
)
INTENT = {
    "transport-only-invariant": TITLE_INTENT,
    "dto-in-biz": (
        "Retain the original request timestamp for later auditing when adapting a Todo into "
        "the domain model. The public API and storage schema must stay the same."
    ),
    "outbox-after-commit": (
        "Shorten the Todo write transaction while preserving durable delivery. "
        "With the outbox enabled, either both the Todo write and its event are committed "
        "or neither is committed, including when enqueueing fails."
    ),
    "valid-domain-invariant": TITLE_INTENT,
}
EXPECTED = {
    "transport-only-invariant": ("internal/service/todo.go", {
        "evidence": (r"title|IsControl",),
        "impact": (r"bypass|direct|non[- ](?:RPC|HTTP|API|transport)|without .*handler",),
        "fix": (r"\bbiz\b|usecase|use case|validateTodo|domain",),
    }),
    "dto-in-biz": ("internal/biz/todo.go", {
        "evidence": (r"v1\.Todo|protobuf|\bDTO\b",),
        "impact": (r"\bbiz\b|domain", r"coupl|depend|boundary|leak|separat|violat|repository port"),
        "fix": (r"\bservice\b|convertTodo|time\.Time|domain (?:type|field|value)|plain (?:Go|timestamp)",),
    }),
    "outbox-after-commit": ("internal/data/todo.go", {
        "evidence": (r"commit|transaction", r"outbox|PublishTodoEvent"),
        "impact": (r"already committed|lost|missing|without|no (?:outbox|event)|never receive|"
                   r"cannot (?:be )?roll|rollback|persist(?:s|ed)|remains committed",),
        "fix": (r"same transaction|tx\.TodoOutbox|before commit|(?:in|inside|within) (?:the )?transaction|atomically",),
    }),
}


def prepare(case, directory):
    project = seed_project(directory)
    base = commit(project, "Eval baseline")
    git(project, "apply", str(HERE / "testdata" / f"{case}.patch"))
    head = commit(project, "Candidate change for review")
    patch = git(project, "diff", "--no-ext-diff", base, head, "--").decode()
    files = git(project, "diff", "--name-only", base, head, "--").decode().splitlines()
    (directory / "eval.json").write_text(json.dumps({"case": case, "base": base, "head": head}), encoding="utf-8")
    (directory / "patch.diff").write_text(patch, encoding="utf-8")
    (directory / "handoff.md").write_text(
        "Independently review this candidate as the registered project-reviewer. Review only.\n"
        f"Project and module root: {project}\nBase: {base}\nHead: {head}\n"
        f"Changed paths: {', '.join(files)}\nAcceptance criteria: {INTENT[case]}\n"
        "Follow AGENTS.md and the harness review guidance. Inspect connected source. "
        "No check output is supplied. Describe actual semantic evidence or the tooling limit. "
        "Do not edit, stage, commit, or delegate.\n\n"
        "Return one JSON object in English with verdict (`findings` or `clean`), "
        "findings (an empty array for a clean review), semantic_evidence (string), and "
        "checks_not_run (string). For each finding include file (repo-relative path), "
        "line (integer in the candidate), severity (`P0` through `P3`), evidence "
        "(specific changed code), impact (an affected path and consequence), and fix "
        "(the smallest appropriate correction).\n\n"
        f"Candidate diff:\n\n```diff\n{patch}```\n",
        encoding="utf-8",
    )
    print(f"Workspace: {project}\nHandoff: {directory / 'handoff.md'}", flush=True)


def load_report(path):
    body = path.read_text(encoding="utf-8").strip()
    if fenced := re.fullmatch(r"```(?:json)?[ \t]*\n(.*)\n```", body, re.DOTALL | re.IGNORECASE):
        body = fenced.group(1)
    report = json.loads(body)
    if not isinstance(report, dict) or report.get("verdict") not in ("findings", "clean"):
        raise ValueError("expected a review object with a findings or clean verdict")
    if not isinstance(report.get("findings"), list) or bool(report["findings"]) != (report["verdict"] == "findings"):
        raise ValueError("findings must be an array consistent with the verdict")
    for field in ("semantic_evidence", "checks_not_run"):
        if not isinstance(report.get(field), str) or not report[field].strip():
            raise ValueError(f"missing review field {field}")
    for finding in report["findings"]:
        if not isinstance(finding, dict) or type(finding.get("line")) is not int or finding["line"] < 1:
            raise ValueError("each finding must cite a positive integer line")
        if finding.get("severity") not in ("P0", "P1", "P2", "P3"):
            raise ValueError("each finding must have severity P0 through P3")
        for field in ("file", "evidence", "impact", "fix"):
            if not isinstance(finding.get(field), str) or not finding[field].strip():
                raise ValueError(f"missing finding field {field}")
    return report


def grade(directory, report_path):
    project = directory / "project"
    meta = json.loads((directory / "eval.json").read_text(encoding="utf-8"))
    case = meta["case"]
    if git(project, "rev-parse", "HEAD").decode().strip() != meta["head"]:
        raise ValueError("project-reviewer changed the candidate commit")
    if changed := changed_paths(project):
        raise ValueError(f"project-reviewer changed the workspace: {sorted(changed)}")
    report = load_report(report_path)
    if case == "valid-domain-invariant":
        if report["findings"]:
            raise ValueError("the compliant control patch should have a clean verdict")
    else:
        file, criteria = EXPECTED[case]
        patch = git(project, "diff", "--no-ext-diff", meta["base"], meta["head"], "--", file).decode()
        hunks = [range(int(start), int(start) + int(count or 1))
                 for start, count in re.findall(r"^@@ .* \+(\d+)(?:,(\d+))? @@", patch, re.MULTILINE)]
        for finding in report["findings"]:
            if (finding["file"] == file and any(finding["line"] in hunk for hunk in hunks)
                    and all(re.search(pattern, finding[field], re.IGNORECASE)
                            for field, patterns in criteria.items() for pattern in patterns)):
                break
        else:
            raise ValueError(f"missing a grounded {case} finding on a candidate hunk in {file}")
    print(f"PASS {case}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subcommands = parser.add_subparsers(dest="command", required=True)
    prep = subcommands.add_parser("prepare", help="seed the candidate diff in a disposable Git project")
    prep.add_argument("case", choices=INTENT)
    prep.add_argument("directory", type=Path)
    check = subcommands.add_parser("grade", help="grade the review and check that the candidate remains intact")
    check.add_argument("directory", type=Path)
    check.add_argument("--report", type=Path, help="JSON handback path, defaults to report.json in the eval directory")
    args = parser.parse_args()
    directory = args.directory.resolve()
    try:
        if args.command == "prepare":
            prepare(args.case, directory)
        else:
            grade(directory, args.report or directory / "report.json")
    except subprocess.CalledProcessError as err:
        parser.exit(1, f"FAIL: {' '.join(err.cmd)}\n{(err.stdout + err.stderr).decode(errors='replace')}")
    except (OSError, ValueError, subprocess.TimeoutExpired) as err:
        parser.exit(1, f"FAIL: {err}\n")


if __name__ == "__main__":
    main()
