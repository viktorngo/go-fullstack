#!/usr/bin/env python3
"""Prepare a read-only Order exploration and grade project-explorer's handback."""

import argparse
import json
from pathlib import Path
import re
import subprocess
import sys

from cases import CASES

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent))
from workspace import changed_paths, commit, git, seed_project


def prepare(case, directory):
    project = seed_project(directory)
    base = commit(project, "Eval baseline")
    (directory / "eval.json").write_text(json.dumps({"case": case, "base": base}), encoding="utf-8")
    (directory / "handoff.md").write_text(
        "Answer this bounded Go navigation question as the registered project-explorer.\n"
        f"Project and module root: {project}\nSnapshot: {base}\n"
        "Use the applicable AGENTS.md and harness instructions. The snapshot is read-only. "
        "Scope the results to handwritten production source in the question.\n\n"
        f"{CASES[case].question}\n\n"
        "Return one JSON object in English with symbols, relations, queries, and summary. "
        "A symbol object has symbol, file, and line. A relation object has kind, from, to, file, and line. "
        "Use Go identifiers as package.Receiver.Method (strip pointer and parentheses) or package.Function. "
        "Use repo-relative file paths and exact, one-based Go source lines. "
        "For kind, use call for a direct statically resolved call, registration for a method value "
        "passed as a callback, or implementation from a concrete method to the port method. "
        "Cite the call expression, registration, or concrete declaration respectively. "
        "Include only the requested declarations and relations. Each query object has operation, "
        "target (same qualified spelling), status (ok or unavailable), and detail (actual result or limitation). "
        "Report real semantic reference queries for the requested targets. If a tool is unavailable, "
        "report that and use source inspection for the bounded answer. The summary is a short string.\n",
        encoding="utf-8",
    )
    print(f"Workspace: {project}\nHandoff: {directory / 'handoff.md'}", flush=True)


def load_report(path):
    body = path.read_text(encoding="utf-8").strip()
    if fenced := re.fullmatch(r"```(?:json)?[ \t]*\n(.*)\n```", body, re.DOTALL | re.IGNORECASE):
        body = fenced.group(1)
    report = json.loads(body)
    if not isinstance(report, dict) or not isinstance(report.get("summary"), str):
        raise ValueError("expected an exploration report with a summary")
    for name in ("symbols", "relations", "queries"):
        if not isinstance(report.get(name), list) or any(not isinstance(item, dict) for item in report[name]):
            raise ValueError(f"expected an array of objects for {name}")
    return report


def source_locations(project, anchors):
    locations = {}
    for key, (file, fragment) in anchors.items():
        lines = (project / file).read_text(encoding="utf-8").splitlines()
        matches = [i for i, line in enumerate(lines, 1) if fragment in line]
        if len(matches) != 1:
            raise ValueError(f"fixture drift: {file} should contain exactly one {fragment!r}")
        locations[key] = (file, matches[0])
    return locations


def check_locations(project, rows, key_fields, anchors, label):
    expected = source_locations(project, anchors)
    actual = {}
    for row in rows:
        if any(not isinstance(row.get(field), str) for field in (*key_fields, "file")) or type(row.get("line")) is not int:
            raise ValueError(f"invalid {label} row: {row}")
        key = tuple(row[field] for field in key_fields) if len(key_fields) > 1 else row[key_fields[0]]
        if key in actual:
            raise ValueError(f"duplicate {label}: {key}")
        actual[key] = (row["file"], row["line"])
    if missing := expected.keys() - actual.keys():
        raise ValueError(f"missing {label}: {sorted(missing)}")
    if extra := actual.keys() - expected.keys():
        raise ValueError(f"unexpected {label}: {sorted(extra)}")
    for key, location in expected.items():
        if actual[key] != location:
            raise ValueError(f"wrong location for {label} {key}: {actual[key]}, expected {location}")


def grade(directory, report_path):
    project = directory / "project"
    meta = json.loads((directory / "eval.json").read_text(encoding="utf-8"))
    case = CASES[meta["case"]]
    if git(project, "rev-parse", "HEAD").decode().strip() != meta["base"]:
        raise ValueError("project-explorer changed the snapshot commit")
    if changed := changed_paths(project):
        raise ValueError(f"project-explorer changed the workspace: {sorted(changed)}")
    report = load_report(report_path)
    check_locations(project, report["symbols"], ("symbol",), case.symbols, "symbol")
    check_locations(project, report["relations"], ("kind", "from", "to"), case.relations, "relation")
    if any(not re.search(pattern, report["summary"], re.IGNORECASE) for pattern in case.summary_patterns):
        raise ValueError("summary misses a required behavior of the flow")
    successful_refs = {
        query["target"] for query in report["queries"]
        if query.get("status") == "ok" and isinstance(query.get("target"), str)
        and isinstance(query.get("operation"), str) and "reference" in query["operation"].lower()
        and isinstance(query.get("detail"), str) and query["detail"].strip()
    }
    if missing := set(case.reference_targets) - successful_refs:
        raise ValueError(f"source map verified, missing successful semantic references for {sorted(missing)}")
    print(f"PASS {meta['case']}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    subcommands = parser.add_subparsers(dest="command", required=True)
    prep = subcommands.add_parser("prepare", help="seed a read-only exploration workspace")
    prep.add_argument("case", choices=CASES)
    prep.add_argument("directory", type=Path)
    check = subcommands.add_parser("grade", help="check symbol, caller, and location evidence")
    check.add_argument("directory", type=Path)
    check.add_argument("--report", type=Path, help="JSON handback path, defaults to report.json")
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
