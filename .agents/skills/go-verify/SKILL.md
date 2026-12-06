---
name: go-verify
description: Verify the final Go change before reporting completion or a successful fix. Match claims to current command results and explicitly report failed or unrun checks.
---
# Verify final source

Read [principles](../../instructions/principles.md) and
[testing guidance](../../references/testing.md). Inspect the final diff against
the request: affected callers, tests, fixtures, configuration, and unrelated edits.
Respect generated/excluded areas. Check formatting even if a hook normally does it.

Identify the project's commands and module root. Run the required build/tests and
relevant static checks with the correct tags/environment. For a simple module
without project commands, consider `go test ./...` and `go vet ./...`. Include
targeted regression evidence and concurrency checks when warranted. Do not silently
download new tools or start external services.

Read full relevant output and exit status. Report pre-existing and new failures
without hiding either. A source edit after checks can invalidate evidence; rerun
the affected checks before describing the final code as passing. LSP diagnostics,
mock results, and another agent's success claim do not substitute for these checks.

Return what changed, checks with commands/cwd/status, what they establish, and
failed/unrun checks and remaining limits in the user's language. Completion claims
must stay within that evidence. A blocked check is not a pass.
Do not infer untested behavior solely from a package having no local test files;
cross-package tests may exercise it.
