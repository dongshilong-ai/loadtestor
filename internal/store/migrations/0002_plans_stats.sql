ALTER TABLE mixes ADD COLUMN IF NOT EXISTS rate_per_worker numeric NOT NULL DEFAULT 500;
ALTER TABLE runs ADD COLUMN IF NOT EXISTS target_messages bigint NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS run_stats (
  run_id uuid PRIMARY KEY,
  messages bigint NOT NULL DEFAULT 0,
  mean_ms double precision, min_ms double precision, max_ms double precision,
  p50_ms double precision, p80_ms double precision, p90_ms double precision, p99_ms double precision,
  updated_at timestamptz DEFAULT now()
);