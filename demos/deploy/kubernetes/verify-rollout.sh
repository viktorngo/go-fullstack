#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 4 || -z $1 || -z $2 || ! $3 =~ ^[[:alnum:]][[:alnum:]./_:@-]*$ || -z $4 ]]; then
  printf 'Usage: bash %s <test-context> <test-namespace> <next-image-ref> <grpc-ingress-host[:port]>\n' "$0" >&2
  exit 2
fi

kube=(kubectl --context "$1" --namespace "$2")
directory=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# Dormant: the gRPC probe (tag rollout_probe) was removed with the Todo example,
# and this demo has not caught up with the Order API. See demos/README.md,
# "Dormant demo entry points".
if [[ ! -f $directory/rollout_grpc.go ]]; then
  printf 'verify-rollout.sh is dormant: its Todo-era gRPC probe was removed with the Todo example, and the Kubernetes demo has not caught up with the Order API.\n' >&2
  exit 1
fi
probe="todo-rollout-probe-$RANDOM-$RANDOM"
probe_image=${ROLLOUT_PROBE_IMAGE:-python:3.14-alpine}
if [[ ! $probe_image =~ ^[[:alnum:]][[:alnum:]./_:@-]*$ ]]; then
  printf 'Invalid rollout probe image\n' >&2
  exit 2
fi
temp=$(mktemp -d)

cleanup() {
  if [[ -n ${grpc_watch:-} ]]; then
    touch "$temp/grpc-stop"
    wait "$grpc_watch" || true
  fi
  if [[ -n ${pod_watch:-} ]]; then kill "$pod_watch" 2>/dev/null || true; fi
  if [[ -n ${endpoint_watch:-} ]]; then kill "$endpoint_watch" 2>/dev/null || true; fi
  if [[ ${probe_created:-false} == true ]]; then
    "${kube[@]}" delete pod "$probe" --ignore-not-found --wait=false >/dev/null || true
    "${kube[@]}" delete configmap "$probe" --ignore-not-found >/dev/null || true
  fi
  rm -rf "$temp"
}
trap cleanup EXIT

selector='app.kubernetes.io/name=todo-service,app.kubernetes.io/component in (api,worker)'
"${kube[@]}" rollout status deployment/todo-api --timeout=90s
"${kube[@]}" rollout status deployment/todo-worker --timeout=90s
if ! "${kube[@]}" get deployment todo-api todo-worker -o json |
  jq -e --arg image "$3" 'all(.items[]; .spec.template.spec.containers[0].image != $image)' >/dev/null; then
  printf 'The next image reference must differ from both deployed images\n' >&2
  exit 1
fi
(cd "$directory" && go build -tags rollout_probe -o "$temp/grpc-probe" .)
grpc_todo=$("$temp/grpc-probe" "$4" before '')
printf 'Verified SyncTodos through the gRPC Ingress before rollout\n'
pods=$("${kube[@]}" get pods -l "$selector" -o json)
old_pods=$(jq -c '[.items[] | select(.metadata.deletionTimestamp == null) | .metadata.name]' <<< "$pods")
old_api_pods=$(jq -c '[.items[] | select(.metadata.deletionTimestamp == null and .metadata.labels["app.kubernetes.io/component"] == "api") | .metadata.name]' <<< "$pods")
api_ips=$(jq -er '[.items[] | select(.metadata.deletionTimestamp == null and .metadata.labels["app.kubernetes.io/component"] == "api") | .status.podIP] | join(",") | select(length > 0)' <<< "$pods")

"${kube[@]}" get pods -l "$selector" --watch --output-watch-events -o json > "$temp/pods.json" &
pod_watch=$!
"${kube[@]}" get endpointslices -l kubernetes.io/service-name=todo-api --watch --output-watch-events -o json > "$temp/endpoints.json" &
endpoint_watch=$!

"${kube[@]}" create configmap "$probe" --from-file=probe.py="$directory/rollout-probe.py"
probe_created=true
"${kube[@]}" create -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: $probe
spec:
  automountServiceAccountToken: false
  restartPolicy: Never
  activeDeadlineSeconds: 380
  terminationGracePeriodSeconds: 2
  containers:
    - name: probe
      image: "$probe_image"
      command: ["python", "-u", "/probe/probe.py"]
      env:
        - name: OLD_API_IPS
          value: "$api_ips"
        - name: PROBE_NAME
          value: "$probe"
      securityContext:
        runAsNonRoot: true
        runAsUser: 1001
        runAsGroup: 1001
        allowPrivilegeEscalation: false
        seccompProfile:
          type: RuntimeDefault
        capabilities:
          drop: ["ALL"]
      volumeMounts:
        - name: probe
          mountPath: /probe
          readOnly: true
  volumes:
    - name: probe
      configMap:
        name: $probe
EOF
"${kube[@]}" wait --for=condition=Ready --timeout=60s "pod/$probe"
ready_deadline=$((SECONDS + 30))
until (( SECONDS >= ready_deadline )); do
  if "${kube[@]}" logs "pod/$probe" | grep '^LOAD_READY$' >/dev/null; then break; fi
  sleep 1
done
if ! "${kube[@]}" logs "pod/$probe" | grep '^LOAD_READY$' >/dev/null; then
  "${kube[@]}" logs "pod/$probe" >&2 || true
  exit 1
fi

(
  while [[ ! -e $temp/grpc-stop ]]; do
    "$temp/grpc-probe" "$4" during "$grpc_todo" >/dev/null || exit 1
    touch "$temp/grpc-observed"
    sleep 1
  done
) &
grpc_watch=$!
bash "$directory/deploy.sh" "$1" "$2" "$3"
read -r -a old_resources <<< "$(jq -r 'map("pod/" + .) | join(" ")' <<< "$old_pods")"
"${kube[@]}" wait --for=delete --timeout=50s "${old_resources[@]}"
touch "$temp/grpc-stop"
wait "$grpc_watch"
unset grpc_watch
if [[ ! -e $temp/grpc-observed ]]; then
  printf 'No SyncTodos probe completed during rollout\n' >&2
  exit 1
fi
"$temp/grpc-probe" "$4" after "$grpc_todo" >/dev/null
printf 'Verified SyncTodos through the gRPC Ingress during and after rollout\n'
"${kube[@]}" exec "$probe" -- touch /tmp/stop
if ! "${kube[@]}" wait --for=jsonpath='{.status.phase}'=Succeeded --timeout=30s "pod/$probe"; then
  "${kube[@]}" logs "pod/$probe" >&2 || true
  exit 1
fi
"${kube[@]}" logs "pod/$probe"
kill "$pod_watch" "$endpoint_watch" 2>/dev/null || true
wait "$pod_watch" "$endpoint_watch" 2>/dev/null || true
unset pod_watch endpoint_watch

if ! jq -es --argjson old "$old_pods" '
  map(.object | {name: .metadata.name, exits: [.status.containerStatuses[]? | select(.name == "todo-service") | .state.terminated.exitCode]}) as $events |
  all($old[]; . as $pod | any($events[]; .name == $pod and .exits == [0]))
' "$temp/pods.json" >/dev/null; then
  printf 'A terminating application pod was not observed exiting with code 0\n' >&2
  exit 1
fi
if ! jq -es --argjson old "$old_api_pods" '
  [.[] | select(.type != "DELETED") | .object.endpoints // []] as $events |
  ($events | length) > 0 and
  all($events[]; any(.[]; .conditions.ready == true)) and
  all($old[]; . as $pod | any($events[][]; .targetRef.name == $pod and .conditions.terminating == true and .conditions.ready == false))
' "$temp/endpoints.json" >/dev/null; then
  printf 'EndpointSlices did not show continuous readiness and non-ready terminating API endpoints\n' >&2
  exit 1
fi
printf 'Verified all old pods exited with code 0 and API retained ready endpoints throughout rollout\n'
