import { useEffect, useState } from "react";
import type { EssentialItem, TopicPlan } from "../api/generated";

interface Props {
  topics: string[];
  plans: TopicPlan[];
  manual: boolean;
  busy: boolean;
  onSubmit: (plans: TopicPlan[]) => Promise<void>;
}

function blankItem(topicIndex: number, itemIndex: number): EssentialItem {
  return { id: `manual-${topicIndex + 1}-${itemIndex + 1}`, name: "", search_query: "", reason: "Added manually", priority: 1 };
}

export function PlanEditor({ topics, plans, manual, busy, onSubmit }: Props) {
  const [draft, setDraft] = useState<TopicPlan[]>([]);
  useEffect(() => {
    setDraft(plans.length ? structuredClone(plans) : topics.map((topic, topicIndex) => ({ topic, essentials: [blankItem(topicIndex, 0)] })));
  }, [plans, topics]);

  const update = (topicIndex: number, itemIndex: number, patch: Partial<EssentialItem>) => {
    setDraft((current) => current.map((plan, pIndex) => pIndex !== topicIndex ? plan : {
      ...plan,
      essentials: plan.essentials.map((item, eIndex) => eIndex === itemIndex ? { ...item, ...patch } : item),
    }));
  };
  const add = (topicIndex: number) => setDraft((current) => current.map((plan, index) => index !== topicIndex || plan.essentials.length >= 8 ? plan : ({ ...plan, essentials: [...plan.essentials, blankItem(topicIndex, plan.essentials.length)] })));
  const remove = (topicIndex: number, itemIndex: number) => setDraft((current) => current.map((plan, index) => index !== topicIndex ? plan : ({ ...plan, essentials: plan.essentials.filter((_, i) => i !== itemIndex) })));
  const valid = draft.length > 0 && draft.every((plan) => plan.essentials.length > 0 && plan.essentials.every((item) => item.name.trim() && item.search_query.trim()));

  return <section className="panel plan-editor" aria-labelledby="plan-heading">
    <div className="section-heading">
      <div><p className="eyebrow">{manual ? "MANUAL FALLBACK" : "REVIEW STEP"}</p><h2 id="plan-heading">{manual ? "Enter essential items" : "Review the generated plan"}</h2></div>
      <span className="status-chip">Paused</span>
    </div>
    {manual && <p className="notice">The language model is unavailable. Add search-ready essentials below to continue this same job.</p>}
    {draft.map((plan, topicIndex) => <fieldset key={plan.topic}>
      <legend>{plan.topic}</legend>
      {plan.essentials.map((item, itemIndex) => <div className="essential-row" key={item.id}>
        <label>Name<input value={item.name} onChange={(event) => update(topicIndex, itemIndex, { name: event.target.value })} placeholder="Essential item" /></label>
        <label>AliExpress search query<input value={item.search_query} onChange={(event) => update(topicIndex, itemIndex, { search_query: event.target.value })} placeholder="Generic product search" /></label>
        <label className="priority">Priority<select value={item.priority} onChange={(event) => update(topicIndex, itemIndex, { priority: Number(event.target.value) })}>{[1,2,3,4,5].map((value) => <option key={value}>{value}</option>)}</select></label>
        <button type="button" className="icon-button" disabled={plan.essentials.length === 1} onClick={() => remove(topicIndex, itemIndex)} aria-label={`Remove ${item.name || "item"}`}>×</button>
      </div>)}
      <button type="button" className="text-button" onClick={() => add(topicIndex)} disabled={plan.essentials.length >= 8}>+ Add essential</button>
    </fieldset>)}
    <button className="primary" type="button" disabled={!valid || busy} onClick={() => void onSubmit(draft)}>{busy ? "Starting…" : "Approve and search"}</button>
  </section>;
}

