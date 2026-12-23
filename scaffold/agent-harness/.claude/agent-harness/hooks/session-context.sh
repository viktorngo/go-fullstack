#!/bin/bash
# Command hook: stdout is protocol JSON; diagnostics belong on stderr.
set -eu
quiet() { printf '{}\n'; exit 0; }
command -v jq >/dev/null 2>&1 || { printf 'agent-harness: jq is missing; session context not loaded.\n' >&2; quiet; }
payload=$(cat)
printf '%s' "$payload" | jq -e 'type == "object" and .hook_event_name == "SessionStart" and ((.cwd == null) or (.cwd | type == "string"))' >/dev/null 2>&1 || quiet
kit_root=$(cd "$(dirname "$0")/.." && pwd -P)
for file in principles workflow; do
  [ -f "$kit_root/instructions/$file.md" ] || { printf 'agent-harness: packaged instructions are missing.\n' >&2; quiet; }
done
context=$(cat "$kit_root/instructions/workflow.md" "$kit_root/instructions/principles.md")
context="$context

Harness resources: $kit_root/instructions and $kit_root/references.
Commit gate: bash \"$kit_root/scripts/commit-gate.sh\" prepare or check.
LSP status is unverified until an actual semantic query succeeds in this session."
if ! command -v gopls >/dev/null 2>&1; then
  context="$context
gopls is not on PATH. Report semantic fallback limits; do not install tools automatically."
fi
jq -nc --arg context "$context" '{hookSpecificOutput:{hookEventName:"SessionStart",additionalContext:$context}}'
