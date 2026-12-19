#!/bin/bash
# Command hook: stdout is protocol JSON; diagnostics belong on stderr.
set -eu
quiet() { printf '{}\n'; exit 0; }
command -v jq >/dev/null 2>&1 || { printf 'agent-harness: jq is missing; session context not loaded.\n' >&2; quiet; }
payload=$(cat)
printf '%s' "$payload" | jq -e 'type == "object" and .hook_event_name == "SessionStart" and ((.cwd == null) or (.cwd | type == "string"))' >/dev/null 2>&1 || quiet
plugin_root=${CLAUDE_PLUGIN_ROOT:-$(cd "$(dirname "$0")/.." && pwd -P)}
for file in principles workflow; do
  [ -f "$plugin_root/instructions/$file.md" ] || { printf 'agent-harness: packaged instructions are missing.\n' >&2; quiet; }
done
context=$(cat "$plugin_root/instructions/workflow.md" "$plugin_root/instructions/principles.md")
context="$context

Plugin resources: $plugin_root/instructions and $plugin_root/references.
Use the agent-harness: prefix for plugin skills and agents.
Commit gate: bash \"$plugin_root/scripts/commit-gate.sh\" prepare or check.
LSP status is unverified until an actual semantic query succeeds in this session."
if ! command -v gopls >/dev/null 2>&1; then
  context="$context
gopls is not on PATH. Report semantic fallback limits; do not install tools automatically."
fi
jq -nc --arg context "$context" '{hookSpecificOutput:{hookEventName:"SessionStart",additionalContext:$context}}'
