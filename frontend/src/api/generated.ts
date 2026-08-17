// Named aliases over the raw OpenAPI output in schema.ts.
import type { components } from "./schema";

export type JobStatus = components["schemas"]["JobStatus"];
export type PlanMode = components["schemas"]["PlanMode"];
export type CreateJobRequest = components["schemas"]["CreateJobRequest"];
export type CreateJobResponse = components["schemas"]["CreateJobResponse"];
export type EssentialItem = components["schemas"]["EssentialItem"];
export type TopicPlan = components["schemas"]["TopicPlan"];
export type Product = components["schemas"]["Product"];
export type WishlistItem = components["schemas"]["WishlistItem"];
export type JobProgress = components["schemas"]["JobProgress"];
export type JobSnapshot = components["schemas"]["JobSnapshot"];
export type ProviderStatusEntry = components["schemas"]["ProviderStatusEntry"];
export type ProviderStatus = components["schemas"]["ProviderStatus"];
export type APIError = components["schemas"]["APIError"];

export interface JobEvent { version: 1; job_id: string; sequence: number; type: string; timestamp: string; payload: unknown; }
