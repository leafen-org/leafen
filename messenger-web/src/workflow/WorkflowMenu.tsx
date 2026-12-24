// A workflow's ⋮ menu: its link copied, it shared in a message, its ID
// copied; copied, a new one, taken out and read from a file (a submenu); who
// may do what with it, what it did, its forms' answers as a file;
// unpublished and deleted.
import { useRef, useState } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import { act, acted, sayCant } from "../act";
import { Confirm } from "../Confirm";
import * as I from "../icons";
import { MenuParts } from "../MenuParts";
import { useNameRules } from "../quick";
import { saveAsFile } from "../saveAsFile";
import { Submenu, SubmenuRow } from "../Submenu";
import { Under } from "../Under";
import { asName, type Words } from "../words";
import { makeWorkflow } from "./Builder";
import type { Definition, Workflow } from "./model";
import { ShareDialog } from "./ShareDialog";
import { Unpublish } from "./Unpublish";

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
  const address = workflow.share_link ?? workflow.link;
  const exported = () => {
    const blueprint = { title: workflow.title, description: workflow.description, definition: workflow.definition };
    saveAsFile(`${fileName(workflow.title)}.json`, JSON.stringify(blueprint, null, 2), "application/json");
  };
  const file = useRef<HTMLInputElement>(null);
  const copy = (text: string, said: string) => void copyText(text).then((copied) => copied && props.say(said));
  const answers = async () => {
    const answer = await acted("workflows.responses", { workflow_id: workflow.id });
    if (!answer.ok) return;
    if (!answer.count) return sayCant(t("wfNoAnswers"));
    if (!answer.download_url) return;
    // Written by the server as it reads them, at an address of its own.
    window.location.assign(String(answer.download_url).replace("/answers.csv?", `/${encodeURIComponent(`${fileName(workflow.title)}.csv`)}?`));
  };
  const duplicate = async () => {
    const answer = await acted("workflows.duplicate", { workflow_id: workflow.id, title: asName(t("copyOf", { name: workflow.title })).slice(0, 70) });
    if (answer.ok) props.onOpen(String(answer.workflow_id));
  };
  const read = async (from: File | undefined) => {
    if (!from) return;
    const given = await from.text().then((text) => JSON.parse(text) as { title?: string; description?: string; definition?: Definition }, () => null).catch(() => null);
    if (!given?.definition?.steps) return sayCant(t("wfNotAWorkflow"));
    const id = await makeWorkflow(given.title || t("wfUntitled"), given.definition, given.description);
    if (id) props.onOpen(id);
  };
  const row = (words: string, run: () => void, Icon?: typeof I.LinkIcon, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger-item" : undefined} onClick={() => (setOpen(false), setSub(false), run())}>
      {Icon && <Icon size={18} />}<span>{words}</span>
    </button>
  );
  // Whether anyone answers anything in it: its answers are a form's.
  const asks = JSON.stringify(workflow.definition?.steps ?? []).includes('"type":"form"');
  const go = async () => {
    setAsking("");
    if (await act("workflows.delete", { workflow_id: workflow.id })) props.onGone();
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("moreActions")} title={t("moreActions")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <Under label={t("moreActions")} onClose={() => setOpen(false)}>
          <div role="menu">
            <MenuParts t={t} menu="workflow" rows={{
              "copy-link": address && row(t("wfCopyLink"), () => copy(`${linkOrigin()}${address}`, t("linkCopied")), I.LinkIcon),
              share: address && row(t("wfShare"), () => setSharing(true), I.Forward),
              "copy-id": row(t("wfCopyID"), () => copy(workflow.id, t("wfIDCopied")), I.Copy),
              duplicate: row(t("wfDuplicate"), () => void duplicate()),
              "make-new": row(t("wfMakeNew"), () => void makeWorkflow(t("wfUntitled")).then((id) => id && props.onOpen(id))),
              "files-in-out": (
                <SubmenuRow open={sub} onOpen={() => setSub(true)} onClose={() => setSub(false)} row={<><span>{t("wfExportImport")}</span><I.CaretRight size={14} /></>}>
                  <Submenu>
                    {row(t("wfImport"), () => file.current?.click())}
                    {rules.workflowExport && row(t("wfExport"), exported)}
                  </Submenu>
                </SubmenuRow>
              ),
              permissions: props.onPermissions && row(t("wfPermissions"), props.onPermissions, I.Lock),
              log: row(t("wfLog"), props.onLog, I.Clock),
              // What the workspace lets be downloaded (admin › permissions, settings).
              answers: workflow.is_published && asks && rules.answers && row(t("wfDownloadAnswers"), () => void answers(), I.ArrowDown),
              unpublish: workflow.is_published && row(t("wfUnpublishMenu"), () => setAsking("unpublish")),
              delete: row(t("wfDelete"), () => setAsking("delete"), undefined, true),
            }} />
          </div>
        </Under>
      )}
      {sharing && address && <ShareDialog workflow={workflow} link={address} say={props.say} onClose={() => setSharing(false)} />}
      <input ref={file} type="file" accept=".json,application/json" hidden onChange={(event) => (void read(event.target.files?.[0]), (event.target.value = ""))} />
      {asking === "unpublish" && <Unpublish t={t} workflow={workflow} onClose={() => setAsking("")} onDone={props.onChanged} />}
      {asking === "delete" && (
        <Confirm t={t} title={t("wfDeleteConfirm", { name: workflow.title })} help={t("wfDeleteHelp")} yes={t("wfDelete")} danger onClose={() => setAsking("")} onYes={() => void go()} />
      )}
    </span>
  );
}
