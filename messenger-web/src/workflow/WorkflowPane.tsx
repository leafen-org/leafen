// A workflow's details beside what is open, the "워크플로" pane — a line's
// "세부정보 보기" and ⇕ on its pill at the bottom open it —: its picture, name
// and what it says of itself; starting it, and for whoever manages it changing
// it; a VIP or not; its ⋮; who looks after it; and what starts it and its
// steps, one under another, for those who may see them.
import { useState, type ReactNode } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { sayDone } from "../act";
import { callMethod } from "../api";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { usePaneHead } from "../sidePane";
import { Under } from "../Under";
import { useRead } from "../useRead";
import { setVip, useVips } from "../vips";
import type { Word, Words } from "../words";
import { called, kindOf, type Step, type Workflow } from "./model";
import { stepIcon } from "./StepDialog";
import { STARTS } from "./TriggerDialog";
import { Unpublish } from "./Unpublish";
import { WorkflowMark } from "./WorkflowMark";
import "./pane.css";

function Pane(props: { t: Words; names: Record<string, string>; id: string; onClose: () => void; openPerson: (id: string) => void }) {
  const { t, names } = props;
  const [menu, setMenu] = useState(false);
  const [asking, setAsking] = useState(false);
  const vip = useVips().ids.includes(props.id);
  const head = usePaneHead(props.onClose);
  const read = useRead<Workflow & { managers?: string[] }>(props.id, async () => {
    const answer = await callMethod("workflows.info", { workflow_id: props.id });
    return answer.ok ? { items: [answer.workflow as Workflow], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if (event.type === "workflows_changed") read.reload();
  });
  const workflow = read.items[0];
  const address = workflow?.share_link ?? workflow?.link;
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && sayDone(said));
  const item = (word: Word, run: () => void) => <button type="button" role="menuitem" onClick={() => (setMenu(false), run())}><span>{t(word)}</span></button>;
  const edit = () => broadcast({ type: "open_tools", open: props.id });
  const managers = workflow?.managers?.length ? workflow.managers : workflow?.created_by ? [workflow.created_by] : [];
  const start = STARTS.find(([type]) => type === workflow?.definition?.trigger.type);
  const card = (key: string, Icon: typeof I.Play, words: string, kind: string) => (
    <li key={key}><span data-kind={kind}><Icon size={20} /></span><strong>{words}</strong></li>
  );
  const step = (one: Step) => card(one.id, stepIcon(one.type), called(t, kindOf(one.type) ?? { word: "wfGoneStep" }), "step");
  return (
    <aside className="m-thread m-wf-pane" aria-label={t("wfWorkflow")}>
      <div className="m-wf-pane-head">
        {head.back && <button type="button" className="m-icon-button" aria-label={t("back")} title={t("back")} onClick={head.back}><I.CaretLeft size={18} /></button>}
        <strong>{t("wfWorkflow")}</strong>
        {head.close && <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={head.close}><I.Close size={18} /></button>}
      </div>
      {read.why && <ReadFailed t={t} why={read.why} words={t("wfReadFailed")} onRetry={read.again} />}
      {workflow && (
        <div className="m-wf-pane-body">
          <section>
            <h2><WorkflowMark workflow={workflow} size={36} /> {workflow.title}</h2>
            {workflow.description && <p>{workflow.description}</p>}
            {workflow.is_published && workflow.link && (
              <button type="button" className="m-green" onClick={() => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })}><I.Play size={18} /> {t("wfStart")}</button>
            )}
            <div>
              {workflow.can_manage && <button type="button" onClick={edit}><I.Edit size={18} /> {t("edit")}</button>}
              <button type="button" aria-pressed={vip} title={t(vip ? "vipRemove" : "vipAdd")} onClick={() => void setVip(workflow.id, !vip, workflow.title)}><I.PersonPlus size={16} /> VIP</button>
              <span className="m-menu-holder">
                <button type="button" aria-label={t("moreActions")} title={t("moreActions")} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><I.Kebab size={18} /></button>
                {menu && (
                  <Under label={t("moreActions")} onClose={() => setMenu(false)}>
                    <div role="menu">
                      {address && item("wfCopyLink", () => copy(`${linkOrigin()}${address}`, t("linkCopied")))}
                      {workflow.can_manage && <div className="m-menu-line" role="separator" />}
                      {workflow.can_manage && item("wfEdit", edit)}
                      {workflow.can_manage && workflow.is_published && item("wfUnpublishMenu", () => setAsking(true))}
                      <div className="m-menu-line" role="separator" />
                      {item("wfCopyID", () => copy(workflow.id, t("wfIDCopied")))}
                    </div>
                  </Under>
                )}
              </span>
            </div>
          </section>
          {managers.length > 0 && (
            <section>
              <h3>{t("wfPaneAbout")}</h3>
              <p className="m-wf-pane-who"><I.Wrench size={18} /> {t("wfPaneManagers")} {managers.map((id, at) => (
                <span key={id}>{at > 0 && ", "}<button type="button" className="m-link-button" onClick={() => props.openPerson(id)}>{names[id] ?? id}</button></span>
              ))}</p>
            </section>
          )}
          {workflow.definition && start && (
            <section>
              <h3>{t("wfSteps")}</h3>
              <ol>
                {card("start", start[3], t(start[1]), "start")}
                {workflow.definition.steps.map(step)}
              </ol>
            </section>
          )}
        </div>
      )}
      {asking && workflow && <Unpublish t={t} workflow={workflow} onClose={() => setAsking(false)} />}
    </aside>
  );
}

/** Which workflow's details are open beside the conversation. */
export function useWorkflowPane(o: { t: Words; names: Record<string, string>; onOpen: () => void }): { pane: ReactNode; close: () => void } {
  const [open, setOpen] = useState("");
  const close = () => setOpen("");
  useLive((event) => {
    if (event.type !== "open_workflow_details") return;
    o.onOpen();
    setOpen(String(event.workflow));
  });
  return { pane: open ? <Pane key={open} t={o.t} names={o.names} id={open} onClose={close} openPerson={(id) => broadcast({ type: "open_profile", user: id })} /> : undefined, close };
}
