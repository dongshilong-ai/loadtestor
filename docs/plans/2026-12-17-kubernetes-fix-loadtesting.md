# Kubernetes FIX/LME Load & Performance Testing Tool — Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Build a Kubernetes-native, horizontally scalable FIX/LME load generator that drives up to 1B messages/day, captures traffic with tcpdump, and computes exchange turnaround (send→ack→trade) from packet timestamps, with a web UI + REST API for preparing messages, launching runs, and analyzing results.

**Architecture:** Approach B — capture-first, file-based batch. Worker pods (existing Go service extended) send messages and run a tcpdump sidecar that writes rotating pcap files to a shared RWX PVC. A wave-based parse job consumes completed pcaps, correlates orders with acks/trades using existing FIX/binary parsers, writes Parquet to the PV, pushes compact aggregates to PostgreSQL, and deletes consumed pcaps. The control plane (Go REST API + embedded UI) stores definitions and run state in PostgreSQL and orchestrates k8s Jobs.

**Tech Stack:** Go 1.22+; `net/http` (ServeMux) for API; `pgx/v5` PostgreSQL driver; `google/gopacket/pcapgo` pcap reader; `HdrHistogram/hdrhistogram-go`; `marcboeker/go-duckdb` for Parquet drill-down; `k8s.io/client-go` for Job orchestration; `kind` + a mock FIX gateway for integration tests; existing in-house FIX/LME encoder/decoder packages for protocol work.

**Reference design:** `docs/plans/2026-12-17-kubernetes-fix-loadtesting-design.md`

---

## Repository layout (target)

```
loadtest/
  go.mod
  Makefile
  cmd/api/main.go
  cmd/worker/main.go
  cmd/parser/main.go
  internal/model/{run.go,template.go,shard.go}
  internal/store/{db.go,templates.go,runs.go,aggregates.go,migrations/0001_init.sql}
  internal/config/config.go
  internal/generate/{template.go,rules.go,mix.go,render.go}
  internal/adapter/{fix.go,lme.go}        # wraps existing in-house parsers/encoders
  internal/worker/{scheduler.go,shard.go,driver.go}
  internal/capture/{tcpdump.go,drops.go}
  internal/parse/{segments.go,correlate.go,turnaround.go,parquet.go,histo.go}
  internal/coordinator/{coordinator.go,k8s.go,state.go}
  internal/api/{router.go,handlers_templates.go,handlers_runs.go,handlers_metrics.go,duck.go}
  web/                                     # embedded static UI (embed.FS)
  deploy/k8s/{namespace.yaml,rbac.yaml,api.yaml,worker-job.tmpl.yaml,parse-job.tmpl.yaml,pvc.yaml}
  deploy/kind/{kind.yaml,mock-gateway/}
  testdata/pcap/                           # golden capture fixtures
```

Convention: every task ends with a commit. Test commands assume `go test ./...` from repo root. Use a scratch git repo initialized in Task 0.

---

## Phase 0 — Foundation

### Task 0: Initialize repo and toolchain

**Files:**
- Create: `go.mod`, `Makefile`, `.gitignore`, `README.md`

**Step 1: Init module and git**

```bash
git init
go mod init example.com/loadtest
git add -A && git commit -m "chore: init module"
```

**Step 2: Create Makefile**

```makefile
.PHONY: test lint build
test:
	go test ./... -race -count=1
build:
	go build ./...
lint:
	go vet ./...
```

**Step 3: Add .gitignore**

```
/bin
*.pcap
/tmp
```

**Step 4: Commit**

```bash
git add -A && git commit -m "chore: scaffold build tooling"
```

---

### Task 1: Core domain models

**Files:**
- Create: `internal/model/template.go`, `internal/model/run.go`, `internal/model/shard.go`
- Test: `internal/model/model_test.go`

**Step 1: Write failing test**

```go
package model

import "testing"

func TestMixWeightNormalization(t *testing.T) {
	m := Mix{Items: []MixItem{{TemplateID: "a", Weight: 3}, {TemplateID: "b", Weight: 1}}}
	got := m.NormalizedWeights()
	if len(got) != 2 || got[0] != 0.75 || got[1] != 0.25 {
		t.Fatalf("unexpected weights: %v", got)
	}
}

func TestShardCalcs(t *testing.T) {
	s := Shard{StartIndex: 100, Count: 50}
	if s.EndIndex() != 150 { t.Fatalf("end=%d", s.EndIndex()) }
}
```

**Step 2: Run to verify fail**

Run: `go test ./internal/model/ -run TestMix -v`
Expected: FAIL (undefined: Mix)

**Step 3: Implement**

`internal/model/template.go`:
```go
package model

type MixItem struct {
	TemplateID string  `json:"template_id"`
	Weight     float64 `json:"weight"`
}

type Mix struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Items []MixItem `json:"items"`
}

func (m Mix) NormalizedWeights() []float64 {
	var total float64
	for _, it := range m.Items { total += it.Weight }
	out := make([]float64, len(m.Items))
	if total == 0 { return out }
	for i, it := range m.Items { out[i] = it.Weight / total }
	return out
}

type Template struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // "fix" | "lme"
	Body     string `json:"body"`
}

type Rule struct {
	ID         string         `json:"id"`
	TemplateID string         `json:"template_id"`
	Field      string         `json:"field"`
	Type       string         `json:"type"` // seq|int_range|decimal_range|normal|choice|weighted|lookup|timestamp
	Params     map[string]any `json:"params"`
}
```

`internal/model/shard.go`:
```go
package model

type Shard struct {
	RunID      string  `json:"run_id"`
	ID         int     `json:"id"`
	StartIndex int64   `json:"start_index"`
	Count      int64   `json:"count"`
	Rate       float64 `json:"rate"`
	Seed       int64   `json:"seed"`
}

func (s Shard) EndIndex() int64 { return s.StartIndex + s.Count }
```

`internal/model/run.go`:
```go
package model

type RunState string

const (
	StatePending   RunState = "PENDING"
	StateRunning   RunState = "RUNNING"
	StateParsing   RunState = "PARSING"
	StateFinalizing RunState = "FINALIZING"
	StateCompleted RunState = "COMPLETED"
	StateFailed    RunState = "FAILED"
	StateStopped   RunState = "STOPPED"
)

type Run struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	MixID       string   `json:"mix_id"`
	TargetRate  float64  `json:"target_rate"`
	DurationSec int      `json:"duration_sec"`
	WorkerCount int      `json:"worker_count"`
	Endpoints   []string `json:"endpoints"`
	Seed        int64    `json:"seed"`
	State       RunState `json:"state"`
}
```

**Step 4: Run to verify pass**

Run: `go test ./internal/model/ -v` → PASS

**Step 5: Commit**

```bash
git add -A && git commit -m "feat(model): core domain types"
```

---

### Task 2: PostgreSQL schema and store

**Files:**
- Create: `internal/store/migrations/0001_init.sql`, `internal/store/db.go`, `internal/store/templates.go`, `internal/store/runs.go`, `internal/store/aggregates.go`
- Test: `internal/store/store_test.go` (skips without `TEST_PG_DSN`)

**Step 1: Write migration SQL**

```sql
CREATE TABLE IF NOT EXISTS templates (
  id uuid PRIMARY KEY, name text NOT NULL, protocol text NOT NULL,
  body text NOT NULL, created_at timestamptz DEFAULT now(), updated_at timestamptz DEFAULT now());
CREATE TABLE IF NOT EXISTS variation_rules (
  id uuid PRIMARY KEY, template_id uuid REFERENCES templates(id) ON DELETE CASCADE,
  field text NOT NULL, rule_type text NOT NULL, params jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS mixes (
  id uuid PRIMARY KEY, name text NOT NULL, items jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS instruments (
  symbol text PRIMARY KEY, catalog jsonb NOT NULL);
CREATE TABLE IF NOT EXISTS runs (
  id uuid PRIMARY KEY, name text NOT NULL, mix_id uuid, target_rate numeric NOT NULL,
  duration_sec int NOT NULL, worker_count int NOT NULL, endpoints jsonb NOT NULL,
  seed bigint NOT NULL, state text NOT NULL, created_at timestamptz DEFAULT now(),
  started_at timestamptz, finished_at timestamptz);
CREATE TABLE IF NOT EXISTS run_shards (
  run_id uuid REFERENCES runs(id) ON DELETE CASCADE, shard_id int NOT NULL,
  start_index bigint NOT NULL, msg_count bigint NOT NULL, rate numeric NOT NULL,
  state text NOT NULL, worker_pod text, PRIMARY KEY (run_id, shard_id));
CREATE TABLE IF NOT EXISTS run_events (
  id bigserial PRIMARY KEY, run_id uuid, shard_id int, ts timestamptz DEFAULT now(),
  level text, message text);
CREATE TABLE IF NOT EXISTS parsed_segments (
  run_id uuid, worker_id text, segment_name text, parsed_at timestamptz DEFAULT now(),
  PRIMARY KEY (run_id, worker_id, segment_name));
CREATE TABLE IF NOT EXISTS agg_interval (
  run_id uuid, interval_start timestamptz, instrument text, shard_id int,
  sent bigint, acked bigint, traded bigint, errors bigint,
  ack_p50 bigint, ack_p90 bigint, ack_p95 bigint, ack_p99 bigint, ack_max bigint,
  trade_p50 bigint, trade_p95 bigint, trade_p99 bigint,
  PRIMARY KEY (run_id, interval_start, instrument, shard_id));
CREATE TABLE IF NOT EXISTS agg_run (
  run_id uuid, instrument text, sent bigint, acked bigint, traded bigint, errors bigint,
  ack_p50 bigint, ack_p95 bigint, ack_p99 bigint, trade_p95 bigint, trade_p99 bigint,
  PRIMARY KEY (run_id, instrument));
```

**Step 2: Write failing test**

```go
package store

import (
	"context"
	"os"
	"testing"
)

func newTestDB(t *testing.T) *DB {
	dsn := os.Getenv("TEST_PG_DSN")
	if dsn == "" { t.Skip("TEST_PG_DSN not set") }
	db, err := Open(context.Background(), dsn)
	if err != nil { t.Fatal(err) }
	if err := db.Migrate(context.Background()); err != nil { t.Fatal(err) }
	return db
}

func TestCreateAndGetTemplate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	tmpl := TemplateRecord{ID: "11111111-1111-1111-1111-111111111111", Name: "n", Protocol: "fix", Body: "35=D"}
	if err := db.CreateTemplate(ctx, tmpl); err != nil { t.Fatal(err) }
	got, err := db.GetTemplate(ctx, tmpl.ID)
	if err != nil { t.Fatal(err) }
	if got.Name != "n" { t.Fatalf("got %q", got.Name) }
}
```

**Step 3: Run to verify fail**

Run: `TEST_PG_DSN=postgres://localhost/test go test ./internal/store/ -v`
Expected: FAIL (undefined: DB)

**Step 4: Implement**

`internal/store/db.go`:
```go
package store

import (
	"context"
	"embed"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

type DB struct{ Pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*DB, error) {
	p, err := pgxpool.New(ctx, dsn)
	if err != nil { return nil, err }
	return &DB{Pool: p}, nil
}

func (db *DB) Migrate(ctx context.Context) error {
	entries, err := migrations.ReadDir("migrations")
	if err != nil { return err }
	for _, e := range entries {
		b, err := migrations.ReadFile("migrations/" + e.Name())
		if err != nil { return err }
		if _, err := db.Pool.Exec(ctx, string(b)); err != nil { return err }
	}
	return nil
}
```

`internal/store/templates.go`:
```go
package store

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type TemplateRecord struct {
	ID, Name, Protocol, Body string
}

func (db *DB) CreateTemplate(ctx context.Context, t TemplateRecord) error {
	_, err := db.Pool.Exec(ctx,
		`INSERT INTO templates(id,name,protocol,body) VALUES($1,$2,$3,$4)`,
		t.ID, t.Name, t.Protocol, t.Body)
	return err
}

func (db *DB) GetTemplate(ctx context.Context, id string) (TemplateRecord, error) {
	var t TemplateRecord
	err := db.Pool.QueryRow(ctx,
		`SELECT id,name,protocol,body FROM templates WHERE id=$1`, id).
		Scan(&t.ID, &t.Name, &t.Protocol, &t.Body)
	if err == pgx.ErrNoRows { return t, ErrNotFound }
	return t, err
}

var ErrNotFound = pgx.ErrNoRows
```

`internal/store/runs.go` and `aggregates.go`: implement `CreateRun`, `GetRun`, `UpdateRunState`, `InsertShards`, `ListShards`, `UpsertAggInterval` (use `COPY` in aggregates.go via `pgx.CopyFrom`). Follow the same TDD pattern (write a test asserting insert/get round-trip, then implement).

**Step 5: Run to verify pass**

Run: `TEST_PG_DSN=... go test ./internal/store/ -v` → PASS (or SKIP if no PG)

**Step 6: Commit**

```bash
git add -A && git commit -m "feat(store): pg schema and control-plane access"
```

---

### Task 3: Config loader

**Files:**
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Step 1: Failing test** — load from env with defaults (PORT, PG_DSN, CAPTURE_DIR, STORAGE_CLASS, WORKER_IMAGE, PARSER_IMAGE). Assert defaults and overrides.

**Step 2: Run fail** → **Step 3: Implement env-based `Load() (Config, error)`** → **Step 4: Run pass** → **Step 5: Commit** (`feat(config): env configuration`).

---

## Phase 1 — Message generation

### Task 4: Template tokenizer/parser

**Files:**
- Create: `internal/generate/template.go`
- Test: `internal/generate/template_test.go`

**Step 1: Failing test**

```go
func TestParseTemplate(t *testing.T) {
	body := "35=D\x0111={ClOrdID}\x0155={Symbol}\x0138={Qty}"
	toks, err := ParseTemplate(body)
	if err != nil { t.Fatal(err) }
	if len(toks) != 4 { t.Fatalf("got %d tokens", len(toks)) }
	if toks[1].Placeholder != "ClOrdID" { t.Fatalf("got %q", toks[1].Placeholder) }
}

func TestParseBinaryTemplate(t *testing.T) {
	// binary templates use "{name}" markers on a hex/format string; parser returns placeholders
	_, err := ParseTemplate("0102{OrderID}0A")
	if err != nil { t.Fatal(err) }
}
```

**Step 2: Run fail** → **Step 3: Implement** a parser producing `[]Token{Text string; Placeholder string}` splitting SOH-delimited FIX fields and detecting `{...}`. Support `Protocol` to decide hex vs text. → **Step 4: Run pass** → **Step 5: Commit** (`feat(generate): template parser`).

---

### Task 5: Deterministic variation rule engine

**Files:**
- Create: `internal/generate/rules.go`
- Test: `internal/generate/rules_test.go`

**Step 1: Failing test** — same `(seed, shard, index, field)` yields identical values; different index yields different `seq`; weighted choice respects weights over 10k samples within tolerance; normal within ±4σ; lookup reads catalog.

```go
func TestSeqDeterministic(t *testing.T) {
	r := Rule{Type: "seq", Params: map[string]any{"prefix": "ORD", "start": float64(1), "step": float64(1)}}
	v1 := ApplyRule(r, Context{Seed: 42, Shard: 1, Index: 10}, nil)
	v2 := ApplyRule(r, Context{Seed: 42, Shard: 1, Index: 10}, nil)
	if v1 != v2 { t.Fatalf("%v != %v", v1, v2) }
	if v1 != "ORD11" { t.Fatalf("got %v", v1) }
}

func TestWeightedDistribution(t *testing.T) {
	r := Rule{Type: "weighted", Params: map[string]any{"values": map[string]any{"A": 3.0, "B": 1.0}}}
	counts := map[string]int{}
	for i := 0; i < 10000; i++ {
		v := ApplyRule(r, Context{Seed: 1, Index: int64(i)}, nil)
		counts[v.(string)]++
	}
	if counts["A"] < 7000 || counts["A"] > 8000 { t.Fatalf("A=%d", counts["A"]) }
}
```

**Step 2: Run fail** → **Step 3: Implement** `ApplyRule(rule, ctx, catalog) any` using `math/rand.New(rand.NewSource(hash(seed,shard,index,field)))`. Implement `seq`, `int_range`, `decimal_range`, `normal`, `choice`, `weighted`, `lookup`, `timestamp`. → **Step 4: Run pass** → **Step 5: Commit** (`feat(generate): deterministic variation rules`).

---

### Task 6: Renderer + mix selection

**Files:**
- Create: `internal/generate/render.go`, `internal/generate/mix.go`
- Test: `internal/generate/render_test.go`

**Step 1: Failing test** — `Render(template, rules, ctx, catalog)` substitutes all placeholders producing a final message; unmatched placeholder is an error; `SelectTemplate(mix, ctx)` deterministic by index.

```go
func TestRenderFixesAllPlaceholders(t *testing.T) {
	tmpl := Template{Body: "35=D\x0111={ClOrdID}\x0155={Symbol}"}
	rules := map[string]Rule{
		"ClOrdID": {Type: "seq", Params: map[string]any{"prefix": "O", "start": 1.0, "step": 1.0}},
		"Symbol":  {Type: "choice", Params: map[string]any{"values": []any{"ALI", "CUP"}}},
	}
	msg, err := Render(tmpl, rules, Context{Seed: 7, Index: 1}, nil)
	if err != nil { t.Fatal(err) }
	if strings.Contains(msg, "{") { t.Fatalf("unreplaced: %s", msg) }
}
```

**Step 2: Run fail** → **Step 3: Implement** → **Step 4: Run pass** → **Step 5: Commit** (`feat(generate): renderer and mix selection`).

---

### Task 7: Encoder adapter + dry-run validation

**Files:**
- Create: `internal/adapter/fix.go`, `internal/adapter/lme.go`
- Test: `internal/adapter/adapter_test.go`

**Step 1: Failing test** — `Validate(protocol, message)` returns error on missing mandatory tags / bad binary frame length. (Wire to the existing in-house encoder/parser; stub interface first, then delegate.)

**Step 2-5:** TDD implement `Validate` and `Encode` wrappers delegating to the existing packages (`import` the in-house module; if unavailable at task time, implement behind an interface and add a TODO integration note). Commit (`feat(adapter): encoder validation wrappers`).

---

### Task 8: Template/rule/mix REST CRUD + validation endpoint

**Files:**
- Create: `internal/api/router.go`, `internal/api/handlers_templates.go`
- Test: `internal/api/handlers_templates_test.go` (httptest)

**Step 1: Failing test** — `POST /api/v1/templates` creates; `GET /api/v1/templates/{id}` returns it; `POST /api/v1/templates/{id}/validate` returns 200/422 by dry-run render.

**Step 2: Run fail** → **Step 3: Implement** handlers + router (Go 1.22 `ServeMux` with method patterns) + wire `cmd/api/main.go`. → **Step 4: Run pass** → **Step 5: Commit** (`feat(api): template CRUD and validation`).

---

### Task 9: Web UI — template & mix editor (basic)

**Files:**
- Create: `web/index.html`, `web/app.js`, `web/styles.css`, `internal/api/static.go` (embed.FS)
- Test: manual + `internal/api/static_test.go` asserts `GET /` returns 200 and content-type html.

Implement minimal SPA: list/create templates, rule editor (JSON form), mix builder (weighted list), "Validate" button. Commit (`feat(ui): template and mix editor`).

---

## Phase 2 — Load execution & orchestration

### Task 10: Shard planner

**Files:**
- Create: `internal/worker/shard.go`
- Test: `internal/worker/shard_test.go`

**Step 1: Failing test** — `PlanShards(total, workers, rate, seed)` partitions indices with no gaps/overlap and distributes rate proportionally.

```go
func TestPlanShardsContiguous(t *testing.T) {
	shards := PlanShards(1000, 3, 100, 42)
	var sum int64
	for _, s := range shards { sum += s.Count }
	if sum != 1000 { t.Fatalf("sum=%d", sum) }
	// contiguous
	for i := 1; i < len(shards); i++ {
		if shards[i].StartIndex != shards[i-1].EndIndex() { t.Fatal("gap/overlap") }
	}
}
```

**Step 2-5:** TDD implement, commit (`feat(worker): shard planner`).

---

### Task 11: Rate scheduler

**Files:**
- Create: `internal/worker/scheduler.go`
- Test: `internal/worker/scheduler_test.go`

**Step 1: Failing test** — with a fake clock, a 100/s rate emits ~100 over 1s (±5%); supports ramp profile; stops on context cancel.

**Step 2-5:** TDD implement token-bucket scheduler with injectable clock. Commit (`feat(worker): rate scheduler`).

---

### Task 12: Worker driver + existing-session adapter

**Files:**
- Create: `internal/worker/driver.go`, modify `cmd/worker/main.go`
- Test: `internal/worker/driver_test.go` (fake session)

**Step 1: Failing test** — driver loads shard spec, renders messages for `[start,end)` via mix+rules, sends through a `Session` interface, records send counts, respects scheduler, reconnects on `ErrDisconnected` with backoff, posts failure to `run_events`.

**Step 2-5:** Define `Session` interface (`Send(msg string) error`, `Recv() ...`, `Reconnect(ctx) error`), implement driver loop; wire real session to existing FIX/binary client. Commit (`feat(worker): driver loop with reconnect`).

---

### Task 13: tcpdump sidecar config + drop-stat parser

**Files:**
- Create: `internal/capture/tcpdump.go`, `internal/capture/drops.go`
- Test: `internal/capture/drops_test.go`

**Step 1: Failing test** — `ParseDrops("... 1234 packets dropped by kernel")` → 1234; `BuildArgs(endpoints, dir, rotateMB)` produces expected tcpdump argv with `-B`, `-G/-C`, BPF filter on endpoints.

**Step 2-5:** TDD implement; sidecar entrypoint script in `deploy/k8s` (added in Task 16). Commit (`feat(capture): tcpdump config and drop stats`).

---

### Task 14: Coordinator state machine + k8s Job orchestration

**Files:**
- Create: `internal/coordinator/state.go`, `internal/coordinator/k8s.go`, `internal/coordinator/coordinator.go`
- Test: `internal/coordinator/state_test.go` (state transitions); `k8s_test.go` uses `fake` clientset.

**Step 1: Failing test** — valid transitions (`PENDING→RUNNING→PARSING→FINALIZING→COMPLETED`); invalid transition errors; coordinator creates a Job with `parallelism=workerCount`, mounts PVC, injects shard spec env/ConfigMap, and marks run RUNNING.

**Step 2-5:** TDD implement with `k8s.io/client-go` (use `k8s.io/client-go/kubernetes/fake` for tests). Commit (`feat(coordinator): state machine and job creation`).

---

### Task 15: Run API (create/start/stop/status)

**Files:**
- Create: `internal/api/handlers_runs.go`; modify `internal/api/router.go`
- Test: `internal/api/handlers_runs_test.go`

**Step 1: Failing test** — `POST /api/v1/runs` persists run, plans shards, invokes coordinator (fake), returns 201 with id; `GET /api/v1/runs/{id}/status` returns state + shard progress; `POST .../stop` transitions to STOPPED.

**Step 2-5:** TDD implement. Commit (`feat(api): run lifecycle endpoints`).

---

### Task 16: Kubernetes manifests

**Files:**
- Create: `deploy/k8s/namespace.yaml`, `rbac.yaml`, `api.yaml`, `pvc.yaml`, `worker-job.tmpl.yaml`, `parse-job.tmpl.yaml`; `deploy/k8s/sidecar-capture.sh`
- Test: `kubectl apply --dry-run=client -f deploy/k8s/` succeeds in CI.

Include: ServiceAccount/Role/RoleBinding for Job creation; API Deployment (env PG_DSN, image); RWX PVC (storageClass param); worker Job template (driver container + tcpdump sidecar with `CAP_NET_RAW`, `/captures` volume); parse Job template (mounts PVC, runs `cmd/parser`). Commit (`feat(deploy): k8s manifests`).

---

## Phase 3 — Parsing & ingest

### Task 17: Segment discovery + idempotent consumption

**Files:**
- Create: `internal/parse/segments.go`
- Test: `internal/parse/segments_test.go`

**Step 1: Failing test** — only *closed* segments (not the actively-written one) are returned; `MarkParsed` prevents re-listing; restart re-parses nothing already in `parsed_segments`.

**Step 2-5:** TDD implement (scan dir, detect closed files by naming/rotation convention, consult store). Commit (`feat(parse): idempotent segment discovery`).

---

### Task 18: FIX correlation with golden fixtures

**Files:**
- Create: `internal/parse/correlate.go`; `testdata/pcap/fix_simple.pcap` (generated by a helper in `internal/parse/fixtures_test.go`)
- Test: `internal/parse/correlate_test.go`

**Step 1: Failing test** — given a pcap with outbound `NewOrderSingle(ClOrdID=O1)` at T0, inbound `ExecutionReport(11=O1,39=0)` at T0+5ms, inbound trade `(11=O1,150=F)` at T0+12ms → records with `ackDelta=5ms`, `tradeDelta=12ms`; orphan order (no ack) → `ack=nil, class=no_response`.

**Step 2-5:** TDD implement using `pcapgo` to read packets, existing FIX parser to decode, `ClOrdID`/`OrderID` join, monotonic packet timestamps. Commit (`feat(parse): FIX correlation`).

---

### Task 19: Binary correlation with golden fixtures

**Files:** Create `testdata/pcap/lme_simple.pcap`, extend `internal/parse/correlate.go`; Test `correlate_lme_test.go`.

Same TDD loop mapping binary outbound order id → binary/FIX ack/trade via existing decoder. Commit (`feat(parse): LME binary correlation`).

---

### Task 20: Parquet writer (partitioned)

**Files:**
- Create: `internal/parse/parquet.go`
- Test: `internal/parse/parquet_test.go` (write then read back with duckdb)

**Step 1: Failing test** — write `[]OrderRecord` to `.../run=…/shard=…/part.parquet`; read back via DuckDB and assert row count + a known turnaround value.

**Step 2-5:** TDD implement with `parquet-go`/Arrow writer. Commit (`feat(parse): partitioned parquet output`).

---

### Task 21: HDR histogram aggregation → agg_interval

**Files:**
- Create: `internal/parse/histo.go`; modify `internal/store/aggregates.go`
- Test: `internal/parse/histo_test.go`

**Step 1: Failing test** — feed known deltas, assert p50/p95/p99 within tolerance; bucket by 1-min interval + instrument + shard.

**Step 2-5:** TDD implement with `hdrhistogram-go`; bulk `COPY` into `agg_interval`. Commit (`feat(parse): histogram aggregation`).

---

### Task 22: Parse wave worker main

**Files:**
- Create: `cmd/parser/main.go`; modify coordinator to run parse Job during RUNNING.
- Test: `internal/parse/wave_test.go` (end-to-end: seed a capture dir with fixtures → run wave loop → assert parquet + agg rows + pcap deleted).

**Step 1: Failing test** — wave loop consumes closed segments, writes outputs, deletes pcap, records `parsed_segments`, exits when run reaches `PARSING`/`FINALIZING` and no segments remain.

**Step 2-5:** TDD implement; coordinator transitions `RUNNING→PARSING` after worker Job completes, runs finalize. Commit (`feat(parse): wave worker and finalization`).

---

## Phase 4 — Results & UI

### Task 23: Metrics API over agg_interval

**Files:** Create `internal/api/handlers_metrics.go`; Test `handlers_metrics_test.go`.

`GET /api/v1/runs/{id}/metrics?interval=1m&instrument=ALI` returns timeseries of counts + percentiles from PG. TDD. Commit (`feat(api): metrics endpoint`).

---

### Task 24: DuckDB drill-down API over Parquet

**Files:** Create `internal/api/duck.go`, extend handlers; Test `duck_test.go` with fixture parquet.

`GET /api/v1/runs/{id}/orders?min_turnaround=…&instrument=…&limit=…` runs a DuckDB query over the run's Parquet files. TDD. Commit (`feat(api): order drill-down via duckdb`).

---

### Task 25: Live run dashboard + results UI

**Files:** Modify `web/app.js`, `web/index.html`, add chart library (vendored, no CDN). Test: static test + manual on kind.

Implement: run list, live status polling (`/status`), throughput/latency charts (`/metrics`), instrument breakdown, drill-down table (`/orders`). Commit (`feat(ui): dashboard and results`).

---

### Task 26: Retention/cleanup job

**Files:** Create `internal/coordinator/cleanup.go`; Test `cleanup_test.go`.

Delete pcap after successful parse (already done in wave); apply Parquet/aggregate retention policy (configurable days) via a cron-like goroutine/Job. TDD. Commit (`feat: retention and cleanup`).

---

## Phase 5 — Hardening & scale

### Task 27: Mock FIX gateway + kind integration

**Files:** Create `deploy/kind/kind.yaml`, `deploy/kind/mock-gateway/main.go`; Test `test/integration_test.go` (build tag `integration`).

Mock gateway accepts logon/orders, replies ack after fixed delay, optional trade after another delay. Integration test: deploy API+PG+gateway on kind, run 1k messages, assert p95 matches injected delay (±10%). Commit (`test: kind integration with mock gateway`).

---

### Task 28: Capture-correctness load test + tuning guide

**Files:** Create `docs/capture-tuning.md`, `test/capture_load_test.go` (tag `load`).

Send at target rate, assert tcpdump kernel drop == 0; document `-B`, snaplen, worker-count trade-offs; record baseline numbers. Commit (`docs: capture tuning and load verification`).

---

### Task 29: Reconnect/backoff hardening + event surfacing

**Files:** Modify `internal/worker/driver.go`; extend UI run events panel.

Add exponential backoff + jitter, max-retry, surge handling; surface `run_events` and `capture_incomplete` flag in UI. TDD driver tests. Commit (`feat: resilience and event surfacing`).

---

### Task 30: Docs + scale procedure (300M → 1B)

**Files:** Create `README.md`, `docs/operator-runbook.md`, `docs/scale-test-plan.md`.

Document build/deploy, template authoring, launching runs, interpreting results, RWX prerequisite, storage sizing, and a staged scale procedure (1M → 10M → 300M → 1B) with acceptance criteria (drop-free capture, finalize success, p99 within SLA). Commit (`docs: runbook and scale plan`).

---

## Acceptance criteria (definition of done)

1. `go test ./... -race` passes; integration + load suites pass in CI on kind.
2. A run of 1k messages against the mock gateway yields p95 turnaround within ±10% of injected delay.
3. A capture-correctness run at target rate shows zero kernel drops.
4. A 300M-message staged run finalizes with complete parquet + aggregates, pcap cleaned up.
5. UI can create a template/mix, launch a run, show live progress, and drill into slowest orders.
6. Design invariants hold: turnaround uses single-pod clock; PG holds only control + aggregates; raw pcap deleted post-parse.

---

## Notes / integration points

- **Existing FIX/LME packages:** `internal/adapter/*` wrap the in-house encoder/decoder; if the module path differs, set it in `go.mod` (`replace`) and delegate. Keep an interface so tests use fakes.
- **Existing Go service:** `internal/worker/driver.go` reuses its session client via the `Session` interface; avoid forking protocol logic.
- **Wave parsing** is required (not post-run only) to bound PVC usage (~1 TB raw at 1B messages).
- **RWX StorageClass** is a hard prerequisite; validate in Task 0/deploy.
- Determinism: all generation keyed by `(seed, shard, index)` for reproducibility.