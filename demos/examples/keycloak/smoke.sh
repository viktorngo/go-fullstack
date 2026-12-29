#!/usr/bin/env bash
set -euo pipefail

example_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
cd "$example_dir/../../.."

# Dormant: TestKeycloakOAuth2 was removed with the Todo example, and this demo
# has not caught up with the Order API. See demos/README.md, "Dormant demo entry points".
if [[ ! -f cmd/server/keycloak_e2e_test.go ]]; then
  printf 'demos/examples/keycloak/smoke.sh is dormant: its Todo-era test was removed with the Todo example, and the Keycloak demo has not caught up with the Order API.\n' >&2
  exit 1
fi

work_dir=$(mktemp -d)
container=
cleanup() {
  status=$?
  if [[ -n "$container" ]]; then
    if [[ "$status" != 0 ]]; then
      docker logs --tail 80 "$container" >&2 || true
    fi
    docker rm -f "$container" >/dev/null || true
  fi
  rm -rf "$work_dir"
}
trap cleanup EXIT

openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj "/CN=127.0.0.1" \
  -addext "subjectAltName=IP:127.0.0.1" -out "$work_dir/localhost.crt" \
  -keyout "$work_dir/localhost.key" 2>"$work_dir/openssl.log" || {
    cat "$work_dir/openssl.log" >&2
    exit 1
  }
# The non-root container reads this key through a read-only mount of the file.
chmod 644 "$work_dir/localhost.key"
KEYCLOAK_SMOKE_READER_SECRET=$(openssl rand -hex 24)
KEYCLOAK_SMOKE_WRITER_SECRET=$(openssl rand -hex 24)
export KEYCLOAK_SMOKE_READER_SECRET KEYCLOAK_SMOKE_WRITER_SECRET

container=$(docker run -d -p 127.0.0.1::8443 \
  -e KEYCLOAK_SMOKE_READER_SECRET -e KEYCLOAK_SMOKE_WRITER_SECRET \
  -v "$example_dir/todo-realm.json:/opt/keycloak/data/import/todo-realm.json:ro" \
  -v "$work_dir/localhost.crt:/tmp/todo-localhost.crt:ro" \
  -v "$work_dir/localhost.key:/tmp/todo-localhost.key:ro" \
  quay.io/keycloak/keycloak:26.8.3 start-dev --import-realm --http-enabled=false \
  --https-certificate-file=/tmp/todo-localhost.crt --https-certificate-key-file=/tmp/todo-localhost.key)

address=$(docker port "$container" 8443/tcp)
export KEYCLOAK_SMOKE_ISSUER="https://$address/realms/todo"
export KEYCLOAK_SMOKE_CA="$work_dir/localhost.crt"

for ((attempt = 0; attempt < 90; attempt++)); do
  if curl --silent --fail --max-time 2 --cacert "$KEYCLOAK_SMOKE_CA" \
    "$KEYCLOAK_SMOKE_ISSUER/.well-known/openid-configuration" >/dev/null; then
    go test -tags keycloak_e2e -count=1 -v ./cmd/server -run '^TestKeycloakOAuth2$'
    exit
  fi
  if [[ "$(docker inspect -f '{{.State.Running}}' "$container")" != true ]]; then
    break
  fi
  sleep 1
done

echo "Keycloak discovery endpoint did not become ready" >&2
exit 1
