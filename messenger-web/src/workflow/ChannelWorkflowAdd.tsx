// Adding a workflow at a channel's top, as Slack's "워크플로 추가" window: the
// workflows started from a link, found by their names or what they say of
// themselves, one picked and added; or, at its foot, a new one made, which
// opens in its builder.
import { useState } from "react";

import { act } from "../act";
import { Over } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Words } from "../words";
import type { Workflow } from "./model";
import { WorkflowMark } from "./WorkflowMark";
import { readWorkflows } from "./WorkflowsTab";

export function ChannelWorkflowAdd(props: { t: Words; channel: string; there: string[]; onClose: () => void }) {
  const { t } = props;
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState("");
  const [busy, setBusy] = useState(false);
  const all = useRead<Workflow>("workflows", readWorkflows);
  const wanted = find.trim().toLowerCase();
  const shown = all.items.filter((one) => one.link && !props.there.includes(one.id) && `${one.title}\n${one.description}`.toLowerCase().includes(wanted));
  const chosen = shown.find((one) => one.id === picked);
  const add = async () => {
    if (!chosen?.link) return;
    setBusy(true);
    const went = await act("workflows.featured.add", { channel_id: props.channel, trigger_ids: chosen.link.split("/").at(-1)! });
    setBusy(false);
    if (went) props.onClose();
  };
  // A new one opens in the builder, as Slack's goes to it.
  const make = async () => {
    setBusy(true);
    const { makeWorkflow } = await import("./Builder");
    const id = await makeWorkflow(t("wfUntitled"), undefined, t("wfNewAbout"));
    setBusy(false);
    if (!id) return;
    props.onClose();
    broadcast({ type: "open_tools", open: id });
  };
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-wf-featuring" role="dialog" aria-label={t("wfAddHere")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("wfAddHere")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-dms-find m-files-find">
          <I.Search size={14} />
          <input autoFocus value={find} aria-label={t("wfFindToAdd")} placeholder={t("wfFindToAdd")} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-wf-featuring-list" role="listbox" aria-label={t("wfAddHere")}>
          {shown.map((one) => (
            <button key={one.id} type="button" role="option" aria-selected={one.id === picked} onClick={() => setPicked(one.id)}>
              <WorkflowMark workflow={one} size={36} />
              <span><strong>{one.title}</strong><small>{one.description}</small></span>
            </button>
          ))}
          <ReadEnd t={t} read={all} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline m-wf-featuring-make" disabled={busy} onClick={() => void make()}>{t("wfMakeHere")}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy || !chosen} onClick={() => void add()}>{t("add")}</button>
        </div>
      </div>
    </Over>
  );
}
