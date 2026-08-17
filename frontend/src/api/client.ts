import type { CreateJobRequest, CreateJobResponse, JobSnapshot, ProviderStatus, TopicPlan } from "./generated";

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, {
    ...init,
    headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => ({ message: response.statusText })) as { message?: string };
    throw new Error(body.message || `Request failed with HTTP ${response.status}`);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export const api = {
  createJob: (body: CreateJobRequest) => request<CreateJobResponse>("/api/v1/jobs", { method: "POST", body: JSON.stringify(body) }),
  getJob: (id: string) => request<JobSnapshot>(`/api/v1/jobs/${id}`),
  submitPlan: (id: string, plans: TopicPlan[]) => request<JobSnapshot>(`/api/v1/jobs/${id}/plan`, { method: "PUT", body: JSON.stringify({ plans }) }),
  cancelJob: (id: string) => request<void>(`/api/v1/jobs/${id}`, { method: "DELETE" }),
  providers: () => request<ProviderStatus>("/api/v1/providers/status"),
};

export function websocketURL(path: string): string {
  const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return `${protocol}//${window.location.host}${path}`;
}

