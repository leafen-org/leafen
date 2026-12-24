// A workflow started from its link picked to be put somewhere ("워크플로
// 추가"): found by their names or what they say of themselves, one picked and
// put in; or, at its foot, a new one made, which opens in its builder.
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Word, Words } from "../words";
import { aboutWorkflow } from "./aboutWorkflow";
import type { Workflow } from "./model";
import { WorkflowMark } from "./WorkflowMark";
import { readWorkflows } from "./WorkflowsTab";

/** except: those already where one is put; yes: the word of the button that puts one in. */
export function WorkflowPick(props: { t: Words; title: Word; yes: Word; except?: string[]; onClose: () => void; onPick: (workflow: Workflow & { link: string }) => void }) {
  const { t, title } = props;
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState("");
  const [busy, setBusy] = useState(false);
  const all = useRead<Workflow>("workflows", readWorkflows);
  const wanted = find.trim().toLowerCase();
  const shown = all.items.filter((one) => one.link && !props.except?.includes(one.id) && `${one.title}\n${one.description}`.toLowerCase().includes(wanted));
  const chosen = shown.find((one) => one.id === picked);
  const add = () => {
    if (!chosen?.link) return;
    props.onClose();
    props.onPick({ ...chosen, link: chosen.link });
  };
  // A new one opens in the builder.
  const make = async () => {
    setBusy(true);
    const { makeWorkflow } = await import("./Builder");
    const id = await makeWorkflow(t("wfUntitled"));
    setBusy(false);
    if (!id) return;
    props.onClose();
    broadcast({ type: "open_tools", open: id });
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-featuring" role="dialog" aria-label={t(title)} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t(title)}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-dms-find m-files-find">
          <I.Search size={14} />
          <input autoFocus value={find} aria-label={t("wfFindToAdd")} placeholder={t("wfFindToAdd")} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-wf-featuring-list" role="listbox" aria-label={t(title)}>
          {shown.map((one) => (
            <button key={one.id} type="button" role="option" aria-selected={one.id === picked} onClick={() => setPicked(one.id)}>
              <WorkflowMark workflow={one} size={36} />
              <span><strong>{one.title}</strong><small>{aboutWorkflow(t, one)}</small></span>
            </button>
          ))}
          <ReadEnd t={t} read={all} words={t("workflowsFailed")} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline m-wf-featuring-make" disabled={busy} onClick={() => void make()}>{t("wfMakeHere")}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy || !chosen} onClick={add}>{t(props.yes)}</button>
        </div>
      </div>
    </Over>
  );
}
