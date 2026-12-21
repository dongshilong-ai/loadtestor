export interface Template {
  id: string;
  name: string;
  protocol: string;
  body: string;
}

export interface Rule {
  id: string;
  template_id: string;
  field: string;
  type: string;
  params: Record<string, unknown>;
}

export interface PlanItem {
  template_id: string;
  weight: number;
}

export interface Plan {
  id: string;
  name: string;
  items: PlanItem[];
}

export interface ProtocolEstimate {
  protocol: string;
  messages: number;
  avg_message_bytes: number;
  est_payload_bytes: number;
  est_pcap_bytes: number;
}

export interface ExecutionEstimate {
  total: number;
  worker_count: number;
  shards: Array<{
    id: number;
    start_index: number;
    count: number;
    rate: number;
    seed: number;
  }>;
  avg_message_bytes: number;
  est_payload_bytes: number;
  est_pcap_bytes: number;
  by_protocol: Record<string, ProtocolEstimate>;
}

export interface Run {
  id: string;
  name: string;
  mix_id: string;
  plan_name: string;
  protocol?: string;
  state: string;
  target_messages: number;
  target_rate: number;
  rate_per_worker: number;
  duration_sec: number;
  worker_count: number;
  fix_workers: number;
  bin_workers: number;
  fix_rate_per_worker: number;
  bin_rate_per_worker: number;
  endpoints: string[];
  seed: number;
  started_at: string | null;
  finished_at: string | null;
}

export interface RunStats {
  run_id: string;
  protocol?: string;
  messages: number;
  mean_ms: number;
  min_ms: number;
  max_ms: number;
  p50_ms: number;
  p80_ms: number;
  p90_ms: number;
  p99_ms: number;
}

export interface Shard {
  id: number;
  start_index: number;
  count: number;
  rate: number;
  protocol?: string;
  state: string;
}

export interface RunDetail {
  run: Run;
  shards: Shard[];
  stats: RunStats | null;
  stats_by_protocol?: Record<string, RunStats | null>;
}

export interface RunStatus {
  id: string;
  state: string;
  plan_name: string;
  target_messages: number;
  total_messages: number;
  shards: Shard[];
}

export interface RunEvent {
  id: number;
  run_id: string;
  shard_id: number;
  ts: string;
  level: string;
  message: string;
}

export interface ValidationResult {
  valid?: boolean;
  sample?: string;
  error?: string;
}

export interface TemplateInput {
  name: string;
  protocol: string;
  body: string;
}

export interface RuleInput {
  template_id: string;
  field: string;
  type: string;
  params: Record<string, unknown>;
}

export interface PlanInput {
  name: string;
  items: PlanItem[];
}

export interface CreateRunInput {
  name: string;
  plan_id: string;
  protocol: string;
  target_messages: number;
  worker_count: number;
  rate_per_worker: number;
  fix_workers: number;
  bin_workers: number;
  fix_rate_per_worker: number;
  bin_rate_per_worker: number;
  fix_user_ids: string[];
  bin_user_ids: string[];
  endpoints: string[];
  seed: number;
}

export interface EstimateExecutionInput {
  target_messages?: number;
  target_rate?: number;
  duration_sec?: number;
  worker_count: number;
  seed: number;
  mix_id: string;
  protocol: string;
}

export interface WorkerUser {
  id: string;
  name: string;
  endpoint: string;
  protocol: string;
  enabled: boolean;
  status: string;
  in_use_by: string;
  lease_expires_at?: string | null;
  has_password: boolean;
  sender_comp_id: string;
  target_comp_id: string;
}

export interface WorkerUserInput {
  name: string;
  endpoint: string;
  protocol: string;
  password?: string;
  sender_comp_id?: string;
  target_comp_id?: string;
  enabled?: boolean;
}

export interface UserTestStep {
  name: string;
  status: string;
  detail: string;
}

export interface UserTestResult {
  ok: boolean;
  steps: UserTestStep[];
}

export interface UserTestRow extends UserTestResult {
  user_id: string;
  name: string;
  protocol: string;
}

export interface TestAllUsersResult {
  total: number;
  passed: number;
  failed: number;
  results: UserTestRow[];
}

export interface ImportRowError {
  row: number;
  error: string;
}

export interface ImportResult {
  imported: number;
  failed: number;
  errors: ImportRowError[];
}

export interface CreateRunResult {
  run: Run;
  job?: string;
}

export interface PreviewMessage {
  index: number;
  template_id: string;
  template_name: string;
  clord_id: string;
  orig_clord_id: string;
  raw: string;
}

export interface PreviewResponse {
  plan_id: string;
  seed: number;
  start_index: number;
  messages: PreviewMessage[];
}