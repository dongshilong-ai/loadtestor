CREATE TABLE IF NOT EXISTS worker_users (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  endpoint text NOT NULL,             -- host:port
  protocol text NOT NULL,             -- 'fix' | 'bin'
  password text NOT NULL,
  sender_comp_id text,
  target_comp_id text,
  enabled boolean NOT NULL DEFAULT true,
  status text NOT NULL DEFAULT 'AVAILABLE',   -- AVAILABLE | IN_USE
  in_use_by text,
  lease_expires_at timestamptz,
  created_at timestamptz DEFAULT now(),
  updated_at timestamptz DEFAULT now()
);
CREATE INDEX IF NOT EXISTS worker_users_proto_status_idx ON worker_users(protocol, status);
ALTER TABLE runs ADD COLUMN IF NOT EXISTS protocol text NOT NULL DEFAULT 'fix';
ALTER TABLE run_slices ADD COLUMN IF NOT EXISTS protocol text NOT NULL DEFAULT 'fix';