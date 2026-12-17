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

export interface MixItem {
  template_id: string;
  weight: number;
}

export interface Mix {
  id: string;
  name: string;
  items: MixItem[];
}

export interface Run {
  id: string;
  name: string;
  state: string;
  target_rate: number;
  duration_sec: number;
  worker_count: number;
  endpoints: string[];
  seed: number;
  mix_id?: string;
}

export interface PlanShard {
  id: number;
  start_index: number;
  count: number;
  rate: number;
  seed: number;
}

export interface Plan {
  total: number;
  worker_count: number;
  shards: PlanShard[];
  avg_message_bytes: number;
  est_payload_bytes: number;
  est_pcap_bytes: number;
}

export interface StatusShard {
  id: number;
  start_index: number;
  count: number;
  rate: number;
  state: string;
}

export interface RunStatus {
  id: string;
  state: string;
  total_messages: number;
  shards: StatusShard[];
}

export interface RunEvent {
  id: string;
  ts: string;
  level: string;
  message: string;
  shard_id?: number;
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

export interface MixInput {
  name: string;
  items: MixItem[];
}

export interface PlanRequest {
  target_rate: number;
  duration_sec: number;
  worker_count: number;
  seed: number;
  mix_id?: string;
}

export interface CreateRunInput {
  name: string;
  target_rate: number;
  duration_sec: number;
  worker_count: number;
  endpoints: string[];
  seed: number;
  mix_id?: string;
}

export interface CreateRunResult {
  run: Run;
  job?: string;
}