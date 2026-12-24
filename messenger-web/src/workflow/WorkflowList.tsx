// The workflows page's lists: all of them — templates to begin with folded
// above, then every workflow one may use by kind and order — and those one
// manages, by whether published and when edited; each line's start and its ⋮.
import { useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useMakesWorkflows } from "../guest";
import { useNameRules } from "../quick";
import { ReadEnd } from "../ReadEnd";
import { saveAsFile } from "../saveAsFile";
import { MenuParts } from "../MenuParts";
import { Under } from "../Under";
import type { Read } from "../useRead";
import { setVip, useVips } from "../vips";
import { asName, type Word, type Words } from "../words";
import { aboutWorkflow } from "./aboutWorkflow";
import { KnownHere } from "./context";
import type { Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { TEMPLATES, type Spec } from "./starters";
import { TemplateSetup } from "./TemplateSetup";
import { StartsOn } from "./StartsOn";
import { Unpublish } from "./Unpublish";
import { WorkflowMark } from "./WorkflowMark";

type Shared = {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
};

// What starts each, by its kind.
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
  // Neither a guest nor a frontline member is offered a workflow to build (guest.ts).
  const makes = useMakesWorkflows();
  // A template being set up: what it does, then its steps.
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
      {!props.mine && makes && (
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
          {makes && <button type="button" className="m-green" onClick={props.onNew}>{t("wfMakeOne")}</button>}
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
  const address = workflow.share_link ?? workflow.link, code = address?.split("/").at(-1);
  const startable = workflow.is_published && workflow.trigger === "link";
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && props.say(said));
  const exported = async () => {
    const answer = await acted("workflows.info", { workflow_id: workflow.id });
    if (!answer.ok) return;
    const whole = answer.workflow as Workflow;
    saveAsFile(`${whole.title.replace(/[\\/:*?"<>|]+/g, " ").trim() || "workflow"}.json`, JSON.stringify({ title: whole.title, description: whole.description, definition: whole.definition }, null, 2), "application/json");
  };
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: workflow.id, title: asName(t("copyOf", { name: workflow.title })).slice(0, 70) });
    if (answer.ok) props.onOpen(String(answer.workflow_id));
  };
  const manages = workflow.can_manage;
  const vip = useVips().ids.includes(workflow.id);
  const row = (word: Word, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-item" : undefined} onClick={() => (setOpen(false), run())}><span>{t(word)}</span></button>
  );
  const go = async () => {
    setAsking("");
    if (await act("workflows.delete", { workflow_id: workflow.id })) broadcast({ type: "workflows_changed" });
  };
  return (
    <div className="m-wf-line">
      <WorkflowMark workflow={workflow} size={36} />
      <button type="button" onClick={() => (manages ? props.onOpen(workflow.id) : code && broadcast({ type: "open_workflow", link: code }))}>
        <strong>{workflow.title}{!workflow.is_published && <span className="m-bot-word">{t(workflow.trigger_fixed ? "wfUnpublishedKind" : "wfNotPublished")}</span>}</strong>
        <small><StartsOn t={t} trigger={workflow.trigger} then={aboutWorkflow(t, workflow)} /></small>
      </button>
      <span className="m-wf-line-tools">
        {props.mine ? manages && <button type="button" className="m-icon-button" aria-label={t("wfEdit")} title={t("wfEdit")} onClick={() => props.onOpen(workflow.id)}><I.Edit size={16} /></button>
          : startable && <button type="button" className="m-icon-button" aria-label={t("wfStart")} title={t("wfStart")} onClick={() => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })}><I.Play size={16} /></button>}
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={16} /></button>
          {open && (
            <Under label={t("moreActions")} onClose={() => setOpen(false)}>
              <div role="menu">
                <MenuParts t={t} menu="workflow" rows={{
                  start: startable && row("wfStart", () => broadcast({ type: "start_workflow", workflow: workflow.id, title: workflow.title })),
                  "copy-link": code && row("wfCopyLink", () => copy(`${linkOrigin()}${address}`, t("linkCopied"))),
                  share: code && row("wfForward", () => setAsking("share")),
                  "copy-id": row("wfCopyID", () => copy(workflow.id, t("wfIDCopied"))),
                  details: code && row("wfSeeDetails", () => broadcast({ type: "open_workflow_details", workflow: workflow.id })),
                  // What a workflow on the VIP list posts is heard of first.
                  vip: row(vip ? "vipRemove" : "vipAdd", () => void setVip(workflow.id, !vip, workflow.title)),
                  edit: manages && row("wfEdit", () => props.onOpen(workflow.id)),
                  duplicate: !workflow.app_id && row("wfDuplicate", () => void duplicate()),
                  "files-in-out": manages && rules.workflowExport && row("wfExport", () => void exported()),
                  log: !workflow.app_id && row("wfSeeLog", () => props.onLog(workflow.id)),
                  unpublish: manages && workflow.is_published && row("wfUnpublishMenu", () => setAsking("unpublish")),
                  delete: manages && row("wfDelete", () => setAsking("delete"), true),
                }} />
              </div>
            </Under>
          )}
        </span>
      </span>
      {asking === "share" && address && (
        <KnownHere t={t} language={props.language} people={props.people} names={props.names} channels={props.channels} definition={{ trigger: {}, steps: [] }}>
          <ShareDialog workflow={workflow} link={address} say={props.say} onClose={() => setAsking("")} />
        </KnownHere>
      )}
      {asking === "unpublish" && <Unpublish t={t} workflow={workflow} onClose={() => setAsking("")} />}
      {asking === "delete" && (
        <Confirm t={t} title={t("wfDeleteConfirm", { name: workflow.title })} help={t("wfDeleteHelp")} yes={t("wfDelete")} danger onClose={() => setAsking("")} onYes={() => void go()} />
      )}
    </div>
  );
}
