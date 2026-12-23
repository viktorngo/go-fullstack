#!/bin/bash
# Record the reviewer's verdict in the commit gate. This hook never blocks; it
# tells the user when an approval was not recorded.
set -euo pipefail
if ! command -v jq >/dev/null 2>&1; then
  printf '{"systemMessage": "Agent Harness: jq is not installed, so reviewer approvals cannot be recorded. Install jq, then request the review again."}\n'
  exit 0
fi
payload=$(cat)
message=

# Claude can deliver its report through a tool before the reviewer stops.
# Save that report separately. Only SubagentStop can record approval.
record() {
  local agent cwd git_dir kit_root mode filter
  agent=$(jq -er 'select(.agent_type == "project-reviewer")
    | .agent_id | strings | select(length > 0)' <<< "$payload") || return 0
  case "$(jq -r '.hook_event_name' <<< "$payload")" in
    PostToolUse)
      mode=record-handback
      filter='select(.tool_name == "SubagentHandback") | .tool_input.message | strings' ;;
    SubagentStop)
      mode=record-review
      filter='.last_assistant_message | strings' ;;
    *) return 0 ;;
  esac
  kit_root=$(cd "$(dirname "$0")/.." && pwd -P)
  cwd=$(jq -er '.cwd | strings | select(length > 0)' <<< "$payload") && cd "$cwd" || return 0
  git_dir=$(git rev-parse --absolute-git-dir 2>/dev/null) || return 0
  [ -f "$git_dir/agent-harness/current" ] || [ -f "$git_dir/go-harness/current" ] || return 0
  message=$(jq -r "$filter" <<< "$payload" |
    bash "$kit_root/scripts/commit-gate.sh" "$mode" "$agent" 2>&1 >/dev/null) ||
    message=${message:-The commit gate could not record the review.}
}

record
if [ -n "$message" ]; then
  jq -n --arg message "$message" '{systemMessage: $message}'
else
  printf '{}\n'
fi
