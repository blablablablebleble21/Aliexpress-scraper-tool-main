import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import App from "./App";

class FakeWebSocket {
  static instances: FakeWebSocket[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  constructor(public url: string) { FakeWebSocket.instances.push(this); queueMicrotask(() => this.onopen?.()); }
  close() {}
}

class FailedWebSocket {
  onopen: (() => void) | null = null;
  onmessage: ((event: { data: string }) => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  constructor() { queueMicrotask(() => { this.onerror?.(); this.onclose?.(); }); }
  close() {}
}

afterEach(() => { vi.restoreAllMocks(); localStorage.clear(); FakeWebSocket.instances = []; });

describe("App", () => {
  it("toggles review mode and submits it", async () => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/providers/status")) return new Response(JSON.stringify({ planner: { ready: true }, aliexpress: { ready: true } }), { status: 200 });
      if (url.endsWith("/jobs") && init?.method === "POST") return new Response(JSON.stringify({ job_id: "job-1", status: "queued", websocket_url: "/ws/v1/jobs/job-1" }), { status: 202 });
      return new Response(JSON.stringify({ id: "job-1", status: "planning", topics: ["camping"], plan_mode: "review", progress: { total: 0, completed: 0, failed: 0 }, plans: [], results: [], errors: [], created_at: new Date().toISOString(), updated_at: new Date().toISOString() }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: /auto-run plan/i }));
    expect(screen.getByRole("button", { name: /review plan first/i })).toHaveAttribute("aria-pressed", "true");
    fireEvent.change(screen.getByLabelText(/topics or products/i), { target: { value: "camping" } });
    fireEvent.click(screen.getByRole("button", { name: /build wishlist/i }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/api/v1/jobs", expect.objectContaining({ body: expect.stringContaining('"plan_mode":"review"') })));
    await waitFor(() => expect(screen.getByText("planning")).toBeInTheDocument());
  });

  it("cancels an active job", async () => {
    vi.stubGlobal("WebSocket", FakeWebSocket);
    const now = new Date().toISOString();
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/providers/status")) return new Response(JSON.stringify({ planner: { ready: true }, aliexpress: { ready: true } }), { status: 200 });
      if (url.endsWith("/jobs") && init?.method === "POST") return new Response(JSON.stringify({ job_id: "job-2", status: "queued", websocket_url: "/ws/v1/jobs/job-2" }), { status: 202 });
      if (url.endsWith("/jobs/job-2") && init?.method === "DELETE") return new Response(null, { status: 204 });
      return new Response(JSON.stringify({ id: "job-2", status: "searching", topics: ["camping"], plan_mode: "auto", progress: { total: 2, completed: 1, failed: 0 }, plans: [], results: [], errors: [], created_at: now, updated_at: now }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: /build wishlist/i }));
    fireEvent.click(await screen.findByRole("button", { name: /cancel/i }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/api/v1/jobs/job-2", expect.objectContaining({ method: "DELETE" })));
  });

  it("shows the reason and loads the job over HTTP when live updates fail", async () => {
    vi.stubGlobal("WebSocket", FailedWebSocket);
    const now = new Date().toISOString();
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith("/providers/status")) return new Response(JSON.stringify({ planner: { ready: false }, aliexpress: { ready: true } }), { status: 200 });
      if (url.endsWith("/jobs") && init?.method === "POST") return new Response(JSON.stringify({ job_id: "job-3", status: "queued", websocket_url: "/ws/v1/jobs/job-3" }), { status: 202 });
      return new Response(JSON.stringify({ id: "job-3", status: "awaiting_input", topics: ["camping"], plan_mode: "auto", progress: { total: 0, completed: 0, failed: 0 }, plans: [], results: [], errors: ["POLLINATIONS_API_KEY is not configured."], created_at: now, updated_at: now }), { status: 200 });
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<App />);
    fireEvent.click(screen.getByRole("button", { name: /build wishlist/i }));
    expect(await screen.findByRole("heading", { name: /enter essential items/i })).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(/live-update connection closed/i);
    expect(screen.getByText(/POLLINATIONS_API_KEY is not configured/i)).toBeInTheDocument();
  });
});
