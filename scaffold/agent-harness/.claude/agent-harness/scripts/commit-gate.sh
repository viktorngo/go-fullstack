#!/bin/bash
# Agent Harness Kit pre-commit hook and staged-review workflow.
set -euo pipefail

fail() { printf 'agent-harness: %s\n' "$*" >&2; exit 1; }
mode=${1:-guard}
if [ "$#" -gt 0 ]; then shift; fi
script="$(cd "$(dirname "$0")" && pwd -P)/${0##*/}"
root=$(git rev-parse --show-toplevel)
cd "$root"
git_dir=$(git rev-parse --absolute-git-dir)
state="$git_dir/agent-harness"
approval_marker=AGENT_HARNESS_REVIEW
# Share review state and approvals with a previously installed integration.
if [ -f .claude/go-harness/scripts/commit-gate.sh ] || [ -f .codex/go-harness/commit-gate.sh ]; then
  state="$git_dir/go-harness"
  approval_marker=GO_HARNESS_REVIEW
fi

hook_path() {
  if git config --get core.hooksPath >/dev/null; then
    fail 'core.hooksPath is configured; integrate commit-gate.sh guard into the existing pre-commit hook.'
  fi
  git rev-parse --git-path hooks/pre-commit
}

if [ "$mode" = install ]; then
  [ "$#" -eq 0 ] || fail 'usage: commit-gate.sh install'
  hook=$(hook_path)
  if [ ! -L "$hook" ] && [ -x "$hook" ] && cmp -s "$script" "$hook"; then
    printf 'Agent Harness pre-commit is already installed.\n'
    exit 0
  fi
  mkdir -p "$(dirname "$hook")"
  [ ! -e "$hook" ] && [ ! -L "$hook" ] || fail "Existing hook left intact: $hook"
  # Publish a complete executable without ever replacing a concurrent install.
  staged_hook=$(mktemp "$(dirname "$hook")/.agent-harness.XXXXXXXX")
  trap 'rm -f "$staged_hook"' EXIT
  cat "$script" > "$staged_hook"
  chmod +x "$staged_hook"
  ln "$staged_hook" "$hook" || fail "Could not install $hook"
  printf 'Installed Agent Harness pre-commit in %s\n' "$hook"
  exit 0
fi

snapshot() {
  tree=$(git write-tree) || fail 'Could not read the staged tree.'
  head=$(git rev-parse --verify -q HEAD || printf 'unborn')
  if [ "$head" = unborn ]; then
    base=$(git hash-object -w -t tree --stdin </dev/null)
  else
    base=$(git rev-parse "$head^{tree}")
  fi
}

go_paths() {
  # Disabling rename detection preserves the old path of a moved Go file.
  git diff --name-only "$@" --no-renames "$base" "$tree" -- \
    ':(glob)**/*.go' ':(glob)**/go.mod' ':(glob)**/go.sum'
}

active_token() {
  [ -f "$state/current" ] && read -r token < "$state/current" || return 1
  [[ "$token" =~ ^review\.[[:alnum:]]+$ ]]
}

active_review() {
  active_token || return 1
  review="$state/$token"
  [ -f "$review/snapshot" ] && [ "$(cat "$review/snapshot")" = "$head $tree" ]
}

check_modules() {
  local checkout=$1 paths=$2 path relative directory module
  local modules=()
  # Resolve module roots against the staged tree, using NUL-delimited paths.
  while IFS= read -r -d '' path; do
    relative=$(dirname -- "$path")
    directory="$checkout"
    if [ "$relative" != . ]; then directory="$directory/$relative"; fi
    while [ ! -f "$directory/go.mod" ]; do
      [ "$directory" != "$checkout" ] || fail "No staged go.mod covers $path."
      directory=$(dirname -- "$directory")
    done
    for module in "${modules[@]+"${modules[@]}"}"; do
      [ "$module" != "$directory" ] || continue 2
    done
    modules+=("$directory")
  done < "$paths"
  for module in "${modules[@]+"${modules[@]}"}"; do
    cd "$module"
    printf 'Checking .%s\n' "${module#"$checkout"}"
    go test -count=1 ./...
    go vet ./...
  done
}

if [ "$mode" = guard ]; then
  snapshot
  changes=$(go_paths)
  [ -n "$changes" ] || exit 0
  active_review || fail 'Stage the final Go diff and run commit-gate.sh prepare before requesting review.'
  [ -s "$review/reviewer" ] || fail 'Wait for project-reviewer to complete and approve this staged diff.'
  [ -f "$review/checked" ] || fail 'Run commit-gate.sh check after review approval before committing.'
  exit 0
fi

case "$mode" in
  prepare)
    # The optional command is captured before review and run only as argv.
    if [ "$#" -gt 0 ]; then
      [ "$1" = -- ] && [ "$#" -gt 1 ] || fail 'usage: commit-gate.sh prepare [-- project-check args...]'
      shift
    fi
    snapshot
    old_token=
    if active_token; then old_token=$token; fi
    [ -n "$(go_paths)" ] || fail 'Stage Go source or Go module changes before preparing review.'
    mkdir -p "$state"
    review=$(mktemp -d "$state/review.XXXXXXXX")
    token=${review##*/}
    printf '%s %s\n' "$head" "$tree" > "$review/snapshot"
    if [ "$#" -gt 0 ]; then printf '%s\0' "$@" > "$review/project-check"; fi
    go_paths -z > "$review/go-paths"
    git diff --binary --full-index --no-ext-diff --no-textconv --no-renames "$base" "$tree" > "$review/patch"
    printf '%s\n' "$token" > "$review/current"
    mv -f "$review/current" "$state/current"
    # Keep the latest active review. In-flight operations on older snapshots
    # have their own tokens and cannot approve the new one.
    if [ -n "$old_token" ]; then rm -rf "$state/$old_token"; fi
    printf 'Patch: %s/patch\nReviewer approval line: %s %s PASS\n' "$review" "$approval_marker" "$token"
    ;;
  record-handback|record-review)
    [ "$#" -eq 1 ] && [[ "$1" =~ ^[[:alnum:]_-]+$ ]] || fail 'Missing or invalid reviewer ID.'
    snapshot
    active_review || exit 0
    # Look only at the final line, so an example or a quoted pass cannot
    # approve a report that actually ends with findings or is incomplete.
    line=$(awk 'NF { line=$0 } END { print line }')
    expected="$approval_marker $token PASS"
    handback="$review/handback-$1"
    if [ "$mode" = record-handback ]; then
      printf '%s\n' "$line" > "$handback"
    else
      if [ -f "$handback" ]; then read -r line < "$handback"; fi
      [ "$line" = "$expected" ] || exit 0
      printf '%s\n' "$1" > "$review/reviewer"
    fi
    ;;
  check)
    [ "$#" -eq 0 ] || fail 'usage: commit-gate.sh check'
    snapshot
    active_review || fail 'The staged snapshot changed. Prepare it and obtain a fresh review.'
    [ -s "$review/reviewer" ] || fail 'Wait for project-reviewer to complete and approve this staged diff.'
    checked_review=$review
    rm -f "$checked_review/checked"
    temp=$(mktemp -d "${TMPDIR:-/tmp}/agent-harness-check.XXXXXXXX")
    trap 'rm -rf "$temp"' EXIT
    mkdir "$temp/tree"
    GIT_INDEX_FILE="$temp/index" git read-tree "$tree"
    GIT_INDEX_FILE="$temp/index" git checkout-index --all --ignore-skip-worktree-bits --prefix="$temp/tree/"

    (
      # Do not pass the original repository's Git paths into project checks.
      local_git_env=$(git rev-parse --local-env-vars)
      # These are variable names emitted by Git, not values or shell code.
      unset $local_git_env
      # An explicit workspace outside the snapshot could test different code.
      if [ "${GOWORK:-}" != off ]; then unset GOWORK; fi
      if [ -f "$checked_review/project-check" ]; then
        cd "$temp/tree"
        args=()
        while IFS= read -r -d '' argument; do args+=("$argument"); done < "$checked_review/project-check"
        "${args[@]}"
      else
        check_modules "$temp/tree" "$checked_review/go-paths"
      fi
    )
    snapshot
    active_review && [ "$review" = "$checked_review" ] || fail 'The staged snapshot changed while checking. Review it again.'
    touch "$checked_review/checked"
    printf 'Agent Harness checks passed for %s.\n' "$tree"
    ;;
  *) fail 'usage: commit-gate.sh {install|prepare|check|guard}' ;;
esac
