// The workflows the reader is in the midst of, over every screen, as Slack's:
// the form that waits for them in a window, and at the bottom right how far
// each is — pressed, its form again; ✕, put away. A workflow's link opens a
// card that starts it.
import { useEffect, useRef, useState } from "react";

import { act, acted } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import { pillsClearOfCard } from "../earlyCard";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Words } from "../words";
import { FormFields } from "./FormFields";
import type { Run, Workflow } from "./model";
import { WorkflowMark } from "./WorkflowMark";

// How long one that ended stays at the bottom.
const ENDED_MS = 8000;

export function Runs(props: {
  t: Words;
  ready: boolean;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string }[];
  current?: string;
}) {
  const { t } = props;
  const [runs, setRuns] = useState<Run[]>([]);
  // The run whose form is open, and those put away from the bottom.
  const [open, setOpen] = useState("");
  const [away, setAway] = useState<Set<string>>(new Set());
  const [card, setCard] = useState<Workflow | null>(null);
  // The canvas the card's link was pressed in, said to the run it starts.
  const cardIn = useRef("");
  // Those started here: their forms open by themselves.
  const mine = useRef(new Set<string>());
  const put = (run: Run) => {
    setRuns((now) => [...now.filter((one) => one.id !== run.id), run]);
    setAway((now) => new Set([...now].filter((id) => id !== run.id)));
    if (run.status === "waiting" && run.form && mine.current.has(run.id)) setOpen(run.id);
    else if (!run.form) setOpen((now) => (now === run.id ? "" : now));
    if (run.status !== "running" && run.status !== "waiting") {
      mine.current.delete(run.id);
      window.setTimeout(() => setRuns((now) => now.filter((one) => one.id !== run.id || one.status === "running" || one.status === "waiting")), ENDED_MS);
    }
  };
  // The forms that wait since before, read as the line comes up: every one,
  // a page at a time.
  const load = async () => {
    const waiting: Run[] = [];
    for (let cursor = "", turn = 0; turn < 100; turn++) {
      const answer = await callMethod("workflows.runs.waiting", cursor ? { cursor } : {});
      if (!answer.ok) return;
      waiting.push(...(answer.runs as Run[]));
      cursor = String((answer.response_metadata as { next_cursor?: string } | undefined)?.next_cursor ?? "");
      if (!cursor) break;
    }
    setRuns((now) => [...now.filter((one) => !one.form), ...waiting]);
  };
  useEffect(() => {
    if (props.ready) void load();
  }, [props.ready]);
  const start = async (args: Record<string, string>) => {
    const answer = await acted("workflows.triggers.trip", { ...args, ...(props.current ? { channel: props.current } : {}) });
    if (!answer.ok) return;
    const id = String(answer.run_id);
    mine.current.add(id);
    // Its form may have come before the answer did.
    setRuns((now) => {
      if (now.find((one) => one.id === id)?.form) setOpen(id);
      return now;
    });
  };
  useLive((event) => {
    if (event.type === "workflow_run") put(event.run as Run);
    else if (event.type === "hello" && props.ready) void load();
    else if (event.type === "start_workflow") void start({ workflow_id: String(event.workflow) });
    else if (event.type === "open_workflow") {
      cardIn.current = String(event.canvas ?? "");
      void acted("workflows.info", { link: String(event.link) }).then((answer) => answer.ok && setCard(answer.workflow as Workflow));
    }
  });
  const filling = runs.find((run) => run.id === open && run.form);
  // A workflow left waiting on one's form more than once shows once, its
  // newest: the screen is never covered by the same workflow's pills.
  const newest = new Map<string, Run>();
  for (const run of runs) if (run.form && (newest.get(run.workflow_id)?.started ?? -1) < run.started) newest.set(run.workflow_id, run);
  const shown = runs.filter((run) => !away.has(run.id) && (run.form ? newest.get(run.workflow_id) === run : mine.current.has(run.id) || (run.status !== "running" && run.status !== "waiting")));
  const says = (run: Run) => {
    if (run.form) return t("wfGathering", { at: Math.min(run.done, run.steps), all: run.steps });
    if (run.status === "completed") return t("wfDone");
    if (run.status === "failed") return `${t("wfStopped")} ${run.said || whyWords(t, run.error ?? "")}`;
    if (run.status === "canceled") return t("wfCanceled");
    return t(run.status === "waiting" ? "wfWaiting" : "wfRunning");
  };
  return (
    <>
      <div ref={pillsClearOfCard} className="m-wf-pills" aria-live="polite">
        {shown.map((run) => (
          <div key={run.id} className="m-wf-pill" data-status={run.status}>
            <button type="button" disabled={!run.form} onClick={() => setOpen(run.id)}><strong>{run.title}</strong> <span>{says(run)}</span></button>
            <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => setAway((now) => new Set([...now, run.id]))}><I.Close size={14} /></button>
          </div>
        ))}
      </div>
      {filling && <FormDialog key={`${filling.id}${filling.form!.step}`} t={t} run={filling} people={props.people} channels={props.channels} onClose={() => setOpen("")} />}
      {card && (
        <Over onClose={() => setCard(null)}>
          <div className="m-modal m-wf-start" role="dialog" aria-label={card.title} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <WorkflowMark workflow={card} size={36} />
              <h2>{card.title}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setCard(null)}><I.Close size={18} /></button>
            </div>
            {card.description && <p>{card.description}</p>}
            <p className="m-dim">{t("wfMadeBy", { name: props.names[card.created_by ?? ""] ?? "" })}</p>
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={() => setCard(null)}>{t("cancel")}</button>
              <button type="button" autoFocus className="m-green" disabled={!card.link} onClick={() => (setCard(null), void start({ workflow_id: card.id, ...(cardIn.current ? { canvas: cardIn.current } : {}) }))}>
                {t("wfStart")}
              </button>
            </div>
          </div>
        </Over>
      )}
    </>
  );
}

function FormDialog(props: { t: Words; run: Run; people: { id: string; name: string }[]; channels: { id: string; name: string }[]; onClose: () => void }) {
  const { t, run } = props;
  const form = run.form!;
  const [answers, setAnswers] = useState<Record<string, unknown>>({});
  const [missing, setMissing] = useState<Set<string>>(new Set());
  const [going, setGoing] = useState(false);
  const empty = (value: unknown) => value === undefined || value === null || (typeof value === "string" && !value.trim()) || (Array.isArray(value) && value.length === 0);
  const submit = async () => {
    const left = new Set(form.questions.filter((one) => one.required && empty(answers[one.id])).map((one) => one.id));
    setMissing(left);
    if (left.size > 0) return;
    setGoing(true);
    const went = await act("workflows.steps.submit", { run_id: run.id, step: form.step, answers: JSON.stringify(answers) });
    setGoing(false);
    if (went) props.onClose();
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-form" role="dialog" aria-label={form.title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{form.title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <FormFields
          t={t}
          questions={form.questions}
          answers={answers}
          missing={missing}
          people={props.people}
          channels={props.channels.map(({ id, name }) => ({ id, name: `#${name}` }))}
          onAnswer={(id, value) => (setAnswers((now) => ({ ...now, [id]: value })), setMissing((now) => new Set([...now].filter((one) => one !== id))))}
        />
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("close")}</button>
          <button type="button" className="m-green" disabled={going} onClick={() => void submit()}>{t("wfSubmit")}</button>
        </div>
      </div>
    </Over>
  );
}
