# Kubernetes deployment

Manifests for running the FIX/LME load-testing tool on Kubernetes.

`kubectl apply -f deploy/k8s/` does not recurse, so it applies only the
manifests in this directory. The illustrative manifests under
`deploy/k8s/examples/` (Secret, worker Job, parser Job, shards ConfigMap) are
NOT applied by a directory apply; apply them explicitly after replacing
placeholders.

## 1. Replace placeholders

Every `REPLACE_*` value must be set before applying:

- `pvc.yaml` — `REPLACE_RWX_STORAGE_CLASS` (see RWX note below)
- `api.yaml` — `REPLACE_API_IMAGE`, `REPLACE_WORKER_IMAGE`,
  `REPLACE_CAPTURE_IMAGE`
- `examples/worker-job.yaml`, `examples/parse-job.yaml` — example images only

## 2. RWX storage requirement

`loadtest-captures` requests `ReadWriteMany` because the API, worker Jobs, the
capture sidecar, and (later) the parser all mount it concurrently. Most block
CSI drivers are ReadWriteOnce only, so point `storageClassName` at shared
filesystem storage (EFS, NFS, CephFS, Filestore, ...).

## 3. Create the database secret

`examples/secret.yaml` contains only placeholder credentials. Create the real
Secret out-of-band:

```sh
kubectl -n loadtest create secret generic loadtest-pg \
  --from-literal=dsn='postgres://user:pass@postgres:5432/loadtest?sslmode=disable'
```

## 4. Build the capture image

The capture sidecar now uses a **dynamic endpoint**: the worker publishes the user/endpoint
it leases to a shared `/run/loadtest` volume and waits for the capture sidecar to signal
ready. The capture script is provided by a ConfigMap (the Helm chart mounts
`files/capture.sh`); for plain manifests create one from this repo:

```bash
kubectl create configmap capture-script -n loadtest \
  --from-file=capture.sh=deploy/k8s/sidecar-capture.sh
```

`REPLACE_CAPTURE_IMAGE` therefore only needs `tcpdump` and a POSIX shell (mount the script at
`/scripts/capture.sh`). The worker Job receives **no endpoint/seed/traffic parameters** — they
come from the claimed work slice and the leased user.

## 5. Apply

```sh
kubectl apply -f deploy/k8s/
```

The files under `deploy/k8s/examples/` are not applied by this command. Apply
them explicitly and only after replacing placeholders, e.g.:

```sh
kubectl apply -f deploy/k8s/examples/shards-configmap.yaml
kubectl apply -f deploy/k8s/examples/worker-job.yaml
```

Never apply `examples/secret.yaml` as-is; use it only as a template.

## Orchestration status

The API supports two orchestrators, selected with the `ORCHESTRATOR` env var:

- `k8s` (set in `api.yaml`) — the client-go-backed coordinator creates
  `batch/v1` Jobs and per-run `<job>-shards` ConfigMaps. Jobs use `Indexed`
  completion, so each worker selects its shard with `JOB_COMPLETION_INDEX`.
- `noop` (the default when unset) — simulates Job creation without touching a
  cluster.

The manifests under `examples/` illustrate the coordinator's rendered output
(and remain useful for manual testing), but the coordinator does not consume
them and a directory apply does not recurse into them.
