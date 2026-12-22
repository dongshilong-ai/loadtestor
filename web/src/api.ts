import type {
  CreateRunInput,
  CreateRunResult,
  EstimateExecutionInput,
  ExecutionEstimate,
  ImportResult,
  Plan,
  PlanInput,
  Rule,
  RuleInput,
  Run,
  TestAllUsersResult,
  UserTestResult,
  WorkerUser,
  WorkerUserInput,
  RunDetail,
  RunEvent,
  RunStatus,
  PreviewResponse,
  Template,
  TemplateInput,
  ValidationResult,
} from "./types";

export class ApiError extends Error {
  status?: number;

  constructor(message: string, status?: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const init: RequestInit = { method, headers: {} };
  if (body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }

  const res = await fetch(path, init);
  const text = await res.text();

  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`;
    if (data && typeof data === "object" && "error" in data) {
      const err = (data as { error?: unknown }).error;
      if (typeof err === "string" && err) message = err;
    }
    throw new ApiError(message, res.status);
  }

  return data as T;
}

async function requestText<T>(method: string, path: string, body: string): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: { "Content-Type": "text/csv" },
    body,
  });
  const text = await res.text();

  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) {
    let message = `${res.status} ${res.statusText}`;
    if (data && typeof data === "object" && "error" in data) {
      const err = (data as { error?: unknown }).error;
      if (typeof err === "string" && err) message = err;
    }
    throw new ApiError(message, res.status);
  }

  return data as T;
}

export const api = {
  listTemplates: () => request<Template[]>("GET", "/api/v1/templates"),
  createTemplate: (input: TemplateInput) =>
    request<Template>("POST", "/api/v1/templates", input),
  updateTemplate: (id: string, input: TemplateInput) =>
    request<Template>("PUT", `/api/v1/templates/${id}`, input),
  deleteTemplate: (id: string) => request<void>("DELETE", `/api/v1/templates/${id}`),
  validateTemplate: (id: string) =>
    request<ValidationResult>("POST", `/api/v1/templates/${id}/validate`),

  listRules: (templateId: string) =>
    request<Rule[]>("GET", `/api/v1/templates/${templateId}/rules`),
  createRule: (input: RuleInput) => request<Rule>("POST", "/api/v1/rules", input),
  updateRule: (id: string, input: RuleInput) =>
    request<Rule>("PUT", `/api/v1/rules/${id}`, input),
  deleteRule: (id: string) => request<void>("DELETE", `/api/v1/rules/${id}`),

  listPlans: () => request<Plan[]>("GET", "/api/v1/plans"),
  createPlan: (input: PlanInput) => request<Plan>("POST", "/api/v1/plans", input),
  updatePlan: (id: string, input: PlanInput) =>
    request<Plan>("PUT", `/api/v1/plans/${id}`, input),
  deletePlan: (id: string) => request<void>("DELETE", `/api/v1/plans/${id}`),
  listPlanRuns: (id: string) => request<Run[]>("GET", `/api/v1/plans/${id}/runs`),
  previewPlan: (id: string, input: { count?: number; start_index?: number; seed?: number }) =>
    request<PreviewResponse>("POST", `/api/v1/plans/${id}/preview`, input),

  listRuns: () => request<Run[]>("GET", "/api/v1/runs"),
  createRun: (input: CreateRunInput) =>
    request<CreateRunResult>("POST", "/api/v1/runs", input),
  estimateExecution: (input: EstimateExecutionInput) =>
    request<ExecutionEstimate>("POST", "/api/v1/runs/plan", input),
  getRun: (id: string) => request<RunDetail>("GET", `/api/v1/runs/${id}`),
  getRunStatus: (id: string) =>
    request<RunStatus>("GET", `/api/v1/runs/${id}/status`),
  stopRun: (id: string) => request<Run>("POST", `/api/v1/runs/${id}/stop`),
  listEvents: (id: string, limit = 50) =>
    request<RunEvent[]>("GET", `/api/v1/runs/${id}/events?limit=${limit}`),

  listUsers: () => request<WorkerUser[]>("GET", "/api/v1/worker-users"),
  createUser: (input: WorkerUserInput) =>
    request<WorkerUser>("POST", "/api/v1/worker-users", input),
  updateUser: (id: string, input: WorkerUserInput) =>
    request<WorkerUser>("PUT", `/api/v1/worker-users/${id}`, input),
  deleteUser: (id: string) => request<void>("DELETE", `/api/v1/worker-users/${id}`),
  testUser: (id: string) =>
    request<UserTestResult>("POST", `/api/v1/worker-users/${id}/test`),
  testAllUsers: () =>
    request<TestAllUsersResult>("POST", "/api/v1/worker-users/test-all"),
  importUsers: (csv: string) =>
    requestText<ImportResult>("POST", "/api/v1/worker-users/import", csv),
};