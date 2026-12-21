// What a workflow did ("내 활동 로그"), as Slack's: each run with how it
// stands, who started it, when it last went on and why it stopped; those of
// one standing alone by the filter, one that waits ended from here.
import { useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word, Words } from "../words";
import { called, kindOf, type Definition, type Run, type Step } from "./model";
import { clockShape } from "../myPrefs";

const STANDS: Record<Run["status"], Word> = { running: "wfRunning", waiting: "wfWaiting", completed: "wfCompleted", failed: "wfFailed", canceled: "wfCanceled" };
const HOW: Record<string, Word> = { link: "wfStartLink", schedule: "wfStartSchedule", webhook: "wfStartWebhook", reaction: "wfStartReaction", keyword: "wfStartKeyword", joined: "wfStartJoined", list_item: "wfStartList" };

function stepNamed(steps: Step[], id: string): Step | undefined {
  for (const step of steps) {
    if (step.id === id) return step;
    const within = stepNamed([...(step.branches ?? []).flatMap((branch) => branch.steps ?? []), ...(step.steps ?? [])], id);
    if (within) return within;
  }
}

export function RunLog(props: { t: Words; language: string; id: string; definition?: Definition; names: Record<string, string>; onClose: () => void }) {
  const { t } = props;
  const [only, setOnly] = useState<Run["status"] | "">("");
  const read = useRead<Run>(props.id, async (cursor) => {
    const answer = await callMethod("workflows.runs.list", { workflow_id: props.id, ...(cursor ? { cursor } : {}) });
    return answer.ok ? { items: answer.runs as Run[], next: (answer.response_metadata as { next_cursor: string }).next_cursor } : { why: answer.error };
  });
  const shown = read.items.filter((run) => !only || run.status === only);
  const when = (at: number) => new Intl.DateTimeFormat(props.language, { month: "long", day: "numeric", ...clockShape() }).format(new Date(at * 1000));
  const why = (run: Run) => {
    if (run.status !== "failed") return "";
    const step = props.definition && stepNamed(props.definition.steps, run.error_step ?? "");
    return `${step ? `${called(t, kindOf(step.type) ?? { word: "wfGoneStep" })}: ` : ""}${run.said || whyWords(t, run.error ?? "")}`;
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-log" role="dialog" aria-label={t("wfRuns")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfRuns")}</h2>
          <select value={only} aria-label={t("filter")} onChange={(event) => setOnly(event.target.value as Run["status"])}>
            <option value="">{t("all")}</option>
            {(Object.keys(STANDS) as Run["status"][]).map((status) => <option key={status} value={status}>{t(STANDS[status])}</option>)}
          </select>
          <button type="button" className="m-icon-button" aria-label={t("wfRefresh")} title={t("wfRefresh")} onClick={read.reload}><I.Refresh size={16} /></button>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-wf-log-body">
          <table>
            <thead><tr><th>{t("wfStands")}</th><th>{t("wfStartedBy")}</th><th>{t("wfLastActivity")}</th><th>{t("wfErrorWord")}</th><th /></tr></thead>
            <tbody>
              {shown.map((run) => (
                <tr key={run.id}>
                  <td><span className="m-wf-stands" data-status={run.status}>{t(STANDS[run.status])}</span></td>
                  <td>{run.user ? (props.names[run.user] ?? run.user) : t(HOW[run.how ?? ""] ?? "wfStep")}</td>
                  <td>{when(run.updated)}</td>
                  <td>{why(run)}</td>
                  <td>{run.status === "waiting" && <button type="button" className="m-plain m-small" onClick={() => void act("workflows.runs.cancel", { run_id: run.id }).then((went) => went && read.reload())}>{t("wfEndRun")}</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <ReadEnd t={t} read={read} words={t("wfRunsFailed")} />
          {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t("wfNoRuns")}</p>}
        </div>
      </div>
    </Over>
  );
}
