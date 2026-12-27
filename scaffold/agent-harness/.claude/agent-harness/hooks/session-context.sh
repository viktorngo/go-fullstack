#!/bin/bash
# SessionStart hook: tell Claude what this project has right now. The standing
# rules are in instructions/project.md. Stdout is protocol JSON.
set -eu
if ! command -v jq >/dev/null 2>&1; then
  printf '{"systemMessage": "Agent Harness: jq is not installed, so the harness hooks do not work. Install jq and restart the session."}\n'
  exit 0
fi
project=$(cd "$(dirname "$0")/../../.." && pwd -P)
cd "$project"
context=
add() { context="$context$1"$'\n'; }

components=$(jq -er '[.components[]] | join(", ") | select(. != "")' .boilerplate.json 2>/dev/null) || components=
if [ -n "$components" ]; then
  add "Installed components: $components."
else
  add 'Installed components are unknown. Run go-fullstack list.'
fi

# Newest first: plan names start with their date.
shown=0
while IFS= read -r plan; do
  [ -f "$plan" ] || continue
  open=$(grep -cE '^[[:space:]]*[-*] \[ \]' "$plan") || continue
  status=$(grep -m1 -E '^[*_[:space:]]*Status[*_]*:' "$plan" | sed 's/[*_]//g' | cut -c1-60) || status=
  add "Unfinished plan: $plan (${status:-no Status line}, $open open)."
  shown=$((shown + 1))
  [ "$shown" -lt 3 ] || break
done < <(printf '%s\n' docs/plans/*.md | sort -r)

if ! command -v git >/dev/null 2>&1; then
  add 'Git is not installed, so work cannot be committed.'
elif ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  add 'This project is not a Git repository. Do not initialize one unless the user asks.'
else
  hook=$(git rev-parse --git-path hooks/pre-commit)
  if ! grep -Eqs 'Agent Harness Kit pre-commit hook|commit-gate\.sh' "$hook"; then
    add 'The commit gate is not installed. When committing Go or proto changes, tell the user once that they can run: bash .claude/agent-harness/scripts/commit-gate.sh install'
  fi
fi
# gopls on PATH does not mean that this session has the LSP tool: the plugin
# that provides it may not be loaded, and a hook cannot see the tool list.
if command -v gopls >/dev/null 2>&1; then
  add 'Go symbols: use the LSP tool; look for it among the deferred tools too. If this session has none, run gopls in Bash, for example `gopls references file.go:line:column`, and say that the LSP tool is missing.'
else
  add 'gopls is not on PATH. Navigate Go code with text search and say so.'
fi

jq -nc --arg context "$context" '{hookSpecificOutput:{hookEventName:"SessionStart",additionalContext:$context}}'
