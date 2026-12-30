# Deploy to Kubernetes

<!-- @database mysql postgres -->
Each process has one manifest, named after its mode. `config.yaml` holds the
settings they share and `migration/job.yaml` applies the database migrations.
The manifests are a starting point that you own: `go-fullstack add` writes the
manifest of a new component and changes no other.
<!-- @end -->
<!-- @database none -->
Each process has one manifest, named after its mode. `config.yaml` holds the
settings they share. The manifests are a starting point that you own:
`go-fullstack add` writes the manifest of a new component and changes no other.
<!-- @end -->

## Prepare the namespace once

1. Put the addresses of Kafka, Temporal and the OpenTelemetry Collector in
   `config.yaml`. Every `KRATOS_*` variable of `configs/` works there.
<!-- @database mysql postgres -->
2. Create two Secrets from your secret manager, for example with External
   Secrets. Never commit their values.

   | Secret | Keys |
   | --- | --- |
   | `{{KUBE_NAME}}` | `KRATOS_DATABASE_SOURCE`, and the Kafka and Temporal credentials that you use |
   | `{{KUBE_NAME}}-migration` | `ATLAS_DATABASE_URL`, with an account that may change the schema |

<!-- @end -->
<!-- @database none -->
2. Create the Secret `{{KUBE_NAME}}` from your secret manager, for example with
   External Secrets. It holds the Kafka and Temporal credentials that you use.
   Never commit its values.

<!-- @end -->
   A pod does not start while its Secret is missing. Remove the `secretRef` from
   a process that needs none.
3. Decide who may call the APIs. `rest.yaml` and `grpc.yaml` turn OAuth2 on, and
   the process refuses to start until it can verify tokens. Put the settings of
   your authorization server in `oauth2.yaml`, which the `oauth2` component adds
   (`go-fullstack add oauth2`). Set `KRATOS_OAUTH2_ENABLED` to `"false"` in the
   manifest only when a gateway in front of it authenticates every caller and
   nothing else in the cluster can reach the Service.
4. Create the Kafka topics, each with its dead-letter topic (`<topic>.dlq`). The
   consumer reports not ready while a topic is missing.
5. Write `kustomization.yaml` in this directory and commit it. List the manifests
   that you have, and add the one of each component that you add later:

   ```yaml
   resources:
     - config.yaml
     - oauth2.yaml
     - rest.yaml
   images:
     - name: registry.example.com/{{KUBE_NAME}}
       newName: registry.your-company.com/{{KUBE_NAME}}
       newTag: v1.0.0
     - name: registry.example.com/{{KUBE_NAME}}/frontend
       newName: registry.your-company.com/{{KUBE_NAME}}/frontend
       newTag: v1.0.0
   ```

## Release a version

The `publish-images` job tags each image with the Git tag or the short commit
SHA. Set that tag as `newTag`, never `latest`.

<!-- @database mysql postgres -->
Apply the migrations first and wait for them, then roll out. The old version
still serves during both steps, so a migration must not break it: add a column
in one release and drop the old one in a later release.

```sh
cd deploy/kubernetes
REGISTRY=registry.your-company.com VERSION=v1.0.0
job=$(sed "s|registry.example.com\(.*\):latest|$REGISTRY\1:$VERSION|" migration/job.yaml | kubectl create -o name -f -)
kubectl wait --for=condition=complete --timeout=15m "$job"
kubectl apply -k .
```

If the wait ends without success, read `kubectl logs "$job"` and do not roll out.
<!-- @end -->
<!-- @database none -->
```sh
cd deploy/kubernetes
kubectl apply -k .
```
<!-- @end -->

## What the manifests assume

- A pod that stops reports not ready first and serves for `drain_delay` more, so
  the Service sends it nothing new. If you raise `drain_delay` or `stop_timeout`
  in `configs/config.yaml`, raise `terminationGracePeriodSeconds` too.
- The processes run as a user without privileges on a read-only file system. A
  process that writes files needs a volume for them.
<!-- @database mysql postgres -->
- Database connections add up: replicas × `max_open_conns` of all processes, one
  extra replica of each during a rollout, must stay below the limit of the
  database server.
<!-- @end -->
- More consumer replicas than topic partitions sit idle.
- Nothing is reachable from outside the cluster. Add the Ingress or Gateway,
  TLS, NetworkPolicy and autoscaling of your platform.
