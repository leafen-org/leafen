// The workflows page's lists, as Slack's: all of them — templates to begin
// with folded above, then every workflow one may use by kind and order — and
// those one manages, by whether published and when edited; each line's
// start and its ⋮.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useNameRules } from "../quick";
import { ReadEnd } from "../ReadEnd";
import { saveAsFile } from "../saveAsFile";
import { Under } from "../Under";
import type { Read } from "../useRead";
import { setVip, useVips } from "../vips";
import type { Word, Words } from "../words";
import { KnownHere } from "./context";
import type { Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { TEMPLATES, type Spec } from "./starters";
import { TemplateSetup } from "./TemplateSetup";
import { WorkflowMark } from "./WorkflowMark";

type Shared = {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
};

// What starts each, by Slack's kinds of them.
const KINDS: [string, Word, string[]][] = [
  ["", "wfAllKinds", []], ["link", "wfKindShortcut", ["link"]], ["event", "wfKindEvent", ["reaction", "keyword", "joined", "list_item"]],
  ["schedule", "wfKindScheduled", ["schedule"]], ["webhook", "wfKindWebhook", ["webhook"]],
];
const STATES: [string, Word][] = [["", "all"], ["published", "wfIsPublished"], ["unpublished", "wfUnpublishedKind"]];
const ORDERS: Record<"all" | "mine", [string, Word][]> = {
  all: [["relevant", "wfMostRelevant"], ["az", "wfAToZ"], ["za", "wfZToA"]],
  mine: [["newest", "wfEditedNewest"], ["oldest", "wfEditedOldest"]],
};

/** A button that opens its menu of choices, the chosen one ticked. */
function Pick(props: { label: string; choices: [string, Word][]; value: string; t: Words; onPick: (value: string) => void }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-outline m-small" aria-expanded={open} onClick={() => setOpen(!open)}>{props.label} <I.Caret size={10} /></button>
      {open && (
        <Under label={props.label} onClose={() => setOpen(false)}>
          <div role="menu">
            {props.choices.map(([value, word]) => (
              <button key={value} type="button" role="menuitemradio" aria-checked={props.value === value} onClick={() => (setOpen(false), props.onPick(value))}>
                <span className="m-menu-check">{props.value === value && <I.Check size={14} />}</span><span className="m-menu-words">{props.t(word)}</span>
              </button>
            ))}
          </div>
        </Under>
      )}
    </span>
  );
}

export function WorkflowCards(props: Shared & {
  read: Read<Workflow>;
  mine: boolean;
  // The workspace's name, the list says none of its are made yet.
  place: string;
  onOpen: (id: string) => void;
  onLog: (id: string) => void;
  onNew: () => void;
  onTemplates: () => void;
  // The workflows one manages, from a template's "자동화".
  onManage: () => void;
}) {
  const { t, read } = props;
  // A template being set up, as Slack's: what it does, then its steps.
  const [setting, setSetting] = useState<Spec | null>(null);
  const [find, setFind] = useState("");
  const [kind, setKind] = useState("");
  const [order, setOrder] = useState(props.mine ? "newest" : "relevant");
  const [folded, setFolded] = useState(false);
  const wanted = find.trim().toLowerCase();
  const kinds = KINDS.find(([one]) => one === kind)?.[2] ?? [];
  const shown = read.items
    .filter((one) => (props.mine ? one.can_manage : one.is_published || one.can_manage))
    .filter((one) => `${one.title} ${one.description}`.toLowerCase().includes(wanted))
    .filter((one) => (props.mine ? !kind || (kind === "published") === one.is_published : kinds.length === 0 || kinds.includes(one.trigger ?? "")))
    .sort((a, b) => {
      if (order === "az" || order === "za") return a.title.localeCompare(b.title, props.language) * (order === "az" ? 1 : -1);
      return order === "oldest" ? a.updated - b.updated : b.updated - a.updated;
    });
  const choices = props.mine ? STATES : KINDS.map(([one, word]) => [one, word] as [string, Word]);
  const chosen = choices.find(([one]) => one === kind)?.[1] ?? choices[0]![1];
  const orders = ORDERS[props.mine ? "mine" : "all"];
  const none = read.known && !read.left && !read.why && read.items.every((one) => !one.is_published && !one.can_manage);
  return (
    <div className="m-wf-list">
      <label className="m-wf-find"><I.Search size={16} /><input value={find} placeholder={t(props.mine ? "wfFindMine" : "wfFindAll")} onChange={(event) => setFind(event.target.value)} /></label>
      {!props.mine && (
        <section className="m-wf-strip" aria-label={t("wfTemplates")}>
          <div className="m-wf-strip-head">
            <button type="button" className="m-plain" aria-expanded={!folded} onClick={() => setFolded(!folded)}><I.Caret size={10} /> {t("wfTemplates")}</button>
            <button type="button" className="m-link-button" onClick={props.onTemplates}>{t("wfSeeAll")}</button>
          </div>
          {!folded && (
            <div className="m-list-template-cards m-wf-templates">
              {TEMPLATES.slice(0, 3).map((one) => (
                <button key={one.key} type="button" onClick={() => setSetting(one)}>
                  <I.Workflow size={24} /><strong>{t(one.title)}</strong><small>{t(one.about)}</small>
                </button>
              ))}
            </div>
          )}
          {setting && <TemplateSetup {...props} spec={setting} onClose={() => setSetting(null)} onOpen={(id) => (setSetting(null), props.onOpen(id))} onManage={() => (setSetting(null), props.onManage())} />}
        </section>
      )}
      {none ? (
        <div className="m-wf-none">
          <I.Workflow size={36} />
          <p>{t("wfNoneYetIn", { place: props.place })}</p>
          <button type="button" className="m-green" onClick={props.onNew}>{t("wfMakeOne")}</button>
        </div>
      ) : (
        <>
          <div className="m-wf-sorts">
            <Pick t={t} label={t(chosen)} choices={choices} value={kind} onPick={setKind} />
            <Pick t={t} label={t(orders.find(([one]) => one === order)?.[1] ?? orders[0]![1])} choices={orders} value={order} onPick={setOrder} />
          </div>
          {shown.map((one) => <Line key={one.id} {...props} workflow={one} />)}
          <ReadEnd t={t} read={read} words={t("workflowsFailed")} />
        </>
      )}
    </div>
  );
}

function Line(props: Shared & { workflow: Workflow; mine: boolean; onOpen: (id: string) => void; onLog: (id: string) => void }) {
  const { t, workflow } = props;
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState<"" | "unpublish" | "delete" | "share">("");
  const rules = useNameRules();
  const code = workflow.link?.split("/").at(-1);
  const startable = workflow.is_published && workflow.trigger === "link";
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && props.say(said));
  const exported = async () => {
    const answer = await acted("workflows.info", { workflow_id: workflow.id });
    if (!answer.ok) return;
    const whole = answer.workflow as Workflow;
    saveAsFile(`${whole.title.replace(/[\\/:*?"<>|]+/g, " ").trim() || "workflow"}.json`, JSON.stringify({ title: whole.title, description: whole.description, definition: whole.definition }, null, 2), "application/json");
  };
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: workflow.id, title: t("copyOf", { name: workflow.title }).slice(0, 70) });
    if (answer.ok) props.onOpen(String(answer.workflow_id));
  };
  const manages = workflow.can_manage;
  const vip = useVips().ids.includes(workflow.id);
  // Slack's ⋮ of a line, in its groups.
  const items: ([Word, () => void] | [Word, () => void, true] | null)[] = [
    ...(startable ? [["wfStart", () => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })] as [Word, () => void], null] : []),
    ...(code ? [["wfCopyLink", () => copy(`${linkOrigin()}${workflow.link}`, t("linkCopied"))] as [Word, () => void], ["wfSeeDetails", () => broadcast({ type: "open_workflow", link: code })] as [Word, () => void], null] : []),
    // Slack's VIPs take workflows: what they post is heard of first.
    [vip ? "vipRemove" : "vipAdd", () => void setVip(workflow.id, !vip, workflow.title)], null,
    ...(workflow.app_id ? [] : [["wfSeeLog", () => props.onLog(workflow.id)] as [Word, () => void], null]),
    ...(manages ? [["wfEdit", () => props.onOpen(workflow.id)] as [Word, () => void]] : []),
    ...(manages && workflow.is_published ? [["wfUnpublishMenu", () => setAsking("unpublish")] as [Word, () => void]] : []),
    ...(workflow.app_id ? [] : [["wfDuplicate", () => void duplicate()] as [Word, () => void], null]),
    ...(manages && rules.workflowExport ? [["wfExport", () => void exported()] as [Word, () => void], null] : []),
    ["wfCopyID", () => copy(workflow.id, t("wfIDCopied"))],
    ...(code ? [["wfForward", () => setAsking("share")] as [Word, () => void]] : []),
    ...(manages ? [null, ["wfDelete", () => setAsking("delete"), true] as [Word, () => void, true]] : []),
  ];
  const go = async () => {
    const what = asking;
    setAsking("");
    if (await act(`workflows.${what}`, { workflow_id: workflow.id })) broadcast({ type: "workflows_changed" });
  };
  return (
    <div className="m-wf-line">
      <WorkflowMark workflow={workflow} size={36} />
      <button type="button" onClick={() => (manages ? props.onOpen(workflow.id) : code && broadcast({ type: "open_workflow", link: code }))}>
        <strong>{workflow.title}</strong>
        <small>{workflow.description}</small>
      </button>
      <span className="m-wf-line-tools">
        {props.mine ? manages && <button type="button" className="m-icon-button" aria-label={t("wfEdit")} title={t("wfEdit")} onClick={() => props.onOpen(workflow.id)}><I.Edit size={16} /></button>
          : startable && <button type="button" className="m-icon-button" aria-label={t("wfStart")} title={t("wfStart")} onClick={() => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })}><I.Play size={16} /></button>}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={16} /></button>
          {open && (
            <Under label={t("moreActions")} onClose={() => setOpen(false)}>
              <div role="menu">
                {items.map((item, at) => item
                  ? <button key={at} type="button" role="menuitem" className={item[2] ? "m-danger-item" : undefined} onClick={() => (setOpen(false), item[1]())}><span>{t(item[0])}</span></button>
                  : <div key={at} className="m-menu-line" role="separator" />)}
              </div>
            </Under>
          )}
        </span>
      </span>
      {asking === "share" && workflow.link && (
        <KnownHere t={t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={{ trigger: {}, steps: [] }}>
          <ShareDialog workflow={workflow} link={workflow.link} say={props.say} onClose={() => setAsking("")} />
        </KnownHere>
      )}
      {(asking === "unpublish" || asking === "delete") && (
        <Confirm
          t={t}
          title={t(asking === "delete" ? "wfDeleteConfirm" : "wfUnpublishConfirm", { name: workflow.title })}
          help={t(asking === "delete" ? "wfDeleteHelp" : "wfUnpublishHelp")}
          yes={t(asking === "delete" ? "wfDelete" : "wfUnpublish")}
          danger={asking === "delete"}
          onClose={() => setAsking("")}
          onYes={() => void go()}
        />
      )}
    </div>
  );
}
