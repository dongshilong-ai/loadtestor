# Kubernetes deployment

Manifests for running the FIX/LME load-testing tool on Kubernetes.

## 1. Replace placeholders

Every `REPLACE_*` value must be set before applying:

- `pvc.yaml` — `REPLACE_RWX_STORAGE_CLASS` (see RWX note below)
- `api.yaml` — `REPLACE_API_IMAGE`, `REPLACE_WORKER_IMAGE`, `REPLACE_CAPTURE_IMAGE`
- `worker-job.example.yaml` / `parse-job.example.yaml` — example images only

## 2. RWX storage requirement

`loadtest-captures` requests `ReadWriteMany` because the API, worker Jobs, the
capture sidecar, and (later) the parser all mount it concurrently. Most block
CSI drivers are ReadWriteOnce only — point `storageClassName` at shared
filesystem storage (EFS, NFS, CephFS, Filestore, ...).

## 3. Create the database secret

`secret.example.yaml` holds only placeholder credentials and is intentionally
excluded from the apply glob by its `.example.yaml` suffix. Create the real
Secret first:

```sh
kubectl -n loadtest create secret generic loadtest-pg \
  --from-literal=dsn='postgres://user:pass@postgres:5432/loadtest?sslmode=disable'
```

## 4. Apply

`kubectl` loads every `*.yaml` in a directory, so `kubectl apply -f deploy/k8s/`
also applies the `*.example.yaml` files (placeholder secret, example Jobs).
Remove or move
the examples before a directory apply, or apply the real manifests explicitly:

```sh
kubectl apply -f deploy/k8s/namespace.yaml \
  -f deploy/k8s/pvc.yaml \
  -f deploy/k8s/rbac.yaml \
  -f deploy/k8s/api.yaml
```

The `*.example.yaml` files are illustrative only; do not apply the placeholder
Secret, and apply the example Jobs only for manual testing.

## Orchestration status

The API currently wires `coordinator.NoopOrchestrator`, which simulates Job
creation without touching a cluster. The manifests here describe the intended
cluster shape; the real client-go-backed `JobOrchestrator` (rendering Jobs like
`worker-job.example.yaml`) is deferred.