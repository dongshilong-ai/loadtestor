# Architecture: Network-Capture-Driven FIX/LME Load Testing at Scale

> A design showcase of the core idea and the technology stack for a Kubernetes-native tool
> that validates exchange turnaround time under extreme order volume (target ~300M/day,
> stress ceiling ~1B/day) without instrumenting the application for per-message telemetry.

---

## 1. The core idea

Most load-testing tools measure latency by instrumenting the application: wrap every
send/ack, emit a metric, ship it. At 300M–1B messages/day that telemetry becomes a second
load test on your own observability stack.

This system flips the model: **capture the wire, compute later.**

- A fleet of Go **worker pods** drives real FIX / LME-proprietary-binary orders at a
  configurable rate to a set of gateway endpoints.
- A **tcpdump sidecar** in each pod captures the actual network traffic to a shared volume.
- A separate **batch parser** reconstructs, for every order, the true turnaround:
  `send → order acknowledgement → trade`, straight from packet timestamps.
- Results are stored as compact **aggregates in PostgreSQL** and per-message records in
  **Parquet**, then explored through a **web UI + REST API**.
- A dedicated **Backend Orchestrator** provisions and tears down the worker pods, injects
  each run's **user identity, target endpoints and credentials**, and monitors per-node
  progress.

The hot path stays lean (no telemetry per message); measurement is exact at the network
layer; and because both directions of a correlation are captured on the **same pod
interface**, turnaround uses a **single clock — no cross-host skew**.

```
   +--------------------------- Control Plane (Go) ---------------------------+
   |  REST API + embedded Web UI                                              |
   |  Templates / Plans / Runs  •  plan & launch  •  status & results         |
   +---------------------------------+----------------------------------------+
                                     | launch (RunSpec: plan, shards, target,
                                     |   workers, rate, user pool)
                                     v
   +---------------------- Backend Orchestrator (separate) -------------------+
   |  provision / tear down worker pods   •   inject workload config         |
   |  watch Job/Pod status + worker heartbeats   •   report / reconcile      |
   +--------+---------------------------------------------+-------------------+
            | k8s API: create/delete Job, CM, Secret      ^ watch/poll status
            v                                             | + run_events
   +-------------------------- Run = Job (N worker pods) --+------------------+
   |  Pod i                                                                   |
   |    [ Load Worker ]  claims slice; leases user (endpoint/password)         |
   |         | sends FIX / LME-binary orders                                  |
   |         v                                                                |
   |    gateway endpoint(s)                                                   |
   |    [ tcpdump sidecar ] --pcap--> /captures ----------+                   |
   +------------------------------------------------------|-------------------+
                                                          | RWX PVC
   +--------------------- Parse / Ingest (wave, batch) <--+-------------------+
   |  pcap -> FIX/binary decode -> correlate -> turnaround deltas             |
   |       -> Parquet (records) + HDR histograms -> PostgreSQL aggregates     |
   |       -> delete consumed pcap segments                                   |
   +--------------------------------------------------------------------------+

   PostgreSQL: control + per-protocol aggregates     Secrets: per-run credentials
   ConfigMap: worker/run config                      run_events: progress/health
```

The architecture is deliberately **capture-first / file-based batch** ("Approach B"): it
trades real-time visibility for lossless capture, cheap storage, and a PostgreSQL database
that only ever holds control-plane rows and compact aggregates — never a billion raw rows.
The control plane and lifecycle orchestration are split so that the **Backend Orchestrator
is the only component with Kubernetes write access and credential material**.

---

## 2. Design principles

| Principle | What it means here |
|---|---|
| **Capture-first, compute-later** | The load path only sends and captures; correlation and latency math happen out-of-band in batch. |
| **Single-clock turnaround** | Send and receive of an order are captured on one pod NIC, so `ack - send` is measured on one clock. |
| **Deterministic generation** | Every message is a pure function of `(seed, shard, index)` → reproducible runs and debuggable results. |
| **Bounded storage** | Raw pcap is parsed in waves and deleted; only Parquet records + aggregates are retained. |
| **Horizontal scale by sharding** | The message space is partitioned across worker pods; each pod owns a contiguous shard. |
| **Control / orchestration / data split** | The control plane defines runs; the Backend Orchestrator owns pod lifecycle, secrets and monitoring; workers are ephemeral and unprivileged. |
| **Least-privilege provisioning** | Only the orchestrator can create/delete Jobs and read credential Secrets; workers receive exactly what a run needs. |
| **Fit the platform** | Data plane uses only Kubernetes PV/PVC + an existing PostgreSQL — no Kafka/ClickHouse/S3 required. |

---

## 3. Components and responsibilities

| Component | Responsibility | Key tech |
|---|---|---|
| **Control Plane API/UI** | CRUD for templates/rules/plans, launch runs, status, results; embeds the SPA. | Go `net/http` (1.22 `ServeMux`), `go:embed`, React + MUI |
| **Run Planner / Coordinator (control plane)** | Run state machine (`PENDING→RUNNING→PARSING→FINALIZING→COMPLETED`), shard planning, builds the **RunSpec**, hands it to the Backend Orchestrator, exposes status/results. No direct Kubernetes access. | Pure Go |
| **Backend Orchestrator (separate deployment)** | Receives a RunSpec; **provisions and tears down** the worker Job (N pods); injects the per-run **user**, **target endpoints**, and **credentials** (ConfigMap + Secret); **watches** Job/Pod status and worker heartbeats to monitor each node's progress; retries/replaces failed pods, marks shards failed; reports state back. | Go; `client-go` (Jobs, Pods, Secrets, ConfigMaps), informers/watches, RBAC, per-run ServiceAccount |
| **Worker users & credentials** | Configured in **Settings** (PostgreSQL) and selected per execution; workers lease a matching user (endpoint + password) via the API at claim time. Passwords are write-only via the API and never logged. | PostgreSQL, API claim/release, RBAC |
| **Load Worker** | **Claims an unprocessed protocol-specific slice** (plan id, protocol, message range, rate, seed), leases a matching configured user **from the execution's selected pool** (endpoint/password), renders messages for that protocol, rate-limits sends, reconnects with backoff, and **exits when no slices remain or no matching user is available**. | Go; `Session` interface; token-bucket scheduler; claim/complete API |
| **Capture sidecar** | Follows the endpoint the worker leases via a shared pod-local file, starts `tcpdump` for exactly that endpoint, and signals capture-ready before the worker sends; no static endpoints. | `tcpdump -i any -nn -s 0 -B 4096 -C <MB>`, `CAP_NET_RAW` |
| **Parse / Ingest** | Parse pcap (FIX + LME binary), correlate orders, compute deltas, write Parquet + per-protocol aggregates, delete pcap. | `pcapgo`, in-house decoders, HDR histograms, Parquet *(deferred)* |
| **Store** | Control tables + per-protocol aggregates; per-interval latency percentiles. | PostgreSQL 17, `pgx/v5`, `CopyFrom`, advisory-locked migrations |
| **Results** | Timeseries/percentiles (FIX vs BIN) from PG; per-order drill-down from Parquet. | SQL; DuckDB over Parquet *(deferred)* |
| **Web UI** | Template/Plan editors, nested rules, run launcher, live status, lifecycle preview, turnaround results (FIX/BIN tabs). | React + MUI (Vite), embedded via `go:embed` |

---

## 4. Message model — templates, rules, plans

A message is a **template with placeholders**, filled by deterministic rules. Rules belong
to their template; a **plan** is a weighted mix of templates.

- **Template**: SOH-delimited FIX (`35=D|11={ClOrdID}|55={Symbol}`) or a binary template
  with `{placeholders}`, plus the set of field rules that populate it.
- **Variation rules** (one per field): `seq` (increase/decrease), `int_range` /
  `decimal_range` (random from range), `choice` / `weighted` (random from list), `normal`,
  `lookup` (instrument catalog), `timestamp`, and **`ref`** — reference a prior message's
  field (e.g. `OrigClOrdID` → a previous order's `ClOrdID`, nearest or random prior, within
  the shard).
- **Plan**: weighted set of templates (e.g. 60% New / 20% Cancel / 20% Amend). Carries no
  load settings — it is pure message composition.
- **Run**: one plan plus execution parameters — target messages, worker count, per-worker
  rate, endpoints, seed. Duration is derived: `ceil(target / (workers × rate))`.
- **Determinism**: the RNG is seeded from `hash(seed, shard, index, field)`, so the same
  inputs always produce the same messages (and the same cross-message references).

---

## 5. Run lifecycle

```
 PENDING --request--> PROVISIONING --pods ready--> RUNNING --workers done--> PARSING --> FINALIZING --> COMPLETED
    |                      |                          |                          |
    +--> STOPPED           +--> FAILED                +--> STOPPED / FAILED      +--> FAILED
```

- **Plan** (`POST /plans/{id}/preview`) renders a short lifecycle sequence; `POST /runs/plan`
  previews the shard split — both side-effect free.
- **Launch** (`POST /runs`) persists the run, plans shards, and submits a **RunSpec** to the
  Backend Orchestrator.
- **Provision** — the orchestrator creates a Kubernetes Job (N worker pods), a ConfigMap with
  the shard/endpoint spec, and mounts the per-run credential **Secret**; each pod is one
  worker node configured with the run's user, endpoint and credentials.
- **Protocol split** — an execution includes every protocol in its message mix (optionally
  filtered); each protocol has its **own worker count and rate**, and work is partitioned into
  **protocol-specific slices** so FIX and Binary run in parallel with a shared worker pool.
- **Selection & determinism** — the execution selects its FIX/Binary user pool (random or
  manual) and a seed (new or from history); the pool scopes user leasing and the seed makes
  message generation reproducible.
- **Claim / Execute** — each worker claims an unprocessed **protocol-specific slice** (plan
  id, protocol, range, rate, seed), leases a matching user **from the execution's selected
  user pool** (endpoint + password), publishes that endpoint to the capture sidecar, waits
  for capture-ready, sends at the configured rate, marks the slice done, and **exits when no
  slices remain or no user is available**.
- **Monitor** — the orchestrator watches Job/Pod status and worker heartbeats/events, updates
  per-node progress, replaces failed pods within the retry budget or marks shards failed, and
  reports run state back. `GET /runs/{id}/slices/status` reports processed slice counts.
- **Status / Stop** — `GET /runs/{id}/status` reports state and per-shard progress;
  `POST /runs/{id}/stop` asks the orchestrator to tear the Job down.
- **Teardown** — on completion, stop or failure the orchestrator deletes the Job/Pods (with a
  Job TTL as a backstop), removing run config and credential mounts.

### Provisioning, credentials & monitoring

- **User identity & credentials**: each run specifies a user and references credential
  material held in a Kubernetes **Secret**. The orchestrator mounts/injects it only into the
  worker pods; it is never surfaced by the API or written to logs.
- **Endpoints & capture coherence**: the execution selects FIX/Binary users; workers lease a
  user and publish its endpoint to the pod-local capture file. The capture sidecar starts
  tcpdump for exactly that endpoint and signals ready before the worker sends. No endpoints
  are configured in the deployment.
- **Least privilege**: only the orchestrator has RBAC to create/delete Jobs and read the
  scoped Secrets; workers run under a per-run ServiceAccount with no Kubernetes write access.
- **Monitoring & reconciliation**: a watch/reconcile loop compares the desired node count
  against actual Job/Pod status, consumes worker heartbeats/progress (via `run_events`), and
  drives retries, failure marking and teardown.

---

## 6. Measurement methodology

For each order we correlate on `ClOrdID` (FIX tag 11) / order id (binary decode), keeping
**FIX and BIN results separate**:

| Metric | Definition |
|---|---|
| **Ack turnaround** | `t(ExecutionReport ack) − t(order sent)` |
| **Trade turnaround** | `t(first trade) − t(order sent)` (also last trade) |
| **No-response** | order with no matching ack within a timeout, classified explicitly |

Deltas come from pcap capture timestamps on a single pod clock. Aggregation is done with
**HDR histograms per (protocol, interval, instrument, shard)**, producing mean/min/max and
p50/p80/p90/p99 for **FIX** and **BIN** independently.

---

## 7. Storage model and sizing

**PostgreSQL** (control + results): `templates`, `variation_rules`, `mixes` (the Plan:
weighted templates), `instruments`, `runs` (incl. `target_messages`, `rate_per_worker`,
`target_rate`, `duration_sec`, timestamps), `run_shards`, `run_events`,
`run_protocol_stats` (per run × `FIX`/`BIN`), `parsed_segments`, `agg_interval`, `agg_run`.

**PVC** (RWX): rotating pcap (ephemeral) and Parquet (retained).

| Data | ~300M/day | ~1B/day | Handling |
|---|---|---|---|
| Raw pcap | ~300 GB | ~1 TB | Wave-parsed and deleted → live PVC stays ~GBs |
| Parquet records (~60 B/order) | ~18 GB | ~60 GB | Retained on PVC |
| PG aggregates (~7M rows/day) | small | small | 1-min × ~100 instruments × ~50 shards |

Wave parsing is what makes 1B messages feasible on a shared volume: capture, parse, delete —
continuously.

---

## 8. Technology stack

| Layer | Technology | Why it fits |
|---|---|---|
| Language | **Go 1.27** | High-throughput concurrency, single static binary, matches the existing driver |
| HTTP / API | **`net/http`** with Go 1.22 method patterns | No framework overhead; small surface |
| Database | **PostgreSQL 17 + `pgx/v5`** | Already present; batched `CopyFrom`, idempotent upsert, advisory-locked migrations |
| Capture | **`tcpdump`** (`CAP_NET_RAW`) | Faithful wire capture; long toolsmith track record; no kernel modules |
| Worker runtime | **Kubernetes Jobs + RWX PVC** | Ephemeral per-run worker nodes; shared capture/Parquet volume |
| **Backend Orchestrator** | **`client-go`** (Jobs, Pods, Secrets, ConfigMaps; informers/watches) | Provision/teardown + per-node status monitoring as a dedicated, least-privilege service |
| Pcap / protocol | **`pcapgo` + in-house FIX/LME decoders** *(deferred)* | Reuse existing parsers; stream packet-by-packet |
| Latency stats | **`HdrHistogram`** *(deferred)* | Accurate tail percentiles, per protocol, at low storage cost |
| Columnar / query | **Parquet + DuckDB (go-duckdb)** *(deferred)* | Cheap per-message retention; SQL drill-down over files |
| Web UI | **React + MUI (Vite)**, embedded via `go:embed` | Consistent, accessible UI; XSS-safe rendering |
| Testing | **`go test`**, `httptest`, local PostgreSQL, `kind` *(deferred)* | Real DB round-trips; deterministic fakes for clock/session |

---

## 9. Key decisions and trade-offs

- **Approach B (capture-first batch) over live streaming.** Lossless capture, cheapest
  storage, PG isolated from 1B-row ingest. Cost: results are delayed, two-phase pipeline.
- **Separate Backend Orchestrator over in-process job creation.** The control plane stays
  API-only; the orchestrator is the single component with Kubernetes write access and
  credential handling, which improves security, scaling and independent failure isolation.
- **tcpdump sidecar over eBPF.** Simpler and portable; cost is a `NET_RAW` capability and
  per-pod capture tuning.
- **PostgreSQL + Parquet over Kafka/ClickHouse.** Honors the "PV/PVC + existing PG only"
  constraint. PG stays small; Parquet carries raw records.
- **Deterministic templates over record-replay.** Declarative, reproducible, and expressive
  of "combinations"; replay can be added later.
- **Wave parsing over post-run parsing.** Keeps the shared volume bounded to GBs instead of
  provisioning ~1 TB per 1B-message run.
- **No-op orchestrator for local dev.** The full plan/launch/status UX runs without a
  cluster; the real `client-go` orchestrator drops in behind the same interface.

---

## 10. Scaling and performance envelope

- **Throughput:** ~11.5k msg/s at 1B/day, ~3.5k msg/s at 300M/day; design headroom for
  ~100k/s bursts (more workers, tuned capture buffers).
- **Horizontal scale:** increase `worker_count` → more shards → more pods. The shard planner
  keeps partitions contiguous with no gaps/overlap; rates sum to the target. The orchestrator
  reconciles the actual pod count to the desired count.
- **Capture tuning:** `-s 0` full packets, `-B 4096` buffer, `-C` rotation, endpoint-scoped
  BPF filter; monitor kernel drop counts and flag `capture_incomplete` if any are dropped.
- **Rate control:** per-worker token-bucket scheduler with optional ramp profiles and
  context-aware cancellation.

---

## 11. Implementation status

**Built and reviewed (branch `feat/loadtest-v1`):**
domain model; PostgreSQL store (schema, migrations, idempotent upserts, per-protocol
`run_protocol_stats`); env config; template parser; deterministic variation rules incl. the
`ref` reference rule (OrigClOrdID → prior ClOrdID, previous/random); renderer + weighted
plans; pluggable encoder adapter; REST CRUD for templates/rules/plans and run lifecycle
(shard planning, target-message runs with run-owned `rate_per_worker`, timestamps,
per-protocol stats, lifecycle preview); React + MUI UI (sidebar Templates/Plans/Runs, nested
rules, plan lifecycle preview, FIX/BIN turnaround tabs); worker driver with send→reconnect;
tcpdump argv + drop stats; coordinator state machine + RunSpec/Job builder with a
`client-go` `K8sOrchestrator` and a local `NoopOrchestrator`; **work-slice queue** with
claim/complete/status endpoints; **claim-loop worker** that drains slices and exits; a Helm
chart (API + scaled worker Job + shared ConfigMap/Secret); Kubernetes manifests.

**Designed / next:**
run the orchestrator as its own deployment with per-run **user + credential Secret**
injection and a **watch/reconcile monitor** for per-node progress and pod replacement;
pcap segment discovery; FIX/BIN correlation; Parquet writer; HDR ingestion; metrics/DuckDB
drill-down; retention; `kind` integration; capture-correctness load test; scale runbook.

---

## 12. Repository map

```
cmd/api                 REST API + embedded UI server
cmd/worker              worker entrypoint (Session wiring TODO)
cmd/orchestrator        Backend Orchestrator service (planned: separate deployment)
internal/model          domain types
internal/store          PostgreSQL schema + access (control, per-protocol stats)
internal/generate       template parsing, variation rules (incl. ref), renderer, plan mix
internal/adapter        FIX/LME validation seam (in-house encoder TODO)
internal/worker         shard planner, rate scheduler, driver + Session seam
internal/capture        tcpdump argv + drop-stat parsing
internal/coordinator    state machine, RunSpec/Job builder, client-go + no-op orchestrators
internal/api            HTTP handlers, router, RunService seam
web                     embedded React + MUI SPA
deploy/k8s              manifests (incl. examples/) + capture sidecar
deploy/helm/loadtest    Helm chart: API Deployment/Service, scaled worker Job, shared config/secret
docs/plans              design + implementation plan
```

---

*This document pairs with the detailed design (`docs/plans/2026-12-17-kubernetes-fix-loadtesting-design.md`)
and implementation plan (`docs/plans/2026-12-17-kubernetes-fix-loadtesting.md`).*