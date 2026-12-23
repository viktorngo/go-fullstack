"""Build disposable Git snapshots of the Order example with the Claude Code harness."""

import os
from pathlib import Path
import subprocess

ROOT = Path(__file__).resolve().parents[1]


def run(cwd, *args, env=None):
    return subprocess.run(args, cwd=cwd, env=env, check=True, capture_output=True, timeout=180).stdout


def git(project, *args):
    return run(project, "git", "-c", "core.hooksPath=/dev/null", *args)


# The Order example is rendered with the template module, like
# `make example-order`, so its imports match the repository's go.mod.
TEMPLATE_MODULE = "github.com/viktorngo/go-fullstack"
# Backend components only: the evals read and change Go code, not the SPAs.
COMPONENTS = "rest,grpc,consumer,worker,cronjob,agent-harness"


def seed_project(directory, module=TEMPLATE_MODULE, components=COMPONENTS, example="order"):
    """Render a project into directory/project with the CLI and git init it.

    The project's CLAUDE.md, installed with the harness, holds the layering
    contract the roles follow. Without an example it is the empty skeleton.
    """
    directory.mkdir()
    project = directory / "project"
    subprocess.run(
        ("go", "run", ".", "new", str(project), "--module", module, "--components", components,
         *(("--example", example) if example else ())),
        cwd=ROOT, env={**os.environ, "GOWORK": "off"}, stdin=subprocess.DEVNULL,
        check=True, capture_output=True, timeout=300,
    )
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
