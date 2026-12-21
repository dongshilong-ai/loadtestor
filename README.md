## Windows 内网一键启动

解压完整 ZIP，打开包含 `go.mod` 的目录。已包含离线依赖和编译好的前端。按数据库的位置选择入口。

| 场景 | 入口 | 操作指南 |
|---|---|---|
| PostgreSQL 在 OpenShift，通过端口转发连接 | 双击 [start-oc.cmd](start-oc.cmd)，首次配置后可直接重启 | [OpenShift 启动、转发、模拟任务和状态查询](docs/WINDOWS-OPENSHIFT-ZH.md) |
| 本机安装了 PostgreSQL 15.20 服务端，需要独立本地开发库 | 双击 [start-dev.cmd](start-dev.cmd)，用完双击 [stop-dev.cmd](stop-dev.cmd) | [本机数据库指南](docs/WINDOWS-GO123.md) |

使用 Windows x64、Go 1.23.4。默认页面为 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)。请保留本机 `.local` 并避免共享其内容。

---

# LoadTest — Network-Capture-Driven FIX/LME Load Testing

A Kubernetes-native load & performance testing tool for **FIX** and **LME proprietary binary**
traffic. It validates exchange turnaround (`order → acknowledgement → trade`) under extreme
volume (target ~300M/day, stress ceiling ~1B/day) **without per-message application
telemetry**.

> **Core idea: capture the wire, compute later.** Generate real orders from deterministic
> templates, capture the traffic with a `tcpdump` sidecar in each worker pod, then correlate
> packets offline into per-order turnaround and FIX/BIN percentiles.

- Architecture: [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
- One-page slide: [`docs/slides/architecture-onepager.pdf`](docs/slides/architecture-onepager.pdf)
- Detailed design + plan: [`docs/plans/`](docs/plans)

---

## How it works

```
UI (test definition & reporting)
  → Backend Orchestrator (spin up/down workers, inject user/endpoint/credentials, monitor)
    → Kubernetes cluster (worker Jobs / pods + shared PV)
      → Workers (claim slices, send FIX/BIN traffic, tcpdump → pcap)
        → SUT (FIX + BIN gateway endpoints)

capture → parse/correlate → FIX/BIN stats (PostgreSQL) → UI reporting
```

- **Deterministic generation**: messages are built from templates + per-field rules, chosen
  by a weighted plan. Output is a pure function of `(seed, shard, index)`.
- **Work slices**: a run is split into claimable slices (plan id, username, endpoint, message
  range, rate). Workers atomically claim a slice, process it, mark it done, and **exit when
  no slices remain**.
- **Worker users**: configured in **Settings** (name, endpoint, protocol, password, optional
  FIX comp IDs). An execution selects a pool of FIX/Binary users (random or manual); a worker
  claims a slice, identifies its protocol, and **leases a matching user only from that
  execution's selected pool**. If none is available it releases the slice and exits.
- **Mixed-protocol executions**: an execution runs every protocol present in its message mix
  unless filtered (`Mixed` / `FIX only` / `Binary only`). Each protocol has its **own worker
  count and rate**; work is split into **protocol-specific slices**, so one execution can
  drive FIX and Binary in parallel with a shared worker pool.
- **Single-clock turnaround**: send and receive are captured on the same pod NIC, so no
  cross-host clock skew.
- **Bounded storage**: pcap is parsed in waves and deleted; only Parquet records + aggregates
  are retained.

### Domain model

| Concept | Meaning |
|---|---|
| **Template** | A FIX (SOH) or binary message with `{placeholders}`, plus its field rules. |
| **Rule** | One field's value mechanism: increase/decrease (`seq`), range (`int_range`/`decimal_range`), list (`choice`/`weighted`), `normal`/`lookup`/`timestamp`, or **`ref`** (e.g. `OrigClOrdID` → a prior order's `ClOrdID`, previous or random). |
| **Plan** | A weighted mix of templates (pure content; no load settings). |
| **Execution** | A message mix + `target_messages` + per-protocol worker counts/rates + a selected FIX/Binary user pool + a seed. Work is split into protocol-specific slices; duration is derived. |
| **Slice** | A claimable unit carrying plan id, username, endpoint, message range and rate. |
| **Worker user** | A configured credential (name, endpoint `host:port`, protocol FIX/BIN, password, optional FIX sender/target comp IDs) leased exclusively by a worker while it processes a slice. |
| **Stats** | Per protocol (FIX / BIN): mean, min, max, p50/p80/p90/p99 turnaround. |

---

## Repository layout

```
cmd/api                 REST API + embedded UI server
cmd/worker              claim-loop worker (config file + password file)
internal/model          domain types
internal/store          PostgreSQL schema + access (runs, slices, per-protocol stats, ...)
internal/generate       template parsing, field rules (incl. ref), renderer, plan mix
internal/worker         shard planner, rate scheduler, driver, claim loop + HTTP client
internal/capture        tcpdump argv + drop-stat parsing
internal/coordinator    state machine, RunSpec/Job builder, client-go + no-op orchestrators
internal/api            HTTP handlers, router, Store + RunService seams
web                     React + MUI SPA (Vite), embedded via go:embed
deploy/k8s              plain Kubernetes manifests (incl. examples/)
deploy/helm/loadtest    Helm chart: API + scaled worker Job + shared ConfigMap/Secret
docs                    architecture, design/plan, slides
```

---

## Prerequisites

- **Go 1.23.4** for the [Windows PoC build](docs/WINDOWS-GO123.md)
- **Node 20+ / npm** (only to rebuild the UI; a built `web/dist` is committed)
- **PostgreSQL 14+** (including 15.20 on Windows)
- Optional for cluster runs: **Docker**, **kubectl**, **Helm 3.16+**, and a Kubernetes cluster
  (1.28+, RWX StorageClass for the shared volume)
- Optional for capture: `tcpdump` with `NET_RAW`

---

## Quickstart (local)

### Windows one-click development

Double-click [start-dev.cmd](start-dev.cmd) to start PostgreSQL and the API in
the background and open [LoadTest](http://127.0.0.1:8080). Double-click
[stop-dev.cmd](stop-dev.cmd) to shut down both services and keep your data.
Starting again while the API is running reuses it. Stop and start to rebuild
after Go changes. Rebuild `web/dist` first if you changed the UI.

The [launcher](scripts/dev.ps1) prefers Go and PostgreSQL on PATH, then checks
common local installation directories. It builds offline with the included vendor directory.
To override the ports, use `.\start-dev.cmd -ApiPort 18089 -PgPort 15440`
and pass the same options when simulating a run. Both services
listen only on the loopback interface. The launcher creates a separate cluster
at `.local/pgdata` on port 15439 with database and application role
`loadtest_dev`. Keep the ignored `.local` directory, including its Windows
user-encrypted `*.dpapi` credentials. Logs are in `.local/api.log` and
`.local/postgres.log`.

Use `.\start-dev.cmd -NoBrowser` to skip opening a tab. In local `noop` mode,
creating a run queues its slices. To process a run, execute
`.\start-dev.cmd -RunId <RUN_ID>` with its UUID in PowerShell. This starts a
simulation worker that exits when the queue is empty. Check
`/api/v1/runs/<RUN_ID>/slices/status` for progress and use **Stop** in the UI
when finished. Slice completion does not automatically close the run.

### 1. Database (manual setup)

```bash
createdb loadtest_dev
```

### 2. Run the API + UI

```bash
export PG_DSN="postgres://localhost:5432/loadtest_dev?sslmode=disable"
PORT=8080 ORCHESTRATOR=noop go run ./cmd/api
```

Open **http://localhost:8080**. Schema migrations run automatically on startup.
(`ORCHESTRATOR=noop` keeps runs local; `ORCHESTRATOR=k8s` enables the client-go orchestrator.)

Rebuild the UI after frontend changes (a built `web/dist` is already committed):

```bash
make web-build   # cd web && npm ci && npm run build
```

### 3. Define a test in the UI

1. **Settings** → *New user* (or **Import CSV**): name, endpoint (`host:port`), protocol
   (FIX/BIN), password, and optional FIX sender/target comp IDs. CSV columns:
   `name,endpoint,protocol,password,sender_comp_id,target_comp_id,enabled`. Use **Test** (or
   **Test all users**) to validate connectivity / login / logoff.
2. **Messages** → *New message* (seven defaults are seeded automatically on startup — see
   below). Add rules for any placeholder (`ClOrdID` = Increase, `Symbol` = Random from list,
   `Qty` = Random from range). For amend/cancel, use an `OrigClOrdID` rule of type
   **Reference previous order**.
3. **Message Mixes** → create a weighted mix of messages. Use **Lifecycle preview** to see
   New → Cancel/Amend references.
4. **Executions** → *New execution* (dedicated page):
   - **Basics**: name, target message volume, and separate **FIX / Binary** worker counts and
     rates.
   - **Messages**: message mix, protocol filter, and a **per-protocol traffic estimate**
     (FIX left, Binary right).
   - **Endpoints**: select or **randomly select** the FIX/Binary users (credentials + endpoint)
     for the execution.
   - **Execution Deterministic**: a **new seed** or a seed from previous executions.
   Launch.
5. **Executions → View** shows start/end, duration, messages, shards, events, and **FIX/Binary**
   turnaround stats; the message-mix page lists its executions.

### 4. Run a worker locally

Create a worker config that points at the API and the run (worker users come from Settings):

```bash
cat > /tmp/worker.json <<'JSON'
{
  "apiBaseUrl": "http://localhost:8080",
  "runId": "<RUN_ID>",
  "mode": "simulate",
  "pollIntervalSeconds": 1,
  "requestTimeoutSeconds": 10,
  "simulateMaxMessages": 1000
}
JSON

POD_NAME=worker-1 WORKER_CONFIG=/tmp/worker.json go run ./cmd/worker
```

Each worker claims a slice, identifies its protocol, leases an available matching user from
Settings, processes, releases the user, and exits when no slices (or no user) remain. Start
several with different `POD_NAME`s to simulate multiple workers.

### 5. Check progress

```bash
curl "http://localhost:8080/api/v1/runs/<RUN_ID>/slices/status"
# {"total":6,"pending":0,"claimed":0,"done":6,"failed":0,"processed":6,"percent":100}
```

---

## Run in Kubernetes (Helm)

Build and push an image that contains both binaries (`/api` and `/worker`), then:

```bash
helm install loadtest ./deploy/helm/loadtest \
  --namespace loadtest --create-namespace \
  --set fullnameOverride=loadtest \
  --set image.repository=<your/loadtest> --set image.tag=<tag> \
  --set api.pgDsn='postgres://user:pass@postgres:5432/loadtest?sslmode=disable'
```

Create a run (UI or API), then launch workers for that run:

```bash
helm upgrade --install loadtest ./deploy/helm/loadtest --namespace loadtest \
  --reuse-values \
  --set worker.runId=<RUN_ID> \
  --set worker.replicas=<WORKER_COUNT>
```

The chart renders a **worker Job** with `completions`/`parallelism = worker.replicas` (only
when `worker.runId` is set), a shared **ConfigMap** (`worker.json`, mounted at
`/etc/loadtest/worker.json`), an optional RWX **PVC**, and an optional **tcpdump sidecar**.
Worker credentials come from **Settings** (per user, stored in PostgreSQL) and are leased via
the API, so no shared password Secret is required. Workers drain the slice queue and exit, so
the Job completes automatically.

```bash
kubectl port-forward svc/loadtest-api 8080:80 -n loadtest
curl "http://localhost:8080/api/v1/runs/<RUN_ID>/slices/status"
```

See [`deploy/helm/loadtest/README.md`](deploy/helm/loadtest/README.md) for all values.

---

## Configuration (API environment)

| Variable | Default | Purpose |
|---|---|---|
| `LISTEN_HOST` | all interfaces | API bind address. The Windows launcher sets `127.0.0.1`. |
| `PORT` | `8080` | API listen port |
| `PG_DSN` | — | PostgreSQL DSN (migrations run on startup) |
| `ORCHESTRATOR` | `noop` | `noop` (local) or `k8s` (client-go Job orchestrator) |
| `WORKER_IMAGE` | — | Image used for worker Jobs when orchestrating |
| `CAPTURE_IMAGE` | — | tcpdump sidecar image |
| `PVC_NAME` | — | Shared capture/Parquet PVC |
| `CAPTURE_DIR` | `/captures` | Mount path for captures |
| `SEED_DEFAULTS` | `true` | Install the built-in default messages on startup (set `false` to disable) |

---

## Default messages

On startup the API **idempotently seeds seven messages** with a complete set of default rules
(so every placeholder renders). Existing/edited messages are never overwritten.

| Message | Protocol | Notes |
|---|---|---|
| FIX New Order Single | FIX | `ClOrdID` sequence, weighted symbols, side/qty/price/ordtype |
| FIX Order Cancel/Replace (Amend) | FIX | `OrigClOrdID` references a prior New Order's `ClOrdID` |
| FIX Order Cancel Request | FIX | `OrigClOrdID` reference |
| Binary New Order | Binary (LME) | hex-safe numeric IDs, symbols/side/qty/price ticks |
| Binary Amend | Binary | `OrigClOrdID` reference (previous) |
| Binary Cancel | Binary | `OrigClOrdID` reference (previous) |
| Binary Mass Quote | Binary | quote id, symbol, bid/ask px & size |

Disable seeding with `SEED_DEFAULTS=false`.

---

## API reference (selected)

| Method / path | Purpose |
|---|---|
| `GET/POST /api/v1/templates`, `PUT/DELETE /api/v1/templates/{id}` | Message templates |
| `POST /api/v1/templates/{id}/validate` | Render a sample (dry run) |
| `GET /api/v1/templates/{id}/rules`, `POST /api/v1/rules`, `DELETE /api/v1/rules/{id}` | Field rules |
| `GET/POST/PUT/DELETE /api/v1/plans` | Plans (weighted mixes) |
| `GET /api/v1/plans/{id}/runs` | Runs for a plan |
| `POST /api/v1/plans/{id}/preview` | Lifecycle preview (New → Cancel/Amend references) |
| `POST /api/v1/runs` | Launch an execution (`plan_id`; optional protocol filter; `target_messages`; `fix_workers`/`bin_workers`; `fix_rate_per_worker`/`bin_rate_per_worker`; `fix_user_ids`/`bin_user_ids`; `endpoints`; `seed`; legacy `worker_count`/`rate_per_worker`) |
| `POST /api/v1/runs/plan` | Estimate shards + per-protocol (FIX/BIN) traffic volumes |
| `GET /api/v1/runs`, `GET /api/v1/runs/{id}` | Runs / run detail (incl. FIX+BIN stats) |
| `GET /api/v1/runs/{id}/status`, `POST /api/v1/runs/{id}/stop` | Status / stop |
| `POST /api/v1/runs/{id}/slices/claim` | Claim the next unprocessed slice (`204` when none) |
| `POST /api/v1/runs/{id}/slices/{slice_id}/complete` | Mark a slice `DONE`/`FAILED` |
| `GET /api/v1/runs/{id}/slices/status` | Processed / pending / done counts + percent |
| `POST /api/v1/runs/{id}/slices/{slice_id}/release` | Requeue a claimed slice (worker had no user) |
| `GET/POST /api/v1/worker-users`, `GET/PUT/DELETE /api/v1/worker-users/{id}` | Configured worker users (password is write-only) |
| `POST /api/v1/worker-users/import` | Bulk import users from a CSV body (`text/csv`) |
| `POST /api/v1/worker-users/claim` | Lease an available user for a protocol (internal to workers) |
| `POST /api/v1/worker-users/{id}/release` | Release a leased user |
| `POST /api/v1/worker-users/{id}/test` | Validate connectivity / login / logoff |
| `POST /api/v1/worker-users/test-all` | Validate every user (connectivity / login / logoff) |
| `POST /api/v1/runs/{id}/stats` | Upsert per-protocol stats (`protocol: FIX\|BIN`) |
| `GET /api/v1/runs/{id}/events` | Run events |
| `GET /healthz` | Liveness/readiness |

---

## Testing

```bash
make test      # go test ./... -race  (DB tests skip without TEST_PG_DSN)
make lint      # go vet ./...
make build     # go build ./...
make web-build # rebuild the embedded UI

# Full suite including PostgreSQL-backed tests:
TEST_PG_DSN='postgres://localhost:5432/loadtest_test?sslmode=disable' go test ./... -race
```

---

## Status & limitations

**Built:** control plane + UI (templates/rules/plans/runs, lifecycle preview, FIX/BIN stats),
deterministic generation incl. cross-message `ref` rules, run planning and run-owned load,
work-slice claim queue + status, claim-loop worker, configurable **worker users with
per-protocol leasing** and credential **validation** (connectivity / FIX login / logoff),
**mixed-protocol executions with per-protocol worker/rate config, execution-scoped user pools,
protocol-specific slices, seed history, and per-protocol traffic estimates**,
client-go orchestrator (and a no-op local mode), and the Helm chart.

**Designed / next:**
- `mode: live` worker processing wired to the in-house FIX/LME **Session** client (currently
  `simulate` drains slices quickly; live mode marks slices `FAILED`).
- pcap **segment discovery → FIX/BIN correlation → Parquet + HDR histograms** (the analysis
  pipeline). Stats shown in the demo are illustrative until this lands.
- Per-slice capture endpoint filtering; retention/cleanup; `kind` integration test; scale
  runbook.

**Validation & credential notes:** credential testing covers TCP **connectivity** for both
protocols; **FIX** login/logoff is a minimal FIX 4.2 logon test (requires sender/target comp
IDs; no TLS/initiator). **BIN** login/logoff are skipped until the in-house binary session
client is wired. Worker passwords are stored in PostgreSQL (protect database access); update
a user with a blank password to keep the existing one.

**Operational notes:** the shared PVC must be `ReadWriteMany` when multiple workers mount it;
worker passwords belong in a Secret (not a ConfigMap); the worker ServiceAccount has no
Kubernetes write access.
