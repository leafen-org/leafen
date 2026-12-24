// The workflows the reader is in the midst of, over every screen: the form that
// waits for them in a window, and at the bottom right how far each is, its
// workflow's picture before — pressed, its form again; ⇕, its workflow's
// details beside what is open (WorkflowPane.tsx); ✕, put away. A form closed
// unsent cancels its run. A workflow's link opens a card that starts it.
import { useEffect, useRef, useState } from "react";

import { act, acted } from "../act";
import { takeOut, takesOut } from "../apart/takeOut";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { pillsClearOfCard } from "../earlyCard";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { unheard } from "../unheard";
import { sentences, type Words } from "../words";
import type { WorkflowRunEvent } from "../workflowsWire.generated";
import { Connect } from "./Connect";
import { fileNames } from "./fileNames";
import { FormDialog } from "./FormDialog";
import type { Run, Workflow } from "./model";
import { whyStopped } from "./whyStopped";
import { StartsOn, startsItself } from "./StartsOn";
import { WorkflowMark } from "./WorkflowMark";

// How long one that ended stays at the bottom.
const ENDED_MS = 8000;

// One pressed to start stands at the bottom at once, under a name of its own
// until the server says which run it is.
const STARTING = "starting ";
// What starts one with nobody asking for it, by how it was started.
const HAPPENED = new Set(["reaction", "keyword", "joined", "list_item", "event"]);
let pressed = 0;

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
  const [card, setCard] = useState<(Workflow & { origin?: string; created_by_name?: string }) | null>(null);
  // What was to be started, while its starter signs in to what it needs.
  const [joining, setJoining] = useState<{ args: Record<string, string>; title: string } | null>(null);
  // The canvas the card's link was pressed in, said to the run it starts;
  // the link of one of another server's, started there.
  const cardIn = useRef("");
  const cardLink = useRef("");
  // Those started here: their forms open by themselves.
  const mine = useRef(new Set<string>());
  const drawn = useRef(runs);
  drawn.current = runs;
  // One that ended stays at the bottom a while.
  const endLater = (id: string) =>
    window.setTimeout(() => setRuns((now) => now.filter((one) => one.id !== id || one.status === "running" || one.status === "waiting")), ENDED_MS);
  // A form taken out into a window of its own, by its run: the step it is of. Its pill is gone while it is filled in
  // there; once the run goes on, it is this screen's again.
  const elsewhere = useRef(new Map<string, string>());
  const [out, setOut] = useState("");
  const apart = (run: Run, answers: Record<string, unknown>) =>
    void takeOut(t, { channel: props.current ?? "", run_id: run.id, answers: JSON.stringify({ written: answers, files: Object.fromEntries(fileNames) }) }, {
      hide: () => (setOut(run.id), setAway((now) => new Set([...now, run.id]))),
      show: () => (setOut(""), setAway((now) => new Set([...now].filter((id) => id !== run.id)))),
      gone: () => (elsewhere.current.set(run.id, run.form!.step), setOut(""), setOpen((now) => (now === run.id ? "" : now))),
      // Another server's run ends as its window says.
      left: run.server ? undefined : ["workflows.runs.cancel", { run_id: run.id, step: run.form!.step }],
    });
  const put = (run: Run) => {
    if (run.form && elsewhere.current.get(run.id) === run.form.step) return;
    elsewhere.current.delete(run.id);
    // One that something happening started asks nothing of who made it happen: only its form shows, and how that went.
    const known = drawn.current.some((one) => one.id === run.id);
    if (HAPPENED.has(run.how ?? "") && !run.form && !known && !mine.current.has(run.id)) return;
    // The run of one pressed a moment ago, told before the server's answer: it takes its place.
    const pressedOne = drawn.current.find((one) => one.id.startsWith(STARTING) && (one.workflow_id ? one.workflow_id === run.workflow_id : !!one.title && one.title === run.title));
    if (pressedOne) mine.current.add(run.id);
    setRuns((now) => [...now.filter((one) => one.id !== run.id && one.id !== pressedOne?.id), run]);
    // One put away and then canceled stays away.
    if (run.status !== "canceled") setAway((now) => new Set([...now].filter((id) => id !== run.id)));
    if (run.status === "waiting" && run.form && mine.current.has(run.id)) setOpen(run.id);
    else if (!run.form) setOpen((now) => (now === run.id ? "" : now));
    if (run.status !== "running" && run.status !== "waiting") {
      mine.current.delete(run.id);
      endLater(run.id);
    }
  };
  // A form closed without being sent ends its run: at once its pill says it
  // was canceled; the server after, and refused, the form waits again.
  const leave = (run: Run) => {
    setOpen("");
    mine.current.delete(run.id);
    setRuns((now) => now.map((one) => (one.id === run.id ? { ...one, status: "canceled", form: undefined, waiting_for: undefined } : one)));
    endLater(run.id);
    void act("workflows.runs.cancel", { run_id: run.id }, () => setRuns((now) => now.map((one) => (one.id === run.id ? run : one))));
  };
  // The forms that wait since before, read as the messenger opens: every one,
  // a page at a time.
  const load = async () => {
    const waiting: Run[] = [];
    for (let cursor = "", turn = 0; turn < 100; turn++) {
      const answer = await callMethod("workflows.runs.waiting", cursor ? { cursor } : {});
      // quiet: the forms that wait are read again as the live line comes up.
      if (!answer.ok) return;
      waiting.push(...answer.runs);
      cursor = answer.response_metadata.next_cursor;
      if (!cursor) break;
    }
    setRuns((now) => [...now.filter((one) => !one.form), ...waiting]);
  };
  useEffect(() => {
    if (props.ready) void load();
  }, [props.ready]);
  // Pressed, it stands at the bottom at once as going; the server's answer
  // names its run, which the live line tells how it stands, or takes it away
  // and says why.
  const start = async (args: Record<string, string>, title = "") => {
    const pending = `${STARTING}${++pressed}`;
    const at = Date.now();
    mine.current.add(pending);
    setRuns((now) => [...now, { id: pending, workflow_id: args.workflow_id ?? "", title, status: "running", started: at, updated: at, done: 0, steps: 0 }]);
    const answer = await callMethod("workflows.triggers.trip", { ...args, ...(props.current ? { channel: props.current } : {}) });
    mine.current.delete(pending);
    if (!answer.ok) {
      setRuns((now) => now.filter((one) => one.id !== pending));
      // One that works with a service outside asks them to sign in first.
      if (answer.error === "external_auth_required") setJoining({ args, title });
      else broadcast({ type: "refused", why: answer.error });
      return;
    }
    const id = answer.run_id;
    mine.current.add(id);
    setAway((now) => (now.has(pending) ? new Set([...now, id]) : now));
    // Its run may have been told before the answer came — its form opens.
    setRuns((now) => {
      const told = now.find((one) => one.id === id);
      if (told?.form) setOpen(id);
      return told ? now.filter((one) => one.id !== pending) : now.map((one) => (one.id === pending ? { ...one, id } : one));
    });
  };
  useLive((event) => {
    if (event.type === "workflow_run") put((event as unknown as WorkflowRunEvent).run);
    else if (unheard(event, /^workflow_run$/) && props.ready) void load();
    else if (event.type === "start_workflow" && event.origin) void start({ link: String(event.link), origin: String(event.origin) }, String(event.title ?? ""));
    else if (event.type === "start_workflow") {
      const from: Record<string, string> = event.canvas ? { canvas: String(event.canvas) } : {};
      void start(event.link ? { link: String(event.link), inputs: String(event.inputs ?? ""), location: "button" } : { workflow_id: String(event.workflow), ...from }, String(event.title ?? ""));
    }
    else if (event.type === "open_workflow") {
      cardIn.current = String(event.canvas ?? "");
      cardLink.current = String(event.link);
      if (!event.origin) void acted("workflows.info", { link: String(event.link) }).then((answer) => answer.ok && setCard(answer.workflow as Workflow));
      // One of a server this one isn't connected with opens there, as any link.
      else void callMethod("workflows.info", { link: String(event.link), origin: String(event.origin) }).then((answer) =>
        answer.ok ? setCard(answer.workflow as Workflow) : window.open(`${String(event.origin)}/messenger/shortcuts/${encodeURIComponent(String(event.link))}`, "_blank", "noopener"));
    }
  });
  const filling = runs.find((run) => run.id === open && run.form);
  // A workflow left waiting on one's form more than once shows once, its
  // newest: the screen is never covered by the same workflow's pills.
  const newest = new Map<string, Run>();
  for (const run of runs) if (run.form && (newest.get(run.workflow_id)?.started ?? -1) < run.started) newest.set(run.workflow_id, run);
  const shown = runs.filter((run) => !away.has(run.id) && (run.form ? newest.get(run.workflow_id) === run : mine.current.has(run.id) || (run.status !== "running" && run.status !== "waiting")));
  // What a pill says, its workflow's name only where its words don't say what it is.
  const says = (run: Run) => {
    if (run.form) return <><span className="m-wf-pill-at">{Math.min(run.done, run.steps)}/{run.steps}</span> {t("wfGatheringNow")}</>;
    if (run.status === "completed") return t("wfDone");
    if (run.status === "failed") return sentences(t, [t("wfStopped"), whyStopped(t, run)]);
    if (run.status === "canceled") return t("wfCanceledPill");
    return `${run.title} ${t(run.status === "waiting" ? "wfWaiting" : "wfRunning")}`;
  };
  return (
    <>
      <div ref={pillsClearOfCard} className="m-wf-pills" aria-live="polite">
        {shown.map((run) => (
          <div key={run.id} className="m-wf-pill" data-status={run.status}>
            <button type="button" disabled={!run.form} title={run.title} onClick={() => setOpen(run.id)}><WorkflowMark workflow={run} size={20} /><span>{says(run)}</span></button>
            {(run.form || run.status === "running" || run.status === "waiting") && run.workflow_id && (
              <button type="button" className="m-icon-button" aria-label={t("wfSeeDetails")} title={t("wfSeeDetails")} onClick={() => broadcast({ type: "open_workflow_details", workflow: run.workflow_id })}><I.UpDown size={16} /></button>
            )}
            <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => setAway((now) => new Set([...now, run.id]))}><I.Close size={14} /></button>
          </div>
        ))}
      </div>
      {filling && (
        <div key={`${filling.id}${filling.form!.step}`} hidden={out === filling.id}>
          <FormDialog t={t} run={filling} people={props.people} channels={props.channels}
            onSent={() => setOpen("")} onLeave={() => leave(filling)} onApart={takesOut() ? (answers) => apart(filling, answers) : undefined} />
        </div>
      )}
      {joining && (
        <Connect t={t} which={joining.args.link ? { link: joining.args.link } : { workflow_id: joining.args.workflow_id ?? "" }} onClose={() => setJoining(null)}
          onReady={() => (setJoining(null), void start(joining.args, joining.title))} />
      )}
      {card && (
        <Over onClose={() => setCard(null)}>
          <div className="m-modal m-wf-start" role="dialog" aria-label={card.title} onClick={(event) => event.stopPropagation()}>
            <div className="m-dialog-head">
              <WorkflowMark workflow={card} size={36} />
              <h2>{card.title}</h2>
              <button type="button" className="m-icon-button" aria-label={t("close")} onClick={() => setCard(null)}><I.Close size={18} /></button>
            </div>
            {card.description && <p>{card.description}</p>}
            {startsItself(card.trigger) && <p className="m-wf-note"><StartsOn t={t} trigger={card.trigger} /></p>}
            <p className="m-dim">{t("wfMadeBy", { name: props.names[card.created_by ?? ""] ?? card.created_by_name ?? "" })}</p>
            <div className="m-modal-buttons">
              <button type="button" className="m-plain" onClick={() => setCard(null)}>{t("cancel")}</button>
              {!startsItself(card.trigger) && <button type="button" autoFocus className="m-green" disabled={!card.link}
                onClick={() => {
                  setCard(null);
                  void start(card.origin ? { link: cardLink.current, origin: card.origin } : { workflow_id: card.id, ...(cardIn.current ? { canvas: cardIn.current } : {}) }, card.title);
                }}>
                {t("wfStart")}
              </button>}
            </div>
          </div>
        </Over>
      )}
    </>
  );
}
