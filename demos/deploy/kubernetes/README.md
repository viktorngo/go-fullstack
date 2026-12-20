# Kubernetes deployment

> Dormant: this guide and its manifests still describe the removed Todo
> example (`todo-api`, `todo-worker`, `todo.events`, the Todo schema) and have
> not caught up with the Order API. Read them as a pattern, not as a deployment
> of the Order example. See
> [Dormant demo entry points](../../../README.md#dormant-demo-entry-points).

The API Service exposes HTTP on 8000 and gRPC on 9000. Both Deployments
start with two replicas and roll one extra pod at a time while keeping the
desired number available. Kubelet probes use the separate health port 8081.
The API preStop hook gives EndpointSlices and the network three seconds to
remove terminating pods from normal traffic before SIGTERM. The pod
termination period is 30 seconds, including the 15-second application drain
and telemetry flush.

## Prepare the namespace

Provision the existing Todo schema in MySQL 8.4, a Kafka bootstrap endpoint
with the event and DLQ topics, and the Temporal namespace. Create the following
objects in the target namespace before deploying.

| Object | Required data |
| --- | --- |
| ConfigMap `todo-dependencies` | `KRATOS_KAFKA_BROKERS` with a Kafka bootstrap endpoint and `KRATOS_TEMPORAL_HOST_PORT` with the Temporal address. Optional settings include `KRATOS_KAFKA_GROUP`, `KRATOS_KAFKA_TODO_EVENTS_TOPIC`, `KRATOS_TEMPORAL_NAMESPACE`, `KRATOS_TEMPORAL_TASK_QUEUE`, `KRATOS_TODO_REMINDER_DELAY`, and standard OTLP environment variables. |
| Secret `todo-app-db` | Key `dsn` with the MySQL DSN for the application's DML account, including `parseTime=true`. |
| Secret `todo-migration-db` | Key `url` with a schema-scoped Atlas MySQL URL, such as `mysql://user:password@mysql.example:3306/todo?tls=true`. The account needs schema inspection and DDL permissions for the application tables, plus permission to create and update `atlas_schema_revisions`. |

Both Secrets must point to the same database. Keep their values in the
namespace's secret manager. The application ConfigMap disables Ent auto-migrate
and SQL debug logging.

## Backlog alerting

Set the OTLP endpoint in `todo-dependencies` and load the
[Todo Prometheus rules](../observability/alerts.yaml) into the environment's
Prometheus. The Kafka worker identity needs permission to describe its consumer
group and source topics to read broker offsets. Preserve the cluster and
namespace labels on metrics when one Prometheus serves multiple deployments.
Configure notification routing in the environment's Alertmanager.

## Release

Use a new image tag or digest for each release.

```sh
bash demos/deploy/kubernetes/deploy.sh "$KUBE_CONTEXT" "$KUBE_NAMESPACE" "$TODO_IMAGE"
```

The script creates a one-shot Job using the same release image as the API and
worker. The Job runs `./server migrate` with the Atlas CLI and SQL history from
the image. Atlas applies pending versions. The script waits for Job completion
before applying either Deployment, then waits for both rollouts. The MySQL
database must exist. On an empty database the baseline creates both tables.

### Adopt an existing database

Compare `SHOW CREATE TABLE` output with the [baseline SQL](../../../scaffold/examples/order/deploy/migrations)
before the first Atlas deploy. If the schema matches both `001` and `002`,
pass `002` as the fourth argument to `deploy.sh`. If it matches `001` and has
only `todos`, pass `001` so the Job creates `todo_outbox`. Resolve any schema
differences before marking the baseline. Use the three-argument deploy command
after that first run. Keep migrations compatible with the previous workload
image during rolling updates and rollback.

## Verify a rollout under load

Use a test namespace because this probe creates Todo records. Deploy the first
image with the release script, then run the following with a different image
reference. The verifier uses `kubectl`, `jq`, Go, and a probe pod running
`python:3.14-alpine`. Set `ROLLOUT_PROBE_IMAGE` to use a mirrored image. Pass
the test namespace's gRPC Ingress hostname, with an optional port (default
`443`). The Ingress must accept gRPC over TLS and route to `todo-api:9000`.
The probe uses the caller's system trust store. If the route requires bearer
authentication, supply `ROLLOUT_GRPC_BEARER_TOKEN` in the environment.

> Dormant: the Todo-era gRPC probe was removed with the Todo example, so the
> script exits with a message. See
> [Dormant demo entry points](../../../README.md#dormant-demo-entry-points).

```sh
bash demos/deploy/kubernetes/verify-rollout.sh \
  "$TEST_CONTEXT" "$TEST_NAMESPACE" "$NEXT_TODO_IMAGE" "$TEST_GRPC_INGRESS_HOST"
```

The probe sends concurrent writes through the API Service and holds WebSockets
open on the old API pods. The verifier requires zero failed writes, closed
streams, non-ready terminating API endpoints, continuously ready API endpoints,
and exit code 0 for every replaced API and worker container. From the caller's
machine it also opens fresh bidirectional `SyncTodos` streams before, during,
and after the rollout. Each stream verifies two Todo write responses and a
clean close. The final stream deletes the Todo created by the gRPC preflight.
