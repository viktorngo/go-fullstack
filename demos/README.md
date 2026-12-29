# Dormant demos

> These demos do not run. They describe the Todo example, which was removed, and
> have not been updated for the Order API.

To run or deploy a current project, use these guides instead:

| You want to | Read |
| --- | --- |
| Run a complete example | [Order example](../docs/order-example.md) |
| Deploy to Kubernetes | [Kubernetes guide](../scaffold/base/deploy/kubernetes/README.md) |
| Export telemetry, load alerts and a dashboard | [Observability](../scaffold/base/README.md#observability) |
| Turn on OAuth2 | [OAuth2 for REST and gRPC](../scaffold/base/README.md#oauth2-for-rest-and-grpc) |

The rest of this page is kept as a reference for whoever brings the demos back.

- [Dormant demo entry points](#dormant-demo-entry-points)
- [Todo stack](#todo-stack)
- [Observability playground](#observability-playground)
- [Backlog alerts](#backlog-alerts)
- [Kubernetes demo](deploy/kubernetes/README.md) and its
  [staging checklist](deploy/kubernetes/STAGING-CHECKLIST.md)
- [Keycloak demo](examples/keycloak/README.md)

## Dormant demo entry points

The tests these demos ran were deleted with the Todo code, so their scripts stop at
once with a message.

| Entry point | State |
| --- | --- |
| `make smoke-observability` | Exits with a message. Its Todo-era suite (`observability_e2e`) was removed with the Todo example. |
| `demos/deploy/kubernetes/verify-rollout.sh` | Exits with a message. Its Todo-era gRPC probe (`rollout_probe`) was removed with the Todo example. |
| `demos/examples/keycloak/smoke.sh` | Exits with a message. `TestKeycloakOAuth2` (`keycloak_e2e`) was removed with the Todo example, and `todo-realm.json` still defines the Todo scopes and audience. |
| `demos/deploy/kubernetes/STAGING-CHECKLIST.md` | Still a Todo release checklist; its `SyncTodos` smoke test no longer exists. |
| `demos/deploy/kubernetes/`, `demos/deploy/observability/` manifests, alerts, dashboard | Unchanged and Todo-specific (`todo-api`, `todo-worker`, `todo.events`, `todo_*` metrics). The Order example uses `order.events` and `order.*` metric names. |
| [Todo stack](#todo-stack) and [Observability playground](#observability-playground) | Describe the Todo-era Compose model of `scaffold/base/compose.yaml`, the CLI's template. The repository has no runnable stack; a generated project gets the services of its components, without the observability service, and its README lists them. |

## Todo stack

This section and the next two describe the Compose template
(`scaffold/base/compose.yaml`) and `make smoke-observability` as they were for the
Todo example.

Start the stack with the React frontend by default.

```bash
docker compose up --build
```

Set `TODO_FRONTEND=vue` to build and run the Vue frontend.

```bash
TODO_FRONTEND=vue docker compose up --build
```

Open the [Todo frontend](http://localhost:3001). Go serves the SPA and proxies
its REST requests to `http://api:8000` on the Compose network. Set
`TODO_FRONTEND_PORT` to change the published frontend port.

## Observability playground

The stack also runs the worker, MySQL, Kafka Native, Temporal, and Grafana
OpenTelemetry. Use Docker Compose v2 or later. The `kafka-topics` job
uses `kafkactl` to initialize `todo.events` and `todo.events.dlq`.

Run all six smoke cases with one command.

```bash
make smoke-observability
```

The target starts any missing services, waits for readiness, and uses the
ports published by Compose. It leaves the stack running and prints the
Grafana URL even when a test fails. On macOS or a Linux desktop with `xdg-open`,
it also opens the dashboard in your browser.

The test sends a W3C `traceparent` with each HTTP or gRPC request. A valid
`CreateTodo` is relayed from the outbox to Kafka and triggers a Temporal reminder after two
seconds. The test checks the parent chain in Tempo and matches each API, Kafka,
and Temporal activity span to its Loki log and Prometheus exemplar. It also
checks that an HTTP request with an empty title produces an error log and
exemplar.

The `SyncTodos` case opens a bidirectional gRPC stream and creates a Todo
while the worker is stopped. It verifies that MySQL stores `todo.created`
with the stream's `traceparent`. After restarting the worker, it checks the
trace through Kafka and Temporal and matches the stream, Kafka handler, and
activity spans with their Loki logs and Prometheus exemplars. It also confirms
that the workflow and activity completed, the outbox row was removed, and its
oldest pending age returned to zero.

The suite starts a reminder with an invalid Todo ID to verify the non-retryable
Temporal activity failure. It also temporarily overrides the worker's scheduler
queue to trigger three Kafka retries and a write to `todo.events.dlq`. Both
cases match the failed span to its Loki log and Prometheus error exemplar. The
Kafka case reads the DLQ record and matches its `traceparent` to the publish
span. It verifies lag during retries, the DLQ counter, the lag returning to
zero after commit, and the firing DLQ alert. Test cleanup restores the worker
with the base Compose configuration even after assertion failures. The HTTP
and gRPC checks run afterward.
Run one smoke suite at a time on the dedicated playground, with other producers
idle throughout. A full run adds four Todo records, a DLQ record,
and workflow history for the test executions.

Open the [Todo observability dashboard](http://localhost:3000/d/todo-observability/todo-observability).
The operations panel shows counts by stage and outcome, and the latency panel
shows p95 over one minute. Paste a trace ID printed by the test into **Trace ID**
to filter the logs and show its waterfall. Open a log's details or click a
Prometheus exemplar to jump to Tempo. Re-run the test to generate more samples.
Use the [Temporal UI](http://localhost:8233) to inspect the reminder workflow.

Server middleware measures HTTP and unary gRPC requests. Shared interceptors
measure the lifetime of each gRPC stream (`grpc_stream`) and each Temporal
activity attempt (`temporal`). Kafka measures record processing across retries.
The dashboard aggregates the histogram series by stage and outcome, with
sampled exemplars linking measurements to individual traces.

Compose binds HTTP, gRPC, Grafana, and the Temporal UI to loopback. Override their
ports using `TODO_HTTP_PORT`, `TODO_GRPC_PORT`, `TODO_GRAFANA_PORT`, and
`TODO_TEMPORAL_UI_PORT`. Export the same values if running `go test` directly.
`docker compose down` stops the playground and retains the MySQL volume.

## Backlog alerts

The Compose Prometheus loads [the Todo alert rules](deploy/observability/alerts.yaml).
They have not caught up with the Order API: the Order example exports the
same instruments as `order.kafka.consumer.lag`, `order.kafka.dlq.messages`,
`order.kafka.dlq.last.published.timestamp`, and
`order.outbox.oldest.pending.age`.

| Prometheus metric | Alert condition |
| --- | --- |
| `todo_kafka_consumer_lag` | More than 1,000 offsets behind per group and topic for 5 minutes |
| `todo_kafka_dlq_messages_total`, `todo_kafka_dlq_last_published_timestamp_seconds` | Any broker-acknowledged DLQ write in the last 10 minutes |
| `todo_outbox_oldest_pending_age_seconds` | Oldest pending event older than 5 minutes for 5 minutes |

Kafka lag uses broker offsets, including retained records on partitions with
no commit. Workers publish the group-wide gauge, so the alert takes the maximum
across replicas. Without a running worker, there are no fresh lag samples.
Both modes report the outbox age from the event's immutable UUIDv7 timestamp,
including events waiting for retry. An empty outbox reports zero.

Query `ALERTS` in Grafana Explore to see pending and firing alerts. Compose
evaluates the rules locally. To deliver notifications, load the rules into the
deployment's Prometheus and configure the receiving route in Alertmanager.
For an existing playground, apply the new mounts and rebuild the application
with `docker compose up -d --build --wait` before rerunning the smoke suite.
