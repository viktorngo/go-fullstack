# DevOps handover checklist: Todo Service staging

> Dormant: this checklist still describes the removed Todo example and has not
> caught up with the Order API. The `SyncTodos` smoke test and the gRPC probe of
> `verify-rollout.sh` were deleted with the Todo code, so the script stops with a
> message. See [Dormant demo entry points](../../README.md#dormant-demo-entry-points).

**Goal:** Build staging, accept `SyncTodos` through the real Ingress, rehearse a rollback, and confirm that alerts reach the right on-call person before the production canary opens.

## 1. DevOps: build staging

- [ ] Agree on the Kubernetes context, the namespace, the staging gRPC hostname and the registry. Record two image digests, `BASE_IMAGE` and `NEXT_IMAGE`, to rehearse the upgrade and the rollback.
- [ ] Prepare a MySQL 8.4 database, the main Kafka topic and its `.dlq`, and a separate Temporal namespace and task queue. Create `todo-dependencies`, `todo-app-db` and `todo-migration-db`. If the database already has data, compare its schema to choose a baseline before the first Atlas deployment. [Kubernetes configuration](README.md)
- [ ] Configure DNS and TLS on the Ingress. Clients connect with gRPC over TLS/HTTP2, and the Ingress forwards plaintext gRPC to `todo-api:9000`. With AWS ALB, create the Service and the Ingress before you deploy the pods, so that the controller attaches the readiness gate. [ALB pod readiness gate](https://kubernetes-sigs.github.io/aws-load-balancer-controller/latest/deploy/pod_readiness_gate/)
- [ ] Connect OTLP to the Collector, load the rules into Prometheus, and configure Alertmanager to send to the agreed staging receiver. Verify that the metrics carry the right cluster and namespace labels, and that the worker may read the offsets of the Kafka consumer group. [Prometheus rules](../observability/alerts.yaml)

## 2. App team: prepare the handover

- [ ] Hand over the commit, two image digests that have the `migrate` command, and the test results of the candidate. Confirm that the base image can still read the schema after the migration, and can process the events and workflows that exist after the candidate has run.
- [ ] Agree with DevOps on the HTTP/gRPC access policy and on where authentication is enforced. If Kafka requires SASL/TLS, or Temporal requires mTLS or an API key, the app team adds the matching client configuration before acceptance.
- [ ] Prepare a test Todo and set a short `KRATOS_TODO_REMINDER_DELAY` on staging, so that you can watch the workflow complete. Keep this Todo until the activity has run, then clean up the test data. (The `SyncTodos` smoke test was deleted with the Todo example.)

## 3. DevOps and app team: accept `SyncTodos` and the rollback

Run these from the repository root, on a machine that can reach the staging Ingress. `GRPC_HOST` is a hostname and may include a port.

```bash
bash demos/deploy/kubernetes/deploy.sh \
  "$KCTX" "$NS" "$BASE_IMAGE"

bash demos/deploy/kubernetes/verify-rollout.sh \
  "$KCTX" "$NS" "$NEXT_IMAGE" "$GRPC_HOST"

# Rehearse a rollback under load after the candidate is stable.
bash demos/deploy/kubernetes/verify-rollout.sh \
  "$KCTX" "$NS" "$BASE_IMAGE" "$GRPC_HOST"
```

- [ ] **The rollout passes** when the migration Job completes, both the API and the worker reach `2/2` Ready, and every `SyncTodos` probe before, during and after the pods are replaced receives exactly two write responses and closes its stream cleanly. The script opens a new stream for each probe. [Rollout verifier](verify-rollout.sh)
- [ ] **The data flow passes** when a Todo created through the Ingress has one trace from `SyncTodos` to Kafka and Temporal, the outbox is drained, and the workflow `todo-reminder-<todo_id>` completes its activity.
- [ ] **The rollback passes** when both Deployments are back on the exact base digest, `SyncTodos` still passes, and the worker processes the data that was waiting. If the candidate is so broken that the verifier fails its preflight, restore the workloads with `deploy.sh "$KCTX" "$NS" "$BASE_IMAGE"`, then check readiness and the Ingress again. Keep the compatible schema that was applied. [Deploy script](deploy.sh)

## 4. DevOps and on-call: accept the alerts

- [ ] Run `promtool test rules demos/deploy/observability/alerts.test.yaml`. On staging, trigger each rule in a controlled way, and confirm both the `firing` state in Prometheus and the notification at the receiver. [Prometheus rule tests](https://prometheus.io/docs/prometheus/latest/configuration/unit_testing_rules/) · [Alertmanager](https://prometheus.io/docs/alerting/latest/alertmanager/)
  - **Kafka lag:** Create a backlog on the staging topic, keep the worker exporting metrics, and confirm that `TodoKafkaConsumerLagHigh` fires when the lag exceeds **1,000 offsets for 5 minutes**. Stop the load, then check that the lag drops and the alert stops firing.
  - **DLQ:** Send a marked test event with a malformed payload to the staging topic. Confirm that the worker writes that record to `.dlq` and that `TodoKafkaDLQPublished` fires within **10 minutes** of the write.
  - **Outbox:** Pause the worker during the test window, keep the API running, and create a Todo through the Ingress. Confirm that `TodoOutboxOldestPendingHigh` fires when a record has waited **more than 300 seconds, continuously for 5 minutes**. Restore the worker, then check that the queue drains and the alert stops firing.
- [ ] Save the evidence in the handover ticket: the two digests, the rollout and rollback logs, the Todo ID, the trace ID and the alert notifications. **DevOps and the app team both confirm that every item above passes before the canary opens.**
