import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { JobSnapshot } from "../api/generated";
import { useJob } from "./useJob";

class ControlledWebSocket {
  static instances: ControlledWebSocket[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  closed = false;
  constructor(public url: string) { ControlledWebSocket.instances.push(this); }
  close() { this.closed = true; }
  message(sequence: number, snapshot: JobSnapshot) {
    this.onmessage?.({ data: JSON.stringify({ version: 1, job_id: snapshot.id, sequence, type: "job.snapshot", timestamp: new Date().toISOString(), payload: snapshot }) });
  }
  disconnect() { this.onclose?.(); }
  fail() { this.onerror?.(); }
}

const baseSnapshot: JobSnapshot = {
  id: "job-1", status: "planning", topics: ["camping"], plan_mode: "review",
  progress: { total: 0, completed: 0, failed: 0 }, plans: [], results: [], errors: [],
  created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
};

afterEach(() => { vi.restoreAllMocks(); ControlledWebSocket.instances = []; });

describe("useJob", () => {
  it("ignores stale events and reconnects with a fresh snapshot", async () => {
    vi.stubGlobal("WebSocket", ControlledWebSocket);
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(baseSnapshot), { status: 200 })));
    const { result, unmount } = renderHook(() => useJob("job-1", "/ws/v1/jobs/job-1"));
    const first = ControlledWebSocket.instances[0];
    await waitFor(() => expect(result.current.snapshot?.status).toBe("planning"));
    act(() => first.message(2, { ...baseSnapshot, status: "searching" }));
    expect(result.current.snapshot?.status).toBe("searching");
    act(() => first.message(1, { ...baseSnapshot, status: "cancelled" }));
    expect(result.current.snapshot?.status).toBe("searching");

    act(() => first.disconnect());
    expect(result.current.connection).toBe("retrying");
    expect(result.current.syncError).toMatch(/connection closed/i);
    await waitFor(() => expect(ControlledWebSocket.instances).toHaveLength(2), { timeout: 1500 });
    const second = ControlledWebSocket.instances[1];
    act(() => second.message(0, { ...baseSnapshot, status: "completed" }));
    expect(result.current.snapshot?.status).toBe("completed");
    unmount();
    expect(second.closed).toBe(true);
  });
});
