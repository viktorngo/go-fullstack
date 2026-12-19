#!/bin/bash
set -eu
quiet() { printf '{}\n'; exit 0; }
feedback() {
  jq -nc --arg message "$1" '{hookSpecificOutput:{hookEventName:"PostToolUse",additionalContext:$message}}'
  exit 0
}
command -v jq >/dev/null 2>&1 || { printf 'agent-harness: jq is missing; formatting skipped.\n' >&2; quiet; }
payload=$(cat)
printf '%s' "$payload" | jq -e '
  type == "object" and .hook_event_name == "PostToolUse" and
  (.tool_name == "Write" or .tool_name == "Edit") and
  (.tool_input.file_path | type == "string" and length > 0 and
    (contains("\u0000") or contains("\n") or contains("\r") | not)) and
  ((.cwd == null) or (.cwd | type == "string" and
    (contains("\u0000") or contains("\n") or contains("\r") | not)))
' >/dev/null 2>&1 || quiet
[ -n "${CLAUDE_PROJECT_DIR:-}" ] && [ -d "$CLAUDE_PROJECT_DIR" ] || quiet
root=$(cd "$CLAUDE_PROJECT_DIR" && pwd -P) || quiet
[ "$root" != / ] || quiet
file=$(printf '%s' "$payload" | jq -r '.tool_input.file_path')
case "$file" in *.go) ;; *) quiet;; esac
case "$file" in
  /*) ;;
  *) cwd=$(printf '%s' "$payload" | jq -r '.cwd // empty')
     [ -n "$cwd" ] || cwd=$root
     case "$cwd" in /*) ;; *) quiet;; esac
     file="$cwd/$file";;
esac
[ -f "$file" ] && [ ! -L "$file" ] || quiet
parent=$(cd "$(dirname "$file")" && pwd -P) || quiet
file="$parent/$(basename "$file")"
case "$file" in "$root"/*) ;; *) quiet;; esac
case "/${file#"$root"/}/" in */vendor/*) quiet;; esac
if LC_ALL=C grep -Eq '^// Code generated .* DO NOT EDIT\.$' "$file"; then quiet; fi
command -v gofmt >/dev/null 2>&1 || feedback 'gofmt is missing; formatting was not performed. Verify formatting before delivery.'
if output=$(gofmt -w "$file" 2>&1); then
  quiet
else
  feedback "gofmt failed for $file. Fix the source and verify formatting again. $output"
fi
