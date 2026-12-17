# LoadTest Helm chart

Deploys the load-test **API + UI** and a **claim-loop worker Job** that drains a run's
work slices. Workers claim unprocessed slices from the API, process them, and exit when no
slices remain — so the Job completes automatically.

## What gets deployed

- **API** (`Deployment` + `Service`): control plane + embedded UI, PostgreSQL-backed.
- **Worker Job** (`batch/v1 Job`): `completions`/`parallelism` = `worker.replicas`.
  Rendered only when `worker.runId` is set.
- **Shared worker ConfigMap**: `worker.json` mounted at `/etc/loadtest/worker.json` in every
  worker pod (API base URL, run id, poll/limits).
- **Worker password Secret**: mounted at `/etc/loadtest/secrets/password`.
- **PVC** (optional): shared `ReadWriteMany` capture/Parquet volume.
- **RBAC** (optional): for `api.orchestrator=k8s`.

Each **work slice** contains the plan id, username, endpoint, message range and rate. The
worker combines that with the shared password from the config/Secret mount to talk to the
target endpoint.

## Prerequisites

- Kubernetes 1.28+
- A PostgreSQL database (the API runs migrations on startup).
- An image containing both binaries: `/api` and `/worker` (the worker command is
  `worker.command`, default `["/worker"]`).
- An RWX-capable StorageClass if `pvc.enabled` and you run more than one worker pod.

## Install

```bash
helm install loadtest ./deploy/helm/loadtest \
  --namespace loadtest --create-namespace \
  --set api.pgDsn='postgres://user:pass@postgres:5432/loadtest?sslmode=disable' \
  --set image.repository=your/loadtest --set image.tag=0.1.0
```

Create a run (UI or `POST /api/v1/runs`), then launch workers for that run:

```bash
helm upgrade --install loadtest ./deploy/helm/loadtest \
  --namespace loadtest \
  --reuse-values \
  --set worker.runId=<run-id> \
  --set worker.replicas=<worker_count>
```

The Job name is suffixed with the first 8 chars of the run id, so a new run creates a new
Job. Workers exit when no `PENDING` slices remain; the Job completes when all pods exit.

## Observe progress

```bash
kubectl port-forward svc/loadtest-loadtest-api 8080:80 -n loadtest
curl http://localhost:8080/api/v1/runs/<run-id>/slices/status
# {"total":8,"pending":0,"claimed":0,"done":8,"failed":0,"processed":8,"percent":100}
```

## Key values

| Value | Default | Description |
|---|---|---|
| `image.repository` / `image.tag` | `example/loadtest:latest` | Image containing `/api` and `/worker` |
| `api.replicaCount` | `1` | API replicas |
| `api.port` | `8080` | API container port |
| `api.orchestrator` | `noop` | `noop` or `k8s` (adds RBAC for client-go job orchestration) |
| `api.pgDsn` / `api.existingPgSecret` | DSN / `""` | PostgreSQL DSN (Secret key `dsn`) |
| `pvc.enabled` / `pvc.storageClass` / `pvc.accessMode` / `pvc.size` | `true` / `""` / `ReadWriteMany` / `50Gi` | Shared volume |
| `worker.enabled` | `true` | Render the worker Job |
| `worker.replicas` | `4` | Worker pods for the run (should match the run's worker_count) |
| `worker.runId` | `""` | Run to process; Job is rendered only when set |
| `worker.mode` | `simulate` | `simulate` or `live` (live needs the in-house FIX/LME client) |
| `worker.password` / `worker.existingSecret` | `changeme` / `""` | Shared endpoint password (Secret key `password`) |
| `worker.apiBaseUrl` | computed | Defaults to `http://<release>-loadtest-api:<api.service.port>` |
| `worker.capture.enabled` | `false` | tcpdump sidecar writing to the PVC |

## Security notes

- Passwords belong in a **Secret** (not a ConfigMap). The chart mounts the Secret at
  `/etc/loadtest/secrets/password`; the worker config references that path. Use
  `worker.existingSecret` to bring your own.
- The worker ServiceAccount has no Kubernetes write access. Only when
  `api.orchestrator=k8s` does the API ServiceAccount get Job/ConfigMap/Pod permissions.
- The capture sidecar needs `CAP_NET_RAW` (not privileged).