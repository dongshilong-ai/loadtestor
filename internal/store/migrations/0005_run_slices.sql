ALTER TABLE runs ADD COLUMN IF NOT EXISTS username text NOT NULL DEFAULT 'loadtest';
CREATE TABLE IF NOT EXISTS run_slices (
  id bigserial PRIMARY KEY,
  run_id uuid NOT NULL,
  plan_id uuid,
  username text NOT NULL DEFAULT 'loadtest',
  endpoint text NOT NULL,
  message_start bigint NOT NULL,
  message_count bigint NOT NULL,
  rate numeric NOT NULL,
  status text NOT NULL DEFAULT 'PENDING',
  claimed_by text,
  claimed_at timestamptz,
  completed_at timestamptz,
  attempts int NOT NULL DEFAULT 0,
  created_at timestamptz DEFAULT now()
);
CREATE INDEX IF NOT EXISTS run_slices_run_status_idx ON run_slices(run_id, status, id);