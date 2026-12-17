# Design: Kubernetes-Based FIX / LME Load & Performance Testing Tool

- **Status:** Approved (architecture = Approach B, capture-first batch)
- **Date:** 2026-12-17
- **Author:** (design session)

## 1. Problem & Goals

Build a horizontally scalable, Kubernetes-native load & performance testing tool that
generates massive volumes of FIX and LME proprietary-binary messages (target: 300M/day
business, 1B/day stress ceiling) against a set of gateway endpoints, and measures
**exchange turnaround time** — the latency from an order being sent to the order
acknowledgement and trades being received.

Performance data is collected at the **network layer** (tcpdump-style capture), not via
application instrumentation, to avoid per-message telemetry overhead at scale. An
existing Golang service already handles the FIX/binary interaction with the target
system and is reused as the load driver.

### Goals
- Configurable rate and duration; support ~3.5k–11.5k msg/s averages with ~100k/s bursts.
- Horizontally scalable across worker pods.
- Web UI + REST API to prepare message templates/variation combinations, launch runs,
  and inspect status/results.
- Accurate, clock-consistent turnaround measurement from packet timestamps.
- Retain parsed per-message records + aggregates; discard raw packet captures.

### Non-Goals
- Application-level tracing/telemetry.
- Stateful order-book matching simulation beyond order-lifecycle templates.
- Real-time streaming analytics (results are batch/interval, with incremental updates).

## 2. Constraints & Decisions

| Area | Decision |
|------|----------|
| Protocols | FIX + LME proprietary binary; existing Go parsers for both are reused |
| Load driver | Extend the existing Go service |
| Data plane infra | Only Kubernetes PV/PVC + existing PostgreSQL (no Kafka/ClickHouse/S3) |
| Captures | `tcpdump` sidecar per worker pod (CAP_NET_RAW) |
| Raw capture retention | Deleted after parsing (wave-based, incremental) |
| Parsed retention | Parquet segments on PV + aggregates in PostgreSQL |
| Storage class | **RWX** shared volume (NFS/CephFS/Longhorn) for captures + Parquet |
| Control plane | Go REST API + embedded Web UI |
| Message model | Templates + field variation + weighted mixes |

## 3. Architecture (Approach B — capture-first, batch parse)

```
┌─────────────────────────────────────────────────────────────┐
│  Control Plane (Go)  —  REST API + embedded Web UI           │
│  • template/rule/mix CRUD   • run launcher   • status/results│
│  • Run Coordinator (spawns k8s Jobs, tracks state)           │
└───────────────┬──────────────────────────────┬──────────────┘
                │ creates Jobs / reads PG      │ queries
        ┌───────▼────────┐              ┌───────▼────────┐
        │ PostgreSQL     │              │ Results Query  │
        │ control + aggs │              │ (DuckDB over   │
        └────────────────┘              │  Parquet)      │
                                         └───────┬────────┘
   ┌──────────────── Run (k8s Job, N pods) ───────┼────────────────┐
   │  Pod i:                                       │                │
   │   [Load Worker]──sends──▶ gateway endpoints   │                │
   │   [tcpdump sidecar]──writes──▶ /captures/run_i/part-*.pcap ────┘
   └───────────────────────────────────────────────┬──────────────┘
                                                     │ RWX PVC
   ┌──────────────── Parse/Ingest (wave Job) ───────▼──────────────┐
   │ pcap → FIX/binary parse → correlate ClOrdID/OrderID           │
   │      → turnaround deltas                                       │
   │      → Parquet segments (PV) + aggregates (PG via COPY)        │
   │      → delete consumed pcap segments                           │
   └────────────────────────────────────────────────────────────────┘
```

### Key properties
- Send and receive are captured on the **same pod interface**, so turnaround is computed
  from a single clock per correlation — no cross-host clock skew.
- Capture is decoupled from parsing (file-based batches); parsing runs incrementally
  ("waves") during the run to bound PVC usage.
- PostgreSQL holds only control-plane data and compact aggregates; bulk per-order records
  live in Parquet on the PV.

## 4. Components

### 4.1 Control Plane (Go: REST API + Web UI)
- CRUD for templates, variation rules, mixes, and instrument catalog.
- Run lifecycle: create/start/stop/status/results.
- Embeds the Web UI (static assets served by the API binary).
- Backed by PostgreSQL.

REST sketch:
- `POST/GET/PUT/DELETE /api/v1/templates`
- `POST/GET/PUT/DELETE /api/v1/rules`
- `POST/GET/PUT/DELETE /api/v1/mixes`
- `GET /api/v1/instruments`
- `POST /api/v1/runs` (create + start), `GET /api/v1/runs`, `GET /api/v1/runs/{id}`
- `POST /api/v1/runs/{id}/stop`
- `GET /api/v1/runs/{id}/status`
- `GET /api/v1/runs/{id}/metrics?interval=&instrument=`
- `GET /api/v1/runs/{id}/orders?filters...` (DuckDB drill-down)

Web UI pages: Templates, Mix Builder, Launch Run, Live Run Dashboard (polling),
Results/Analysis (throughput; p50/p95/p99 over time; per instrument; error breakdown;
order drill-down).

### 4.2 Run Coordinator
- Part of the control plane (may be a separate goroutine/deployment).
- On run creation: compute shard plan `(startIndex, count, rateProfile, seed, endpoints)`
  per worker; choose worker count; create the worker Job and per-run PVC subdirectories.
- Track shard/job state; transition run state machine
  `PENDING → RUNNING → PARSING → FINALIZING → COMPLETED | FAILED | STOPPED`.
- Monitor tcpdump drop metrics; flag `capture_incomplete` if kernel drops > 0.

### 4.3 Load Worker (extend existing Go service)
- Inputs: shard spec, rate profile, endpoint set, rendered template/mix, deterministic seed.
- Drives existing FIX/binary sessions at a configured rate (token-bucket/scheduler).
- Reconnect with backoff on session failure; emit `run_events` on errors.
- Does not perform telemetry collection; capture is handled by the sidecar.
- Deterministic generation: `f(seed, shard, index)` for reproducibility.

### 4.4 Capture Sidecar (`tcpdump`)
- Runs per worker pod with `CAP_NET_RAW`; BPF filter to target gateway IPs/ports.
- Tuned buffers (`-B`), snaplen (full for FIX/binary parsing), time-ordered output,
  rotating pcap files (`-G`/`-C`) written to `/captures/<run>/<worker>/part-*.pcap`.
- Emits kernel packet-drop stats for completeness verification.

### 4.5 Parse / Ingest (wave Job)
- Consumes *completed* pcap segments from the PVC continuously during the run.
- Parses FIX + binary with existing parsers.
- Correlates outbound order (`ClOrdID`, tag 11) with inbound
  `ExecutionReport` ack (`39`/`150`) and trades (ExecutionReport fill or trade messages;
  binary mappings via existing decoder → OrderID).
- Computes deltas: `send→ack`, `send→first trade`, `send→last trade`.
- Writes Parquet segments (partitioned by run/date/shard) to the PV.
- Computes per-interval aggregates (HDR histograms) and bulk-`COPY`s to PostgreSQL.
- Records processed segments in `parsed_segments` for idempotency; deletes consumed pcap.

### 4.6 Results Query
- Dashboards read PostgreSQL aggregates.
- Order-level drill-down reads Parquet via **DuckDB** (embedded library/CLI, no separate
  service) exposed through the API.

## 5. Data Flow
1. **Prepare** — define templates + field-variation rules + weighted mix in the UI → PG.
2. **Launch** — API creates `Run`; coordinator computes shards and spawns worker Job
   (parallelism = N) on a per-run RWX PVC.
3. **Execute** — workers send at configured rate; sidecars rotate pcap to PVC.
4. **Parse (wave)** — parser consumes completed segments during the run; emits Parquet +
   aggregates; deletes pcap.
5. **Analyze** — UI reads PG aggregates; DuckDB-over-Parquet for drill-down.
6. **Retain** — pcap discarded post-parse; Parquet + aggregates retained per policy.

## 6. Data Model (PostgreSQL)

**Control**
- `templates(id, name, protocol, body, created_at, updated_at)`
- `variation_rules(id, template_id, field, rule_type, params_json)`
- `mixes(id, name, items_json /* weighted template refs */)`
- `instruments(symbol, ...catalog fields...)`
- `runs(id, name, mix_id, target_rate, duration, worker_count, endpoints_json, seed, state,
  created_at, started_at, finished_at)`
- `run_shards(run_id, shard_id, start_index, count, rate_profile_json, state, worker_pod)`
- `run_events(id, run_id, shard_id, ts, level, message)`
- `parsed_segments(run_id, worker_id, segment_name, parsed_at)` (idempotency)

**Results**
- `agg_interval(run_id, interval_start, instrument, shard_id, sent, acked, traded,
  errors, ack_p50, ack_p90, ack_p95, ack_p99, ack_max, trade_p50, trade_p95, trade_p99)`
- `agg_run(run_id, ...rollups...)`

Raw per-order records: Parquet (not PG).

## 7. Message Generation Model

- **Template**: ordered tag/value FIX (SOH-delimited) or binary struct with `{placeholder}`s.
- **Variation rules (per placeholder)**:
  - `seq(prefix, start, step)` — unique ids (e.g., `ClOrdID`)
  - `int_range / decimal_range(min, max[, distribution])`
  - `normal(mean, std)`
  - `choice([...])`, `weighted({value: weight})`
  - `lookup(instrument.field)` — from catalog (symbol, tick size, etc.)
  - `timestamp(now)` — e.g., `SendingTime`
- **Mix**: weighted set of templates (e.g., 70% New / 20% Cancel / 10% Replace).
  Cancel/Replace may resolve a previously generated id within the shard (optional, light
  stateful extension).
- **Validation**: dry-run encode using the existing encoder/parser before a run; all
  fields constrained; deterministic given `(seed, shard, index)`.

## 8. Storage Sizing

| Data | Estimate |
|------|----------|
| Raw pcap | ~1 TB @1B orders (~3B packets × ~340 B); ~300 GB @300M. Bounded to a few GB live via wave parsing |
| Parquet parsed | ~60 GB @1B; ~18 GB @300M (~60 B/order compressed) |
| PG aggregates | ~7 M rows/day (1-min × ~100 instruments × ~50 shards) — small |

**Prerequisite:** RWX StorageClass for the shared capture/Parquet volume. Fallback (if
RWO only): per-worker PVCs mounted into the parse Job.

## 9. Reliability & Error Handling

- **Worker:** session reconnect with backoff; rate scheduler continuity; failures logged
  to `run_events`; non-zero exit on fatal → coordinator marks shard failed.
- **Capture:** monitor tcpdump kernel-drop stats; drops > 0 → run flagged
  `capture_incomplete`; tune `-B`/snaplen/rotation or add workers.
- **Parser:** idempotent per segment (`parsed_segments`); restartable; safe re-consume.
- **Correlation:** orders with no ack within timeout recorded with `ack = null` and
  classified `no_response`.
- **Finalization:** only after all shards complete and all segments parsed.
- **Cleanup:** pcap deleted after successful parse; Parquet/aggregate retention policy.

## 10. Kubernetes Specifics

- **Deployments:** `api+ui` (RBAC to create Jobs for `runs`), optional `parse-worker`.
- **Per-run Job:** parallelism = worker count; each pod has driver container + tcpdump
  sidecar; `CAP_NET_RAW`; resource requests/limits; `topologySpreadConstraints` to avoid
  node capture contention.
- **Parse wave Job:** mounts the RWX PVC; runs incrementally during the run.
- **Config/Secrets:** gateway endpoints, credentials, parser config, capture tuning.
- **PVC:** one RWX PVC per run (or a shared PVC with per-run subdirectories).
- **Security:** least-privilege; only `CAP_NET_RAW` added; non-root where possible.

## 11. Testing Strategy

- **Unit:** deterministic rendering `(seed, shard, index)`; FIX/binary encode; correlation
  logic; histogram/percentile math.
- **Golden fixtures:** known pcap → expected send/ack/trade turnarounds.
- **Integration:** `kind` cluster + mock FIX gateway with injected fixed delays; run a
  small test (e.g., 1k msgs) and verify percentiles match injected latency.
- **Capture correctness:** verify drop-free capture at target rate (`-B`, workers count).
- **Chaos:** kill worker/parser mid-run; verify resume/idempotency.
- **Scale:** staged tests to 300M (business target) then 1B (stress ceiling).

## 12. Implementation Roadmap (high level)

- **Phase 0:** Repo scaffold, CI, `kind` + mock FIX gateway, PG schema, confirm RWX storage.
- **Phase 1:** Template/rule/mix model + renderer + validation + API CRUD + UI editor.
- **Phase 2:** Worker rate scheduler/sharding/deterministic seeds; tcpdump sidecar;
  coordinator + k8s Job orchestration; run status.
- **Phase 3:** Parse/ingest pipeline (pcap→parse→correlate→Parquet + PG aggregates);
  wave parsing; idempotency; drop monitoring.
- **Phase 4:** Results API + UI dashboards/drill-down (DuckDB + PG); retention/cleanup.
- **Phase 5:** Hardening (reconnect, chaos, capture-loss verification), docs, scale test.

Detailed task breakdown is produced via the implementation plan (writing-plans skill).