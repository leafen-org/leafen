// A workflow's line in a channel's Workflows tab, as Slack's: its picture,
// name and what it says of itself (what starts one not started from its
// link before it), and beside them ▷ and ⋮ — its menu in Slack's groups:
// started, featured (a bookmarked one not featured yet); its link copied, its
// details; a VIP; its log; edited, duplicated; its ID copied, forwarded; and
// taken out of its list, asked first.
import { lazy, Suspense, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { acted, sayDone } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { ScreenBoundary } from "../ScreenBoundary";
import { Under } from "../Under";
import { setVip, useVips } from "../vips";
import type { Word, Words } from "../words";
import { changeList, type ChannelList, type Listed } from "./channelLists";
import { KnownHere } from "./context";
import type { Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { WorkflowMark } from "./WorkflowMark";

const RunLog = lazy(() => import("./RunLog").then((module) => ({ default: module.RunLog })));

// What starts one that isn't started from its link, as the line under its name says it, before what it says of itself.
const STARTS_ON: Record<string, [Word, typeof I.Workflow]> = {
  joined: ["wfStartsOnJoin", I.PersonPlus], list_item: ["wfStartsOnList", I.ListTable], reaction: ["wfStartsOnReaction", I.Smile],
  schedule: ["wfStartsOnSchedule", I.Clock], keyword: ["wfStartsOnKeyword", I.Thread], webhook: ["wfStartsOnWebhook", I.LinkIcon],
};

// Taking one out of a list: Slack's question, its words and its button's.
const TAKE_OUT: Record<ChannelList, [Word, Word, Word, Word]> = {
  featured: ["wfUnfeature", "wfUnfeatureConfirm", "wfUnfeatureHelp", "wfUnfeatureYes"],
  bookmarked: ["wfUnbookmark", "wfUnbookmarkConfirm", "wfUnbookmarkHelp", "remove"],
};

/** Starts a workflow of a list: one of another server's at its origin. */
export function startListed(one: Listed) {
  broadcast(one.origin ? { type: "start_workflow", link: one.id, origin: one.origin, title: one.title } : { type: "start_workflow", workflow: one.workflow_id, title: one.title });
}

export function ChannelWorkflowLine(props: {
  t: Words;
  language: string;
  channel: string;
  list: ChannelList;
  one: Listed;
  // The workflow as the workspace's list has it (its picture, who manages it), when it is this server's.
  known?: Workflow;
  // Whether the reader changes the channel's lists, and whether this one is featured already.
  changes: boolean;
  featured: boolean;
  people: { id: string; name: string }[];
  channels: { id: string; name: string; placeName?: string }[];
  names: Record<string, string>;
}) {
  const { t, one, known } = props;
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState<"" | "remove" | "share" | "log">("");
  const vip = useVips().ids.includes(one.workflow_id);
  const starts = one.trigger && one.trigger !== "link" ? STARTS_ON[one.trigger] : undefined;
  const Mark = starts?.[1];
  const startable = !starts;
  const address = `${one.origin || linkOrigin()}/messenger/shortcuts/${one.id}`;
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && sayDone(said));
  const details = () => broadcast({ type: "open_workflow", link: one.id, origin: one.origin ?? "" });
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: one.workflow_id, title: t("copyOf", { name: one.title }).slice(0, 70) });
    if (answer.ok) broadcast({ type: "open_tools", open: String(answer.workflow_id) });
  };
  const own = !one.origin;
  const [takeOut, asked, help, yes] = TAKE_OUT[props.list];
  type Item = [Word, () => void] | [Word, () => void, true] | null;
  const items: Item[] = [
    ...(startable ? [["wfStart", () => startListed(one)] as Item] : []),
    ...(props.list === "bookmarked" && props.changes && own && !props.featured && one.trigger === "link"
      ? [["wfFeatureTitle", () => void changeList("featured", props.channel, "add", one)] as Item] : []),
    null,
    ...(one.trigger === "link" ? [["wfCopyLink", () => copy(address, t("linkCopied"))] as Item] : []),
    ["wfSeeDetails", details],
    null,
    ...(own ? [[vip ? "vipRemove" : "vipAdd", () => void setVip(one.workflow_id, !vip, one.title)] as Item, null] : []),
    ...(own && !known?.app_id ? [["wfSeeLog", () => setAsking("log")] as Item, null] : []),
    ...(known?.can_manage ? [["wfEdit", () => broadcast({ type: "open_tools", open: one.workflow_id })] as Item] : []),
    ...(own && !known?.app_id ? [["wfDuplicate", () => void duplicate()] as Item] : []),
    null,
    ...(own ? [["wfCopyID", () => copy(one.workflow_id, t("wfIDCopied"))] as Item] : []),
    ...(own && one.trigger === "link" ? [["wfForward", () => setAsking("share")] as Item] : []),
    ...(props.changes && own ? [null, [takeOut, () => setAsking("remove"), true] as Item] : []),
  ];
  // Groups with nothing between them, or at an end, draw no line.
  const shown = items.filter((item, at) => item || (at > 0 && items[at - 1] && items.slice(at + 1).some(Boolean)));
  return (
    <div className="m-wf-listed">
      <WorkflowMark workflow={known ?? {}} size={36} />
      <button type="button" className="m-wf-listed-words" onClick={details}>
        <strong>{one.title}</strong>
        <small>{starts && Mark && <><Mark size={12} /> {t(starts[0])} · </>}{one.description}</small>
      </button>
      <span className="m-wf-listed-tools">
        {startable && (
          <button type="button" className="m-icon-button" aria-label={t("wfStart")} title={t("wfStart")} onClick={() => startListed(one)}><I.Play size={18} /></button>
        )}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
          {open && (
            <Under label={t("moreActions")} onClose={() => setOpen(false)}>
              <div role="menu">
                {shown.map((item, at) => item
                  ? <button key={at} type="button" role="menuitem" className={item[2] ? "m-danger-item" : undefined} onClick={() => (setOpen(false), item[1]())}><span>{t(item[0])}</span></button>
                  : <div key={at} className="m-menu-line" role="separator" />)}
              </div>
            </Under>
          )}
        </span>
      </span>
      {asking === "remove" && (
        <Confirm t={t} title={t(asked)} help={t(help)} yes={t(yes)} danger onClose={() => setAsking("")}
          onYes={() => (setAsking(""), void changeList(props.list, props.channel, "remove", one))} />
      )}
      {asking === "share" && (
        <KnownHere t={t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={{ trigger: {}, steps: [] }}>
          <ShareDialog workflow={known ?? { id: one.workflow_id, title: one.title, description: one.description, is_published: true, can_manage: false, created: 0, updated: 0 }}
            link={`/messenger/shortcuts/${one.id}`} say={sayDone} onClose={() => setAsking("")} />
        </KnownHere>
      )}
      {asking === "log" && (
        <ScreenBoundary t={t} over onClose={() => setAsking("")}>
          <Suspense fallback={null}>
            <RunLog t={t} language={props.language} id={one.workflow_id} names={props.names} onClose={() => setAsking("")} />
          </Suspense>
        </ScreenBoundary>
      )}
    </div>
  );
}
