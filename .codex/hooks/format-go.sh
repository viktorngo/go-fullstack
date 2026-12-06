#!/bin/bash
# Format only paths explicitly edited by a successful Codex apply_patch.
set -eu
quiet() { printf '{}\n'; exit 0; }
command -v jq >/dev/null 2>&1 || quiet
payload=$(cat)
printf '%s' "$payload" | jq -e '
  .hook_event_name == "PostToolUse" and .tool_name == "apply_patch" and
  (.tool_input.command | type == "string") and
  (.tool_response | if type == "string" then
    (startswith("Success.") or test("^Exit code: 0\nWall time: [^\n]*\nOutput:\nSuccess\\."))
    else .success == true end)
' >/dev/null 2>&1 || quiet
root=$(cd "$(dirname "$0")/../.." && pwd -P)
[ "$root" != / ] || quiet
cwd=$(printf '%s' "$payload" | jq -r '.cwd // empty')
case "$cwd" in /*) ;; *) quiet;; esac
cwd=$(cd "$cwd" && pwd -P) || quiet
case "$cwd" in "$root"|"$root"/*) ;; *) quiet;; esac
paths=$(printf '%s' "$payload" | jq -r '.tool_input.command | split("\n")[] |
  select(startswith("*** Add File: ") or startswith("*** Update File: ") or startswith("*** Move to: ")) |
  sub("^\\*\\*\\* (Add File|Update File|Move to): "; "")')
message=
while IFS= read -r file; do
  case "$file" in *.go) ;; *) continue;; esac
  case "$file" in *$'\r'*) continue;; esac
  case "$file" in /*) ;; *) file="$cwd/$file";; esac
  [ -f "$file" ] && [ ! -L "$file" ] || continue
  parent=$(cd "$(dirname "$file")" && pwd -P) || continue
  file="$parent/$(basename "$file")"
  case "$file" in "$root"/*) ;; *) continue;; esac
  case "/${file#"$root"/}/" in */vendor/*) continue;; esac
  if LC_ALL=C grep -Eq '^// Code generated .* DO NOT EDIT\.$' "$file"; then continue; fi
  if ! command -v gofmt >/dev/null 2>&1; then
    message="$message gofmt is missing; formatting was not performed."
  elif output=$(gofmt -w "$file" 2>&1); then :
  else message="$message gofmt failed for $file; fix the source and verify again. $output"; fi
done <<EOF
$paths
EOF
if [ -n "$message" ]; then
  jq -nc --arg message "$message" '{hookSpecificOutput:{hookEventName:"PostToolUse",additionalContext:$message}}'
else quiet; fi
