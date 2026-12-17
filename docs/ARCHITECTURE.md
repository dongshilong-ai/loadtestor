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

The hot path stays lean (no telemetry per message); measurement is exact at the network
layer; and because both directions of a correlation are captured on the **same pod
interface**, turnaround uses a **single clock — no cross-host skew**.

```
             +--------------------------------------------------------------+
             |  Control Plane (Go): REST API + embedded Web UI             |
             |  templates / rules / mixes  •  plan & launch runs            |
             |  Run Coordinator   •  status & results                       |
             +---------------------+----------------------+-----------------+
                                   | SQL                  | queries
                        +----------v---------+   +---------v----------+
                        |  PostgreSQL        |   |  Results query      |
                        |  control + aggs    |   |  (DuckDB over       |
                        +--------------------+   |   Parquet)          |
                                                 +---------+----------+
   +---------------------- Run = Kubernetes Job (N pods) -----+-------------+
   |  Pod i                                                  |             |
   |    [ Load Worker ] --sends orders--> gateway endpoints   |             |
   |    [ tcpdump sidecar ] --writes pcap--> /captures  ------+--> RWX PVC  |
   +----------------------------------------------------------+             |
                                                                           |
   +---------------------- Parse / Ingest (wave, batch) ------------------v--+
   |  pcap -> FIX/binary decode -> correlate ClOrdID -> ack/trade -> deltas  |
   |         -> Parquet (per-message)   +   -> HDR histograms -> PG aggs     |
   |         -> delete consumed pcap segments (bounded storage)              |
   +-------------------------------------------------------------------------+
```

The architecture is deliberately **capture-first / file-based batch** ("Approach B"): it
trades real-time visibility for lossless capture, cheap storage, and a PostgreSQL database
that only ever holds control-plane rows and compact aggregates — never a billion raw rows.

---

## 2. Design principles

| Principle | What it means here |
|---|---|
| **Capture-first, compute-later** | The load path only sends and captures; correlation and latency math happen out-of-band in batch. |
| **Single-clock turnaround** | Send and receive of an order are captured on one pod NIC, so `ack - send` is measured on one clock. |
| **Deterministic generation** | Every message is a pure function of `(seed, shard, index)` → reproducible runs and debuggable results. |
| **Bounded storage** | Raw pcap is parsed in waves and deleted; only Parquet records + aggregates are retained. |
| **Horizontal scale by sharding** | The message space is partitioned across worker pods; each pod owns a contiguous shard. |
| **Control/data-plane split** | A small control plane (API/UI/coordinator + PG) orchestrates; workers and parsers are ephemeral Jobs. |
| **Fit the platform** | Data plane uses only Kubernetes PV/PVC + an existing PostgreSQL — no Kafka/ClickHouse/S3 required. |

---

## 3. Components and responsibilities

| Component | Responsibility | Key tech |
|---|---|---|
| **Control Plane API/UI** | CRUD for templates/rules/mixes, plan & launch runs, status, (later) results; embeds the SPA. | Go `net/http` (1.22 `ServeMux`), `go:embed`, vanilla JS |
| **Run Coordinator** | State machine (`PENDING→RUNNING→PARSING→FINALIZING→COMPLETED`), shard planning, builds the worker Job spec, creates/deletes Jobs. | Pure Go; `JobOrchestrator` seam (no-op locally, `client-go` in-cluster) |
| **Load Worker** | Renders messages from mix+rules, rate-limits sends, maintains FIX/binary sessions, reconnects with backoff. | Go; `Session` interface; token-bucket scheduler |
| **Capture sidecar** | Captures traffic to/from gateway endpoints into rotating pcap files. | `tcpdump -i any -nn -s 0 -B 4096 -C <MB>`, `CAP_NET_RAW` |
| **Parse / Ingest** | Parse pcap (FIX + LME binary), correlate orders, compute deltas, write Parquet + aggregates, delete pcap. | `pcapgo`, in-house decoders, HDR histograms, Parquet *(deferred)* |
| **Store** | Control tables + aggregates; per-interval latency percentiles. | PostgreSQL 17, `pgx/v5`, `CopyFrom`, advisory-locked migrations |
| **Results** | Timeseries/percentiles from PG; per-order drill-down from Parquet. | SQL; DuckDB over Parquet *(deferred)* |
| **Web UI** | Template/mix editor, run plan preview, launcher, live status + stop. | Vanilla JS `fetch`, `textContent` rendering (XSS-safe) |

---

## 4. Message model — templates + field variation

A message is **a template with placeholders**, filled by deterministic rules, chosen from a
weighted **mix**.

- **Template**: SOH-delimited FIX (`35=D|11={ClOrdID}|55={Symbol}`) or a binary template
  with `{placeholders}`.
- **Variation rules** (per placeholder): `seq`, `int_range`, `decimal_range`, `normal`,
  `choice`, `weighted`, `lookup` (instrument catalog), `timestamp`.
- **Mix**: weighted set of templates (e.g. 70% New / 20% Cancel / 10% Replace).
- **Determinism**: the RNG is seeded from `hash(seed, shard, index, field)`, so the same
  inputs always produce the same messages.

This makes runs **reproducible** and lets the UI express intent declaratively rather than
scripting individual messages.

---

## 5. Run lifecycle

```
 PENDING --start--> RUNNING --workers done--> PARSING --all parsed--> FINALIZING --> COMPLETED
    |                 |                         |                        |
    +--> STOPPED      +--> STOPPED / FAILED     +--> FAILED              +--> FAILED
```

- **Plan** (`POST /runs/plan`) previews the shard split without side effects.
- **Create/Launch** (`POST /runs`) persists the run, plans shards, and asks the coordinator
  to create the worker Job.
- **Status** (`GET /runs/{id}/status`) reports state, total messages, and per-shard state.
- **Stop** (`POST /runs/{id}/stop`) is allowed only from active states.

---

## 6. Measurement methodology

For each order we correlate on `ClOrdID` (FIX tag 11) / order id (binary decode):

| Metric | Definition |
|---|---|
| **Ack turnaround** | `t(ExecutionReport ack) − t(order sent)` |
| **Trade turnaround** | `t(first trade) − t(order sent)` (also last trade) |
| **No-response** | order with no matching ack within a timeout, classified explicitly |

Deltas come from pcap capture timestamps on a single pod clock. Aggregation is done with
**HDR histograms per (interval, instrument, shard)**, so p50/p90/p95/p99/max are cheap to
store and fast to query without scanning raw records.

---

## 7. Storage model and sizing

**PostgreSQL** (control + results): `templates`, `variation_rules`, `mixes`, `instruments`,
`runs`, `run_shards`, `run_events`, `parsed_segments`, `agg_interval`, `agg_run`.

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
| Orchestration | **Kubernetes Jobs + RWX PVC** | Ephemeral per-run workers; shared capture/Parquet volume |
| Job API (in-cluster) | **`client-go`** *(deferred)* | Create/delete Jobs from the coordinator |
| Pcap / protocol | **`pcapgo` + in-house FIX/LME decoders** *(deferred)* | Reuse existing parsers; stream packet-by-packet |
| Latency stats | **`HdrHistogram`** *(deferred)* | Accurate tail percentiles at low storage cost |
| Columnar / query | **Parquet + DuckDB (go-duckdb)** *(deferred)* | Cheap per-message retention; SQL drill-down over files |
| Web UI | **vanilla JS + CSS**, embedded via `go:embed` | Zero build step, no CDN, XSS-safe rendering |
| Testing | **`go test`**, `httptest`, local PostgreSQL, `kind` *(deferred)* | Real DB round-trips; deterministic fakes for clock/session |

---

## 9. Key decisions and trade-offs

- **Approach B (capture-first batch) over live streaming.** Lossless capture, cheapest
  storage, PG isolated from 1B-row ingest. Cost: results are delayed, two-phase pipeline.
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
  keeps partitions contiguous with no gaps/overlap; rates sum to the target.
- **Capture tuning:** `-s 0` full packets, `-B 4096` buffer, `-C` rotation, endpoint-scoped
  BPF filter; monitor kernel drop counts and flag `capture_incomplete` if any are dropped.
- **Rate control:** per-worker token-bucket scheduler with optional ramp profiles and
  context-aware cancellation.

---

## 11. Implementation status

**Built and reviewed (branch `feat/loadtest-v1`):**
domain model; PostgreSQL store (schema, idempotent aggregate upsert, migration lock);
env config; template parser; deterministic variation rules; renderer + weighted mix;
pluggable encoder adapter (FIX/LME structural validators); REST CRUD + validation
(server-generated UUIDs, input checks, catalog-aware); embedded web UI (template/mix/rule
editor, **run plan preview, launcher, live status, stop**); shard planner; context-aware
rate scheduler; worker driver with send→reconnect retry loop; tcpdump argv + drop-stat
parser; coordinator state machine + Job-spec builder + orchestrator seam (no-op locally);
run planning/lifecycle API; `/healthz`; Kubernetes manifests (namespace, RWX PVC, RBAC,
API Deployment/Service, example worker/parse Jobs, capture entrypoint).

**Designed, deferred (traffic analysis & cluster integration):**
real `client-go` Job orchestrator; pcap segment discovery; FIX/binary correlation; Parquet
writer; HDR histogram ingestion; metrics API; DuckDB drill-down; retention/cleanup;
`kind`-based integration test; capture-correctness load test; scale runbook.

---

## 12. Repository map

```
cmd/api            REST API + embedded UI server
cmd/worker         worker entrypoint (Session wiring TODO)
internal/model     domain types
internal/store     PostgreSQL schema + access (control + aggregates)
internal/generate  template parsing, variation rules, renderer, mix
internal/adapter   FIX/LME validation seam (in-house encoder TODO)
internal/worker    shard planner, rate scheduler, driver + Session seam
internal/capture   tcpdump argv + drop-stat parsing
internal/coordinator  state machine, Job spec, orchestrator seam
internal/api       HTTP handlers, router, RunService seam
web                embedded SPA (templates/rules/mixes + runs)
deploy/k8s         manifests (incl. examples/) + capture sidecar
docs/plans         design + implementation plan
```

---

*This document pairs with the detailed design (`docs/plans/2026-12-17-kubernetes-fix-loadtesting-design.md`)
and implementation plan (`docs/plans/2026-12-17-kubernetes-fix-loadtesting.md`).*