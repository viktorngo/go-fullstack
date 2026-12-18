#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 3 || $# -gt 4 || -z $1 || -z $2 || ! $3 =~ ^[[:alnum:]][[:alnum:]./_:@-]*$ || ( $# == 4 && ! $4 =~ ^[0-9]+$ ) ]]; then
  printf 'Usage: bash %s <kube-context> <namespace> <image-ref> [baseline-version]\n' "$0" >&2
  exit 2
fi

kube=(kubectl --context "$1" --namespace "$2")
image=$3
directory=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
render=$(mktemp -d)
trap 'rm -rf "$render"' EXIT

cp -R "$directory/app" "$render/app"
cat >> "$render/app/kustomization.yaml" <<EOF
patches:
  - target:
      kind: Deployment
    patch: |-
      - op: replace
        path: /spec/template/spec/containers/0/image
        value: "$image"
EOF
kubectl kustomize "$render/app" > "$render/workloads.yaml"

"${kube[@]}" get configmap todo-dependencies -o name
"${kube[@]}" apply --dry-run=server -f "$render/workloads.yaml" >/dev/null

baseline_args=
if [[ $# == 4 ]]; then
  baseline_args=", \"-baseline\", \"$4\""
fi
sed -e "s|image: todo-service:replace-me|image: $image|" \
  -e "s|args: \[\"migrate\"\]|args: [\"migrate\"$baseline_args]|" \
  "$directory/migration-job.yaml" > "$render/migration-job.yaml"

job=$("${kube[@]}" create -f "$render/migration-job.yaml" -o name)
if ! "${kube[@]}" wait --for=condition=complete --timeout=190s "$job"; then
  "${kube[@]}" describe "$job" >&2 || true
  "${kube[@]}" logs "$job" >&2 || true
  exit 1
fi
"${kube[@]}" logs "$job" || true

"${kube[@]}" apply -f "$render/workloads.yaml"
"${kube[@]}" rollout status deployment/todo-api --timeout=190s
"${kube[@]}" rollout status deployment/todo-worker --timeout=190s
