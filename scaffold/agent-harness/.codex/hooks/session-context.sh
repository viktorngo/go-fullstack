#!/bin/bash
set -eu
quiet() { printf '{}\n'; exit 0; }
command -v jq >/dev/null 2>&1 || quiet
payload=$(cat)
printf '%s' "$payload" | jq -e '.hook_event_name == "SessionStart"' >/dev/null 2>&1 || quiet
root=$(cd "$(dirname "$0")/../.." && pwd -P)
for name in principles workflow; do [ -f "$root/.agents/instructions/$name.md" ] || quiet; done
context=$(cat "$root/.agents/instructions/principles.md" "$root/.agents/instructions/workflow.md")
context="$context

Codex resources: $root/.agents/instructions and $root/.agents/references.
Read codex-capabilities.md for the actual MCP operations and worker limitations.
Use gopls MCP for Go semantics; ghk_source supplies bounded source reads.
For Go changes across packages, run go-explorer in the foreground. Use the agent
wait tool until go-explorer finishes with its final gopls report before editing.
When invoking go-explorer, go-reviewer or go-implementer, set fork_turns to none
and supply the bounded task, module root, relevant instructions and response language.
Commit gate: bash \"$root/.codex/go-harness/commit-gate.sh\" prepare or check.
Semantic readiness is unverified until a real query succeeds."
jq -nc --arg context "$context" '{hookSpecificOutput:{hookEventName:"SessionStart",additionalContext:$context}}'
