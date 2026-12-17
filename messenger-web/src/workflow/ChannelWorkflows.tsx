// A channel's workflows, as its tab shows them: each started by a press,
// added from those of the workspace — or made anew — in Slack's "워크플로
// 추가" window (ChannelWorkflowAdd.tsx), and taken off by whoever is in it.
import { useState } from "react";

import { act } from "../act";
import { callMethod } from "../api";
import * as I from "../icons";
import { broadcast, useLive } from "../liveBus";
import { useGuest } from "../guest";
import { ReadEnd } from "../ReadEnd";
import { useRead } from "../useRead";
import type { Words } from "../words";
import { ChannelWorkflowAdd } from "./ChannelWorkflowAdd";

type Featured = { id: string; title: string; workflow_id: string; description: string };

function useFeaturedRead(channel: string) {
  const read = useRead<Featured>(channel, async () => {
    const answer = await callMethod("workflows.featured.list", { channel_ids: channel });
    return answer.ok ? { items: (answer.featured_workflows as { triggers: Featured[] }[])[0]?.triggers ?? [], next: "" } : { why: answer.error };
  });
  useLive((event) => {
    if ((event.type === "featured_workflows_changed" && event.channel === channel) || event.type === "workflows_changed") read.reload();
  });
  return read;
}

/** The workflows at a channel's top. */
export const useFeatured = (channel: string): Featured[] => useFeaturedRead(channel).items;

export function ChannelWorkflows(props: { t: Words; channel: string; changes: boolean; names: Record<string, string> }) {
  // A guest features no workflow in a channel (guest.ts).
  const guest = useGuest();
  const { t, channel } = props;
  const read = useFeaturedRead(channel);
  const [adding, setAdding] = useState(false);
  return (
    <div className="m-wf-page m-wf-channel">
      {read.items.map((one) => (
        <div key={one.id} className="m-wf-line">
          <span className="m-wf-picture" aria-hidden="true"><I.Workflow size={20} /></span>
          <button type="button" onClick={() => broadcast({ type: "open_workflow", link: one.id })}><strong>{one.title}</strong><small>{one.description}</small></button>
          <button type="button" className="m-plain m-small" onClick={() => broadcast({ type: "start_workflow", workflow: one.workflow_id })}>{t("wfStart")}</button>
          {props.changes && (
            <button type="button" className="m-icon-button" aria-label={t("removeOne", { name: one.title })} title={t("removeOne", { name: one.title })} onClick={() => void act("workflows.featured.remove", { channel_id: channel, trigger_ids: one.id })}>
              <I.Close size={14} />
            </button>
          )}
        </div>
      ))}
      <ReadEnd t={t} read={read} />
      {read.known && read.items.length === 0 && <p className="m-empty">{t("wfNoneInChannel")}</p>}
      {props.changes && !guest && <button type="button" className="m-plain m-small" onClick={() => setAdding(true)}><I.Plus size={14} /> {t("wfAddHere")}</button>}
      {adding && <ChannelWorkflowAdd t={t} channel={channel} there={read.items.map((one) => one.workflow_id)} onClose={() => setAdding(false)} />}
    </div>
  );
}
