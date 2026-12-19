"""Build disposable Git snapshots with the template and both agent integrations."""

import os
from pathlib import Path
import shutil
import subprocess

ROOT = Path(__file__).resolve().parents[1]


def run(cwd, *args, env=None):
    return subprocess.run(args, cwd=cwd, env=env, check=True, capture_output=True, timeout=180).stdout


def git(project, *args):
    return run(project, "git", "-c", "core.hooksPath=/dev/null", *args)


def seed_project(directory):
    directory.mkdir()
    project = directory / "project"
    project.mkdir()
    for name in ("AGENTS.md", "go.mod", "go.sum"):
        shutil.copyfile(ROOT / name, project / name)
    # The skeleton lives in scaffold/base; Go sources there end in .tmpl.
    base = "scaffold/base/"
    for raw in git(ROOT, "ls-files", "-z", "--", base + "api/", base + "internal/").split(b"\0"):
        if raw:
            name = os.fsdecode(raw)
            target = project / name.removeprefix(base).removesuffix(".tmpl")
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(ROOT / name, target)

    harness = ROOT / "scaffold/agent-harness"
    for name in (".agents", ".claude", ".codex"):
        shutil.copytree(harness / name, project / name)
    shutil.copyfile(project / ".claude/agent-harness/scripts/commit-gate.sh",
                    project / ".codex/agent-harness/commit-gate.sh")
    git(project, "init", "-q")
    return project


def commit(project, message):
    git(project, "add", "--force", "--all")
    git(project, "-c", "user.name=Agent Harness Eval", "-c", "user.email=eval@example.invalid",
        "commit", "-qm", message, "--no-gpg-sign")
    return git(project, "rev-parse", "HEAD").decode().strip()


def changed_paths(project):
    status = git(project, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
    return {os.fsdecode(entry[3:]) for entry in status.split(b"\0") if entry}
