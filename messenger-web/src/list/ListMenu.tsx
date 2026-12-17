// A list's ⋮, as Slack's: saving it for later and making it a to-do; its
// details, its link, a copy (opened at once), its versions, downloading it, a
// template of it, the items put away; and deleting it. The windows these
// open, and sharing it, are ListWindows.
import { useState } from "react";

import { act, acted } from "../act";
import { Confirm, Over } from "../Confirm";
import { GivenShare } from "../GivenShare";
import { ReadFailed } from "../FailedLine";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useRead } from "../useRead";
import type { Word } from "../words";
import { CellView, useList } from "./Cell";
import { ListVersions } from "./ListVersions";
import { ListWorkflows } from "./ListWorkflows";
import { primaryOf, type Column, type Item } from "./model";
import { readItems, type ListData, type ListEdits } from "./useListData";

/** What a list's head has open over it. */
export type ListWhat = "" | "share" | "versions" | "archived" | "delete" | "workflows";

export function ListMenu(props: { data: ListData; edits: ListEdits; onWhat: (what: ListWhat) => void; onDetails: () => void; onSave: () => void; onTodo: () => void }) {
  const list = useList();
  const { t } = list;
  const { info } = props.data;
  const [open, setOpen] = useState(false);
  const template = info.list_metadata.is_template;
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setOpen(false), run())}>
      {Icon && <Icon size={16} />}
      <span>{t(word)}</span>
    </button>
  );
  const download = async () => {
    const started = await acted("slackLists.download.start", { list_id: info.id });
    if (!started.ok) return;
    const ready = await acted("slackLists.download.get", { list_id: info.id, job_id: String(started.job_id) });
    if (ready.ok) window.location.assign(String(ready.download_url));
  };
  // Slack's copy is made at once, its items with it, and opened.
  const copy = async () => {
    const made = await acted("slackLists.create", { name: t("copyOf", { name: info.title || t("untitled") }), copy_from_list_id: info.id, include_copied_list_records: "true" });
    if (made.ok) broadcast({ type: "open_list", file: String(made.list_id) });
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("listMenu")} title={t("listMenu")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          <div className="m-menu m-canvas-menu m-list-menu" role="menu">
            {item("addToSaved", props.onSave, I.Bookmark)}
            {item("addTodo", props.onTodo, I.CheckCircle)}
            <div className="m-menu-line" role="separator" />
            {item("detailsWord", props.onDetails)}
            {item("copyListLink", () => broadcast({ type: "copy_list_link", file: info.id }))}
            {item("makeCopy", () => void copy())}
            {item("seeVersions", () => props.onWhat("versions"))}
            {item("download", () => void download())}
            {list.writes && item(template ? "notTemplate" : "makeTemplate", () => void props.edits.edit({ template: String(!template) }))}
            {item("seeArchived", () => props.onWhat("archived"))}
            {/* Without the column that tracks it, task tracking is begun here. */}
            {list.writes && !info.list_metadata.todo_mode && item("tasksOn", () => void props.edits.edit({ todo_mode: "true" }))}
            {info.access === "owner" && <div className="m-menu-line" role="separator" />}
            {info.access === "owner" && item("deleteList", () => props.onWhat("delete"), undefined, true)}
          </div>
        </>
      )}
    </span>
  );
}

/** The windows a list's head opens: sharing it, its versions, its workflows,
 * the items put away, and deleting it. */
export function ListWindows(props: { data: ListData; edits: ListEdits; what: ListWhat; onBuild: (workflow: string) => void; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const { info, sharing } = props.data;
  switch (props.what) {
    case "share":
      return <GivenShare t={t} kind="list" names={list.named.users} channelName={list.named.channels} info={{ id: info.id, owner: info.user ?? "", ...sharing }} onClose={props.onClose} />;
    case "versions":
      return <ListVersions id={info.id} onClose={props.onClose} />;
    case "workflows":
      return <ListWorkflows id={info.id} title={info.title} columns={info.list_metadata.schema} onBuild={props.onBuild} onClose={props.onClose} />;
    case "archived":
      return <Archived id={info.id} columns={info.list_metadata.schema} edits={props.edits} onClose={props.onClose} />;
    case "delete":
      return <Confirm t={t} title={t("deleteListConfirm")} help={t("deleteListHelp")} yes={t("delete")} danger onClose={props.onClose} onYes={() => (props.onClose(), void act("slackLists.delete", { list_id: info.id }))} />;
  }
  return null;
}

/** The items put away, each to be put back or deleted. */
function Archived(props: { id: string; columns: Column[]; edits: ListEdits; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const read = useRead<Item>(props.id, async () => {
    const answer = await readItems(props.id, true);
    return "why" in answer ? answer : { items: answer.items, next: "" };
  });
  const name = primaryOf(props.columns);
  return (
    <Over onClose={props.onClose}>
      <div className="m-modal m-list-archived" role="dialog" aria-label={t("seeArchived")} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{t("archivedItems")}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {read.why && <ReadFailed t={t} why={read.why} words={t("listFailed")} onRetry={read.again} />}
        <ul>
          {read.items.map((item) => (
            <li key={item.id}>
              <span className="m-cell-value">{item.cells[name.id] === undefined ? <span className="m-cell-blank">{t("untitledItem")}</span> : <CellView column={name} item={item} />}</span>
              {list.writes && <button type="button" className="m-outline m-small" onClick={() => void props.edits.archive([item.id], false).then((went) => went && read.reload())}>{t("restoreItem")}</button>}
              {list.writes && <button type="button" className="m-icon-button" aria-label={t("deleteItem")} onClick={() => void props.edits.remove([item.id]).then((went) => went && read.reload())}><I.Trash size={16} /></button>}
            </li>
          ))}
        </ul>
        {read.known && !read.why && read.items.length === 0 && <p className="m-empty">{t("noArchivedItems")}</p>}
      </div>
    </Over>
  );
}
