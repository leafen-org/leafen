// Putting a workflow in one of a channel's lists, as Slack's windows: "워크플로
// 추가" bookmarks one in its Workflows tab, "워크플로 추천" features one in
// its message box. The workflows started from a link not in it yet, found by
// their names or what they say of themselves, one picked and put in; or, at
// its foot, a new one made, which opens in its builder.
import { useState } from "react";

import { Over } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Words } from "../words";
import { changeList, useChannelList, type ChannelList } from "./channelLists";
import type { Workflow } from "./model";
import { WorkflowMark } from "./WorkflowMark";
import { readWorkflows } from "./WorkflowsTab";

// Each list's window: its title, and the word of the button that puts one in.
const WORDS = { bookmarked: ["wfAddTitle", "add"], featured: ["wfFeatureTitle", "wfFeatureYes"] } as const;

export function ChannelWorkflowAdd(props: { t: Words; channel: string; list?: ChannelList; onClose: () => void }) {
  const { t } = props;
  const list = props.list ?? "bookmarked";
  const [title, yes] = WORDS[list];
  const [find, setFind] = useState("");
  const [picked, setPicked] = useState("");
  const [busy, setBusy] = useState(false);
  const all = useRead<Workflow>("workflows", readWorkflows);
  const there = useChannelList(list, props.channel).items.map((one) => one.workflow_id);
  const wanted = find.trim().toLowerCase();
  const shown = all.items.filter((one) => one.link && !there.includes(one.id) && `${one.title}\n${one.description}`.toLowerCase().includes(wanted));
  const chosen = shown.find((one) => one.id === picked);
  // Closed at once, the line in its list; refused, it goes again.
  const add = () => {
    if (!chosen?.link) return;
    props.onClose();
    void changeList(list, props.channel, "add", { id: chosen.link.split("/").at(-1)!, title: chosen.title, workflow_id: chosen.id, description: chosen.description, trigger: "link" });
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
              <span><strong>{one.title}</strong><small>{one.description}</small></span>
            </button>
          ))}
          <ReadEnd t={t} read={all} words={t("workflowsFailed")} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline m-wf-featuring-make" disabled={busy} onClick={() => void make()}>{t("wfMakeHere")}</button>
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy || !chosen} onClick={add}>{t(yes)}</button>
        </div>
      </div>
    </Over>
  );
}
