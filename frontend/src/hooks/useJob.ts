import { useCallback, useEffect, useRef, useState } from "react";
import { api, websocketURL } from "../api/client";
import type { JobEvent, JobSnapshot } from "../api/generated";

export function useJob(jobId: string | null, websocketPath: string | null) {
  const [snapshot, setSnapshot] = useState<JobSnapshot | null>(null);
  const [connection, setConnection] = useState<"idle" | "connecting" | "live" | "retrying">("idle");
  const [eventLabel, setEventLabel] = useState("");
  const [syncError, setSyncError] = useState("");
  const sequence = useRef(-1);

  const refresh = useCallback(async () => {
    if (!jobId) return;
    try {
      const current = await api.getJob(jobId);
      setSnapshot(current);
    } catch (caught) {
      const reason = caught instanceof Error ? caught.message : "unknown response error";
      setSyncError(`Could not load the job status: ${reason}`);
    }
  }, [jobId]);

  useEffect(() => {
    setSnapshot(null);
    setSyncError("");
    sequence.current = -1;
    if (!jobId || !websocketPath) { setConnection("idle"); return; }
    let closed = false;
    let socket: WebSocket | null = null;
    let timer: number | null = null;
    let retries = 0;

    const connect = () => {
      if (closed) return;
      setConnection(retries ? "retrying" : "connecting");
      socket = new WebSocket(websocketURL(websocketPath));
      socket.onopen = () => { retries = 0; setConnection("live"); setSyncError(""); void refresh(); };
      socket.onerror = () => {
        setSyncError("Live updates could not connect or were rejected. The app is retrying and will keep checking this job over HTTP.");
      };
      socket.onmessage = (message) => {
        try {
          const event = JSON.parse(message.data as string) as JobEvent;
          if (event.sequence > 0 && event.sequence <= sequence.current) return;
          sequence.current = Math.max(sequence.current, event.sequence);
          setEventLabel(event.type.replaceAll(".", " "));
          if (event.type === "job.snapshot") setSnapshot(event.payload as JobSnapshot);
          else void refresh();
        } catch {
          setSyncError("A live update was invalid. The app refreshed the job over HTTP instead.");
          void refresh();
        }
      };
      socket.onclose = () => {
        if (closed) return;
        retries += 1;
        const delay = Math.min(10_000, 1000 * 2 ** (retries - 1));
        setConnection("retrying");
        setSyncError("The live-update connection closed. The app is retrying and will keep checking this job over HTTP.");
        void refresh();
        timer = window.setTimeout(connect, delay);
      };
    };
    void refresh();
    connect();
    return () => {
      closed = true;
      if (timer !== null) window.clearTimeout(timer);
      socket?.close();
    };
  }, [jobId, websocketPath, refresh]);

  return { snapshot, setSnapshot, connection, eventLabel, syncError, refresh };
}
