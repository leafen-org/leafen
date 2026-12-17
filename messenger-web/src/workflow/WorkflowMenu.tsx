// A workflow's ⋮ menu, as Slack's: its link copied, it shared in a message,
// its ID copied; who may do what with it, what it did, its forms' answers as
// a file; copied, a new one, taken out and read from a file (a submenu);
// unpublished and deleted.
import { useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { useNameRules } from "../quick";
import { Submenu, SubmenuRow } from "../Submenu";
import { Under } from "../Under";
import type { Words } from "../words";
import { makeWorkflow } from "./Builder";
import type { Definition, Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";

/** Saves words as a file of the reader's. */
export function saveFile(name: string, words: string, type: string) {
  const url = URL.createObjectURL(new Blob([words], { type }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 10000);
}

const fileName = (title: string) => title.replace(/[\\/:*?"<>|]+/g, " ").trim() || "workflow";

export function WorkflowMenu(props: {
  t: Words;
  workflow: Workflow;
  say: (text: string) => void;
  onPermissions?: () => void;
  onLog: () => void;
  onOpen: (id: string) => void;
  onGone: () => void;
  onChanged: () => void;
}) {
  const { t, workflow } = props;
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState<"" | "unpublish" | "delete">("");
  const [sub, setSub] = useState(false);
  const [sharing, setSharing] = useState(false);
  const rules = useNameRules();
  const exported = () => {
    const blueprint = { title: workflow.title, description: workflow.description, definition: workflow.definition };
    saveFile(`${fileName(workflow.title)}.json`, JSON.stringify(blueprint, null, 2), "application/json");
  };
  const file = useRef<HTMLInputElement>(null);
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && props.say(said));
  const answers = async () => {
    const answer = await acted("workflows.responses", { workflow_id: workflow.id });
    if (!answer.ok) return;
    if (!answer.count) return props.say(t("wfNoAnswers"));
    if (!answer.download_url) return;
    // Written by the server as it reads them, at an address of its own.
    window.location.assign(String(answer.download_url).replace("/answers.csv?", `/${encodeURIComponent(`${fileName(workflow.title)}.csv`)}?`));
  };
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: workflow.id, title: t("copyOf", { name: workflow.title }).slice(0, 70) });
    if (answer.ok) props.onOpen(String(answer.workflow_id));
  };
  const read = async (from: File | undefined) => {
    if (!from) return;
    const given = await from.text().then((text) => JSON.parse(text) as { title?: string; description?: string; definition?: Definition }, () => null).catch(() => null);
    if (!given?.definition?.steps) return props.say(t("wfNotAWorkflow"));
    const id = await makeWorkflow(given.title || t("wfUntitled"), given.definition, given.description);
    if (id) props.onOpen(id);
  };
  type Item = [string, () => void] | [string, () => void, true] | "files" | null;
  const items: Item[] = [
    ...(workflow.link ? [[t("wfCopyLink"), () => copy(`${linkOrigin()}${workflow.link}`, t("linkCopied"))] as Item, [t("wfShare"), () => setSharing(true)] as Item] : []),
    [t("wfCopyID"), () => copy(workflow.id, t("wfIDCopied"))],
    null,
    ...(props.onPermissions ? [[t("wfPermissions"), props.onPermissions] as Item] : []),
    [t("wfLog"), props.onLog],
    // What the workspace lets be downloaded and exported (admin › permissions, settings).
    ...(workflow.is_published && rules.answers ? [[t("wfDownloadAnswers"), () => void answers()] as Item] : []),
    null,
    [t("wfDuplicate"), () => void duplicate()],
    [t("wfMakeNew"), () => void makeWorkflow(t("wfUntitled"), undefined, t("wfNewAbout")).then((id) => id && props.onOpen(id))],
    "files",
    null,
    ...(workflow.is_published ? [[t("wfUnpublishMenu"), () => setAsking("unpublish")] as Item] : []),
    [t("wfDelete"), () => setAsking("delete"), true],
  ];
  const row = (item: [string, () => void] | [string, () => void, true], at: number | string) => (
    <button key={at} type="button" role="menuitem" className={item[2] ? "m-danger-item" : undefined} onClick={() => (setOpen(false), setSub(false), item[1]())}><span>{item[0]}</span></button>
  );
  const go = async () => {
    const what = asking;
    setAsking("");
    if (!(await act(`workflows.${what}`, { workflow_id: workflow.id }))) return;
    if (what === "delete") props.onGone();
    else props.onChanged();
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <Under label={t("moreActions")} onClose={() => setOpen(false)}>
          <div role="menu">
            {items.map((item, at) => item === "files" ? (
              <SubmenuRow key={at} open={sub} onOpen={() => setSub(true)} onClose={() => setSub(false)} row={<><span>{t("wfExportImport")}</span><I.CaretRight size={14} /></>}>
                <Submenu className="m-submenu-left">
                  {row([t("wfImport"), () => file.current?.click()], "import")}
                  {rules.workflowExport && row([t("wfExport"), exported], "export")}
                </Submenu>
              </SubmenuRow>
            ) : item ? row(item, at) : <div key={at} className="m-menu-line" role="separator" />)}
          </div>
        </Under>
      )}
      {sharing && workflow.link && <ShareDialog workflow={workflow} link={workflow.link} say={props.say} onClose={() => setSharing(false)} />}
      <input ref={file} type="file" accept=".json,application/json" hidden onChange={(event) => (void read(event.target.files?.[0]), (event.target.value = ""))} />
      {asking && (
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
    </span>
  );
}
