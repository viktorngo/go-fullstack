# Test Todo OAuth2 with Keycloak

Run this from the repository root with Docker, Go, Bash, curl, and OpenSSL.

> Dormant: this demo still describes the removed Todo example and has not
> caught up with the Order API. Its Go test (`TestKeycloakOAuth2`) was removed
> with the Todo code, so the script exits with a message, and the realm still
> defines `todo.*` scopes and the `todo-api` audience. The Order example uses
> `orders.read`, `orders.write`, `inventory.read`, `inventory.write` and the
> `order-api` audience; its README lists them. See
> [Dormant demo entry points](../../../README.md#dormant-demo-entry-points).

```sh
bash demos/examples/keycloak/smoke.sh
```

The script starts Keycloak 26.8.3 on a temporary HTTPS loopback port and
imports the [Todo realm](todo-realm.json). It generates the TLS certificate
and both client secrets for that run. The Go test trusts the temporary
certificate within its own process, starts the Todo REST and gRPC servers
with SQLite, and obtains real access tokens using the client credentials
grant. The script removes its container and temporary files on exit.

| Request | REST | gRPC |
| --- | --- | --- |
| List without a token | 401 | `Unauthenticated` |
| List as `todo-reader` | 200 | `OK` |
| Create as `todo-reader` | 403 | `PermissionDenied` |
| Create as `todo-writer` | 200 | `OK` |

## Configure an existing Keycloak realm

1. Create OIDC client scopes `todo.read` and `todo.write`. Enable **Include in
   token scope** for each.
2. Create a client scope named `todo-audience` with an **Audience** mapper. Set
   **Included Custom Audience** to `todo-api` and enable **Add to access token**.
3. Create confidential clients `todo-reader` and `todo-writer` with
   **Service accounts roles** enabled. Assign `todo-audience` and `todo.read`
   as default scopes for both clients. Also assign `todo.write` to the writer.
   Store each client's secret separately.
4. In each client's **Advanced → Fine grain OpenID Connect configuration**,
   enable **Use "at+jwt" as access token header type**.
   [Keycloak release notes](https://www.keycloak.org/2025/04/keycloak-2620-released)

For a realm served at `https://sso.example.com/realms/todo`, configure the
API with the exact `issuer` and `jwks_uri` from the realm's OIDC discovery
document at `/realms/todo/.well-known/openid-configuration`.

```sh
export KRATOS_OAUTH2_ENABLED=true
export KRATOS_OAUTH2_ISSUER=https://sso.example.com/realms/todo
export KRATOS_OAUTH2_JWKS_URL=https://sso.example.com/realms/todo/protocol/openid-connect/certs
export KRATOS_OAUTH2_AUDIENCE=todo-api
export KRATOS_OAUTH2_SIGNING_ALG=RS256
```

The API needs a TLS trust store that trusts Keycloak's certificate. Start the
Todo API with those environment variables. Then use curl and jq to request a
reader token. Curl prompts for the reader's client secret.

```sh
ACCESS_TOKEN=$(
  curl --fail --silent --show-error --user todo-reader \
    --data 'grant_type=client_credentials' \
    "$KRATOS_OAUTH2_ISSUER/protocol/openid-connect/token" |
    jq -er '.access_token'
)

curl -i -H "Authorization: Bearer $ACCESS_TOKEN" \
  http://127.0.0.1:8000/v1/todos/list

curl -i -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H 'Content-Type: application/json' -d '{"title":"Check write scope"}' \
  http://127.0.0.1:8000/v1/todos/create
```

Expect 200 for the list and 403 for the create. Repeat with a token issued
to `todo-writer` to test a successful create.
