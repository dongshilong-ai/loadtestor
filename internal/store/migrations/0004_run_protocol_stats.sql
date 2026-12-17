CREATE TABLE IF NOT EXISTS run_protocol_stats (
  run_id uuid NOT NULL,
  protocol text NOT NULL,
  messages bigint NOT NULL DEFAULT 0,
  mean_ms double precision, min_ms double precision, max_ms double precision,
  p50_ms double precision, p80_ms double precision, p90_ms double precision, p99_ms double precision,
  updated_at timestamptz DEFAULT now(),
  PRIMARY KEY (run_id, protocol)
);