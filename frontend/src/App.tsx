import { FormEvent, useEffect, useMemo, useState } from "react";
import { api } from "./api/client";
import type { CreateJobRequest, PlanMode, ProviderStatus, TopicPlan } from "./api/generated";
import { PlanEditor } from "./components/PlanEditor";
import { Results } from "./components/Results";
import { useJob } from "./hooks/useJob";
import { parseTopics } from "./lib/topics";
import "./styles.css";

const activeStatuses = new Set(["queued", "planning", "searching"]);

export default function App() {
  const [topicsText, setTopicsText] = useState("USB-C travel charger\ncompact cable organizer");
  const [maxPrice, setMaxPrice] = useState("");
  const [essentialsCount, setEssentialsCount] = useState(5);
  const [productsCount, setProductsCount] = useState(3);
  const [planMode, setPlanMode] = useState<PlanMode>(() => localStorage.getItem("wishlist-plan-mode") === "review" ? "review" : "auto");
  const [jobId, setJobId] = useState<string | null>(null);
  const [socketPath, setSocketPath] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [providers, setProviders] = useState<ProviderStatus | null>(null);
  const { snapshot, setSnapshot, connection, eventLabel, syncError } = useJob(jobId, socketPath);
  const topics = useMemo(() => parseTopics(topicsText), [topicsText]);

  useEffect(() => { localStorage.setItem("wishlist-plan-mode", planMode); }, [planMode]);
  useEffect(() => { void api.providers().then(setProviders).catch(() => setProviders(null)); }, []);

  const create = async (event?: FormEvent) => {
    event?.preventDefault();
    setError("");
    if (!topics.length || topics.length > 8) { setError("Enter between one and eight unique topics."); return; }
    const numericPrice = maxPrice ? Number(maxPrice) : null;
    if (numericPrice !== null && numericPrice <= 0) { setError("Maximum price must be greater than zero."); return; }
    const body: CreateJobRequest = { topics, max_price: numericPrice, essentials_per_topic: essentialsCount, products_per_item: productsCount, plan_mode: planMode };
    setSubmitting(true);
    try {
      const created = await api.createJob(body);
      setJobId(created.job_id);
      setSocketPath(created.websocket_url);
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Could not create job."); }
    finally { setSubmitting(false); }
  };

  const submitPlan = async (plans: TopicPlan[]) => {
    if (!jobId) return;
    setSubmitting(true); setError("");
    try { setSnapshot(await api.submitPlan(jobId, plans)); }
    catch (caught) { setError(caught instanceof Error ? caught.message : "Could not submit plan."); }
    finally { setSubmitting(false); }
  };
  const cancel = async () => { if (jobId) await api.cancelJob(jobId).catch(() => undefined); };
  const progress = snapshot?.progress.total ? Math.round((snapshot.progress.completed / snapshot.progress.total) * 100) : 0;

  return <main>
    <header className="hero">
      <div className="brand"><span className="brand-mark">E</span><span>Essential Wishlist</span></div>
      <div className="hero-copy"><p className="eyebrow">TOPIC → ESSENTIALS → VALUE</p><h1>Buy less.<br />Choose better.</h1><p>Turn a goal into a considered AliExpress wishlist, ranked by demand, rating, and price.</p></div>
      <div className="provider-strip" aria-label="Provider status">
        <span className={providers?.planner.ready ? "online" : "offline"}>Planner {providers?.planner.ready ? "ready" : "unavailable"}</span>
        <span className={providers?.aliexpress.ready ? "online" : "offline"}>AliExpress {providers?.aliexpress.ready ? "reachable" : "check required"}</span>
      </div>
    </header>

    <form className="panel builder" onSubmit={(event) => void create(event)}>
      <div className="section-heading"><div><p className="eyebrow">START A WISHLIST</p><h2>What are you preparing for?</h2></div><span>{topics.length}/8 topics</span></div>
      <label>Topics or products<textarea rows={4} value={topicsText} onChange={(event) => setTopicsText(event.target.value)} placeholder="Weekend camping, home office, USB-C charger" /></label>
      <div className="form-grid">
        <label>Maximum listing price<input type="number" min="0.01" step="0.01" value={maxPrice} onChange={(event) => setMaxPrice(event.target.value)} placeholder="No limit" /></label>
        <label>Essentials per topic<select value={essentialsCount} onChange={(event) => setEssentialsCount(Number(event.target.value))}>{[1,2,3,4,5,6,7,8].map((value) => <option key={value}>{value}</option>)}</select></label>
        <label>Products per essential<select value={productsCount} onChange={(event) => setProductsCount(Number(event.target.value))}>{[1,2,3,4,5].map((value) => <option key={value}>{value}</option>)}</select></label>
      </div>
      <div className="form-actions">
        <button className="primary" disabled={submitting || (snapshot ? activeStatuses.has(snapshot.status) : false)}>{submitting ? "Starting…" : "Build wishlist"}</button>
        <button type="button" className={`debug-toggle ${planMode === "review" ? "enabled" : ""}`} onClick={() => setPlanMode((mode) => mode === "auto" ? "review" : "auto")} aria-pressed={planMode === "review"}>
          <span>DEBUG</span> {planMode === "auto" ? "Auto-run plan" : "Review plan first"}
        </button>
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>

    {snapshot && <section className="job-bar" aria-live="polite">
      <div><span className={`pulse ${connection === "live" ? "online" : "offline"}`} /> <strong>{snapshot.status.replaceAll("_", " ")}</strong><small>{eventLabel || connection}</small></div>
      <div className="progress-track"><span style={{ width: `${progress}%` }} /></div>
      <span>{snapshot.progress.completed}/{snapshot.progress.total || "—"}</span>
      {activeStatuses.has(snapshot.status) && <button type="button" className="text-button danger" onClick={() => void cancel()}>Cancel</button>}
    </section>}
    {syncError && <p className="notice error-notice" role="alert">{syncError}</p>}

    {snapshot && (snapshot.status === "awaiting_review" || snapshot.status === "awaiting_input") && <PlanEditor topics={snapshot.topics} plans={snapshot.plans} manual={snapshot.status === "awaiting_input"} busy={submitting} onSubmit={submitPlan} />}
    {snapshot?.errors.map((message) => <p className="notice error-notice" key={message}>{message}</p>)}
    {snapshot && <Results results={snapshot.results} />}
    {snapshot && (snapshot.status === "completed" || snapshot.status === "failed" || snapshot.status === "cancelled") && <button className="secondary restart" type="button" onClick={() => void create()}>Run again</button>}
  </main>;
}
