#!/bin/bash
set -euo pipefail
bundle=$(cd "$(dirname "$0")/../agent-harness" && pwd -P)
payload=$(cat)
printf '{}\n'
agent=$(jq -er 'select(.hook_event_name == "SubagentStop" and .agent_type == "project-reviewer")
  | .agent_id | strings | select(length > 0)' <<< "$payload") || exit 0
cd "$(jq -er '.cwd | strings | select(length > 0)' <<< "$payload")"
git rev-parse --is-inside-work-tree >/dev/null 2>&1 || exit 0
git_dir=$(git rev-parse --absolute-git-dir)
[ -f "$git_dir/agent-harness/current" ] || [ -f "$git_dir/go-harness/current" ] || exit 0
jq -r '.last_assistant_message | strings' <<< "$payload" |
  bash "$bundle/commit-gate.sh" record-review "$agent"
