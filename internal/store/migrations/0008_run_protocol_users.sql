ALTER TABLE runs ADD COLUMN IF NOT EXISTS fix_workers int NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN IF NOT EXISTS bin_workers int NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN IF NOT EXISTS fix_rate_per_worker numeric NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN IF NOT EXISTS bin_rate_per_worker numeric NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS run_users (
  run_id uuid NOT NULL,
  user_id uuid NOT NULL,
  protocol text NOT NULL,
  PRIMARY KEY (run_id, user_id)
);