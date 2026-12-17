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