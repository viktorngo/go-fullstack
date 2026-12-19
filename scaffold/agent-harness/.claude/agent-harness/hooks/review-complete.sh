#!/bin/bash
set -euo pipefail
payload=$(cat)
printf '{}\n'
agent=$(jq -er 'select(.agent_type == "agent-harness:project-reviewer")
  | .agent_id | strings | select(length > 0)' <<< "$payload") || exit 0
event=$(jq -r '.hook_event_name' <<< "$payload")
cd "$(jq -er '.cwd | strings | select(length > 0)' <<< "$payload")"
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || exit 0
plugin_root=${CLAUDE_PLUGIN_ROOT:-$(cd "$(dirname "$0")/.." && pwd -P)}
git_dir=$(git rev-parse --absolute-git-dir)
[ -f "$git_dir/agent-harness/current" ] || [ -f "$git_dir/go-harness/current" ] || exit 0

# Claude can deliver its report through a tool before the reviewer stops.
# Save that report separately. Only SubagentStop can record approval.
case "$event" in
  PostToolUse)
    jq -r 'select(.tool_name == "SubagentHandback") | .tool_input.message | strings' <<< "$payload" |
      bash "$plugin_root/scripts/commit-gate.sh" record-handback "$agent"
    ;;
  SubagentStop)
    jq -r '.last_assistant_message | strings' <<< "$payload" |
      bash "$plugin_root/scripts/commit-gate.sh" record-review "$agent"
    ;;
esac
