---
name: go-review
description: Review a Go diff for requirements, correctness, tests, and unnecessary complexity, either on request or before handing over a substantial change. Review-only requests do not authorize source edits.
---
# Review a Go change

Read [principles](../../instructions/principles.md). Establish the requested diff
or snapshot and acceptance criteria; do not silently switch from a branch review
to unrelated files. Read changed code and connected callers/tests using
[semantic navigation](../../references/code-navigation.md).

For a requested independent review or substantive logic, API, bug, concurrency,
resource, or transaction change, delegate to go-reviewer with the explicit diff,
project/module root, acceptance criteria, relevant files, existing check output,
known limits, and requested response language. For a trivial understood change,
self-review is sufficient. When callers/types are in scope, also pass the exact
symbol question and require semantic query evidence or an explicit tooling limit.
If delegation is unavailable, apply its checklist and
disclose that the review is not independent.

Validate each finding against the source: provide a concrete input or situation,
location, consequence, severity, and smallest suitable fix. Include missing
requirements and behavioral tests; do not invent findings from style preferences.
Do not claim supplied test evidence was run by the reviewer.

Report findings (or none), reviewed scope, and limitations in the user's language.
Change code only within the user's authorized implementation work. After fixes,
revisit affected findings and use go-verify on the final source. Use
[testing guidance](../../references/testing.md) when assessing tests.
