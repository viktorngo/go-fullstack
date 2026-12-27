---
name: project-verify
description: Verify the final project change before reporting completion or a successful fix. Match claims to current command results and explicitly report failed or unrun checks.
---
# Verify final source

Read [principles](../../agent-harness/instructions/principles.md) and
[testing guidance](../../agent-harness/references/testing.md). Inspect the final diff against
the request: affected callers, tests, fixtures, configuration, and unrelated edits.
Respect generated/excluded areas. Check formatting even if a hook normally does
it: the hook misses files written by shell commands, so `gofmt -l cmd internal`
must print nothing.

Identify the affected components and their build, test, and static-check commands.
Run the checks from the appropriate directories with the required environment.
For Go changes, run `go test ./...`, `go vet ./...` and `make lint-arch` when the
Makefile has that target. Its first run downloads the tool. For frontend changes, use the verification steps in
[frontend-change](../frontend-change/SKILL.md). For a schema, migration or query
change, run the MySQL tests that
[testing guidance](../../agent-harness/references/testing.md) describes; `go test ./...` skips
them without `MYSQL_TEST_DSN`. Include targeted regression
evidence and concurrency checks when warranted. Obtain authorization before
installing tools or starting external services.

Passing tests do not show that the images build or that the processes start.
[Testing guidance](../../agent-harness/references/testing.md) says which changes
need these two checks:

- **Images**: run `docker compose build`.
- **Running stack**: ask the user for permission to run
  `docker compose up --build -d --wait`, then exercise the change. Ask before
  you report the work as done, not after.

If Docker is unavailable or the user declines, list the check as not run. Do not
call the change ready to run or deploy.

For planned features, also check every acceptance criterion of the spec, the
plan's boxes, and the actual commits.

Read full relevant output and exit status. Report pre-existing and new failures
without hiding either. A source edit after checks can invalidate evidence; rerun
the affected checks before describing the final code as passing. It also outdates
a review: send a fix made after the last review back to project-reviewer when the
work needed one. LSP diagnostics,
mock results, and another agent's success claim do not substitute for these checks.

Return what changed, checks with commands/cwd/status, what they establish, and
failed/unrun checks and remaining limits in the user's language. Completion claims
must stay within that evidence. A blocked check is not a pass.
Do not infer untested behavior solely from a package having no local test files;
cross-package tests may exercise it.
