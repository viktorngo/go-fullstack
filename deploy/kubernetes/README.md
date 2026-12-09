# Kubernetes deployment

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
| Secret `todo-migration-db` | Key `client.cnf` with a MySQL `[client]` section specifying `host`, `database`, `user`, `password`, and the environment's TLS settings. The account needs `SELECT` on the required tables and permission to create the outbox table. |

Both Secrets must point to the same database. Keep their values in the
namespace's secret manager. The application ConfigMap disables Ent auto-migrate
and SQL debug logging.

## Release

Use a new image tag or digest for each release.

```sh
bash deploy/kubernetes/deploy.sh "$KUBE_CONTEXT" "$KUBE_NAMESPACE" "$TODO_IMAGE"
```

The script stages the canonical SQL in an immutable ConfigMap and creates a
versioned Job. The Job checks the existing Todo table, applies the idempotent
outbox migration, and verifies the resulting columns. The script waits for
Job completion before applying either Deployment, then waits for both rollouts.
The kube context and namespace must be explicit.

## Verify a rollout under load

Use a test namespace because this probe creates Todo records. Deploy the first
image with the release script, then run the following with a different image
reference. The verifier uses `kubectl`, `jq`, and a probe pod running
`python:3.14-alpine`. Set `ROLLOUT_PROBE_IMAGE` to use a mirrored image.

```sh
bash deploy/kubernetes/verify-rollout.sh "$TEST_CONTEXT" "$TEST_NAMESPACE" "$NEXT_TODO_IMAGE"
```

The probe sends concurrent writes through the API Service and holds WebSockets
open on the old API pods. The verifier requires zero failed writes, closed
streams, non-ready terminating API endpoints, continuously ready API endpoints,
and exit code 0 for every replaced API and worker container.
