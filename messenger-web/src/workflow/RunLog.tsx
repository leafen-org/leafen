// What a workflow did ("내 활동 로그"): a page of its own — each run with how
// it stands, who started it, when it last went on, why it stopped and by what
// code —, those of one standing, one starter or some days alone by the filter;
// a run pressed says beside the list what it is by its IDs and what it did step
// by step. One that waits is ended from there.
import { useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import * as I from "../icons";
import { clockShape } from "../myPrefs";
import { ReadEnd } from "../ReadEnd";
import { SelectField } from "../SelectField";
import { Avatar } from "../ui";
import { Under } from "../Under";
import { useRead } from "../useRead";
import type { Word, Words } from "../words";
import { called, kindOf, type Run, type Workflow } from "./model";
import { whyStopped } from "./whyStopped";
import "./runLog.css";

const STANDS: Record<Run["status"], Word> = { running: "wfRunning", waiting: "wfWaiting", completed: "wfCompleted", failed: "wfFailed", canceled: "wfCanceled" };
const MARKS: Record<Run["status"], typeof I.Close> = { running: I.Clock, waiting: I.Clock, completed: I.CheckCircle, failed: I.Warning, canceled: I.Close };
const HOW: Record<string, Word> = { link: "wfStartLink", schedule: "wfStartSchedule", webhook: "wfStartWebhook", reaction: "wfStartReaction", keyword: "wfStartKeyword", joined: "wfStartJoined", list_item: "wfStartList" };

type Only = { status: Run["status"] | ""; user: string; from: string; to: string };
const ALL: Only = { status: "", user: "", from: "", to: "" };

function Stands({ t, run }: { t: Words; run: Run }) {
  const Mark = MARKS[run.status];
  return <span className="m-wf-stands" data-status={run.status}><Mark size={16} /> <strong>{t(STANDS[run.status])}</strong></span>;
}

export function RunLog(props: { t: Words; language: string; id: string; names: Record<string, string>; onClose: () => void }) {
  const { t, language, names } = props;
  const [only, setOnly] = useState<Only>(ALL);
  const [filtering, setFiltering] = useState(false);
  const [open, setOpen] = useState("");
  const about = useRead<Workflow>(props.id, async () => {
    const answer = await callMethod("workflows.info", { workflow_id: props.id });
    return answer.ok ? { items: [answer.workflow as Workflow], next: "" } : { why: answer.error };
  });
  const read = useRead<Run>(props.id, async (cursor) => {
    const answer = await callMethod("workflows.runs.list", { workflow_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: answer.runs, next: answer.response_metadata.next_cursor } : { why: answer.error };
  });
  const dayOf = (at: number) => new Date(at * 1000).toLocaleDateString("sv");
  const within = (day: string) => (!only.from || day >= only.from) && (!only.to || day <= only.to);
  const shown = read.items.filter((run) => (!only.status || run.status === only.status) && (!only.user || run.user === only.user) && within(dayOf(run.updated)));
  const narrowed = Object.values(only).some(Boolean);
  const starters = [...new Set(read.items.flatMap((run) => (run.user ? [run.user] : [])))];
  const when = (at: number) => {
    const day = new Date(at * 1000);
    if (day.toDateString() === new Date().toDateString()) return t("todayAt", { time: new Intl.DateTimeFormat(language, clockShape()).format(day) });
    return new Intl.DateTimeFormat(language, { month: "long", day: "numeric", ...clockShape() }).format(day);
  };
  const why = (run: Run) => (run.status === "failed" ? whyStopped(t, run) : "");
  const run = read.items.find((one) => one.id === open);
  const set = (next: Partial<Only>) => setOnly((now) => ({ ...now, ...next }));
  const stepWords = (one: NonNullable<Run["log"]>[number]) =>
    one.type === "form" && one.title ? t("wfLogForm", { title: one.title }) : one.type ? called(t, kindOf(one.type) ?? { word: "wfGoneStep" }) : t("wfGoneStep");
  // How it ended, after what it did: closed unsent, stopped, or ended.
  const ending = run && (run.status === "failed" ? why(run) : run.status === "canceled" ? t(run.error === "form_closed" ? "wfLogClosed" : "wfCanceled") : "");
  const title = about.items[0]?.title ?? "";
  return (
    <div className="m-page m-wf-log">
      <header className="m-wf-log-head">
        <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={props.onClose}><I.CaretLeft size={20} /></button>
        <h1>{t("wfLog")}</h1>
        <span className="m-dim">{title}</span>
        <button type="button" className="m-icon-button" aria-label={t("wfRefresh")} title={t("wfRefresh")} onClick={read.reload}><I.Refresh size={20} /></button>
      </header>
      <div className="m-wf-log-whole">
        <div className="m-wf-log-runs">
          <div className="m-wf-log-bar">
            <span>{t("wfRuns")}</span>
            <span className="m-menu-holder">
              <button type="button" aria-haspopup="dialog" aria-expanded={filtering} data-on={narrowed || undefined} onClick={() => setFiltering(!filtering)}>
                {t("filter")} <I.Sliders size={16} />
              </button>
              {filtering && (
                <Under label={t("filter")} className="m-wf-log-filter" onClose={() => setFiltering(false)}>
                  <div className="m-wf-log-filter-head"><strong>{t("filter")}</strong><button type="button" disabled={!narrowed} onClick={() => setOnly(ALL)}>{t("wfLogReset")}</button></div>
                  <label>{t("wfStands")}
                    <SelectField small value={only.status} label={t("wfStands")} onChange={(status) => set({ status: status as Only["status"] })}
                      options={[{ value: "", label: t("wfLogAnyStatus") }, ...(Object.keys(STANDS) as Run["status"][]).map((one) => ({ value: one, label: t(STANDS[one]) }))]} />
                  </label>
                  <label>{t("wfStartedBy")}
                    <SelectField small value={only.user} label={t("wfStartedBy")} onChange={(user) => set({ user })}
                      options={[{ value: "", label: t("wfLogAnyone") }, ...starters.map((one) => ({ value: one, label: names[one] ?? one }))]} />
                  </label>
                  <fieldset>
                    <legend>{t("wfLogDays")}</legend>
                    <input type="date" value={only.from} max={only.to || undefined} aria-label={t("wfLogFrom")} onChange={(event) => set({ from: event.target.value })} />
                    <span>~</span>
                    <input type="date" value={only.to} min={only.from || undefined} aria-label={t("wfLogTo")} onChange={(event) => set({ to: event.target.value })} />
                  </fieldset>
                </Under>
              )}
            </span>
          </div>
          <div className="m-wf-log-body">
            <table>
              <thead><tr><th>{t("wfStands")}</th><th>{t("wfStartedBy")}</th><th>{t("wfLastActivity")}</th><th>{t("wfErrorWord")}</th><th>{t("wfErrorCode")}</th></tr></thead>
              <tbody>
                {shown.map((one) => (
                  <tr key={one.id} aria-selected={one.id === open} onClick={() => setOpen(one.id)}>
                    <td><button type="button" onClick={() => setOpen(one.id)}><Stands t={t} run={one} /></button></td>
                    <td>{one.user ? <span className="m-wf-log-who"><Avatar name={names[one.user] ?? one.user} size={20} id={one.user} /> {names[one.user] ?? one.user}</span> : t(HOW[one.how ?? ""] ?? "wfStep")}</td>
                    <td>{when(one.updated)}</td>
                    <td>{why(one) || "—"}</td>
                    <td>{(one.status === "failed" && one.error) || "—"}<span className="m-wf-log-more">{t("wfLogDetails")} <I.CaretRight size={14} /></span></td>
                  </tr>
                ))}
              </tbody>
            </table>
            <ReadEnd t={t} read={read} words={t("wfRunsFailed")} />
            {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t("wfNoRuns")}</p>}
          </div>
        </div>
        {run && (
          <aside className="m-wf-log-run" aria-label={t("wfLogDetails")}>
            <div className="m-wf-log-run-head"><Stands t={t} run={run} /><button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={() => setOpen("")}><I.Close size={18} /></button></div>
            <dl>
              {([["wfLogWorkflowID", run.workflow_id], ["wfLogRunID", run.id], ["wfLogBuilderID", about.items[0]?.created_by ?? ""]] as [Word, string][]).map(([word, id]) => id && <div key={word}><dt>{t(word)}:</dt> <dd>{id}</dd></div>)}
            </dl>
            {run.status === "waiting" && <button type="button" className="m-plain" onClick={() => void act("workflows.runs.cancel", { run_id: run.id }).then((went) => went && read.reload())}>{t("wfEndRun")}</button>}
            <ol>
              <li>{t("wfLogStarted")}<small>{when(run.started)}</small></li>
              {(run.log ?? []).map((one, at) => <li key={at} data-done="">{stepWords(one)}<small>{when(one.at)}</small></li>)}
              {ending && <li data-status={run.status}>{ending}<small>{when(run.updated)}</small></li>}
            </ol>
          </aside>
        )}
      </div>
    </div>
  );
}
