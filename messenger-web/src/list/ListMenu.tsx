// A list's ⋮, as Slack's: saving it for later and making it a to-do; its
// details, its link, a copy (opened at once), its versions, downloading it (its window), a
// template of it, the items put away (the list turned to them, ListArchived.tsx); and deleting it.
// The windows these open, and sharing it, are ListWindows.
import { useState } from "react";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import { GivenShare } from "../GivenShare";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { isFileSaved } from "../SavedFiles";
import type { Word } from "../words";
import { useList } from "./Cell";
import { ListDownload } from "./ListDownload";
import { ListVersions } from "./ListVersions";
import { ListWorkflows } from "./ListWorkflows";
import type { ListData, ListEdits } from "./useListData";

/** What a list's head has open over it. */
export type ListWhat = "" | "share" | "versions" | "archived" | "delete" | "workflows" | "download";

export function ListMenu(props: { data: ListData; edits: ListEdits; onWhat: (what: ListWhat) => void; onDetails: () => void; onSave: () => void; onTodo: () => void; onSplit?: () => void }) {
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
            {item(isFileSaved(props.data.info.id) ? "removeFromSaved" : "addToSaved", props.onSave, I.Bookmark)}
            {item("addTodo", props.onTodo, I.CheckCircle)}
            <div className="m-menu-line" role="separator" />
            {item("detailsWord", props.onDetails)}
            {item("copyListLink", () => broadcast({ type: "copy_list_link", file: info.id }))}
            {item("makeCopy", () => void copy())}
            {item("seeVersions", () => props.onWhat("versions"))}
            {item("download", () => props.onWhat("download"))}
            {list.writes && item(template ? "notTemplate" : "makeTemplate", () => void props.edits.edit({ template: String(!template) }))}
            {item("seeArchived", () => props.onWhat("archived"))}
            {/* Without the column that tracks it, task tracking is begun here. */}
            {list.writes && !info.list_metadata.todo_mode && item("tasksOn", () => void props.edits.edit({ todo_mode: "true" }))}
            {/* Slack's own part, its mark before it. */}
            {props.onSplit && <div className="m-menu-line" role="separator" />}
            {props.onSplit && item("openInSplit", props.onSplit, I.SidePane)}
            {info.access === "owner" && <div className="m-menu-line" role="separator" />}
            {info.access === "owner" && item("deleteList", () => props.onWhat("delete"), undefined, true)}
          </div>
        </>
      )}
    </span>
  );
}

/** The windows a list's head opens: sharing it, its versions, its workflows,
 * and deleting it. */
export function ListWindows(props: { data: ListData; edits: ListEdits; what: ListWhat; onBuild: (workflow: string) => void; onClose: () => void }) {
  const list = useList();
  const { t } = list;
  const { info, sharing } = props.data;
  switch (props.what) {
    case "share":
      return (
        <GivenShare
          {...{ t, me: list.me, link: list.link, workspace: list.workspace, say: list.say }}
          kind="list"
          names={list.named.users}
          channelName={list.named.channels}
          info={{ id: info.id, title: info.title, owner: info.user ?? "", ...sharing }}
          onClose={props.onClose}
        />
      );
    case "versions":
      return <ListVersions id={info.id} onClose={props.onClose} />;
    case "workflows":
      return <ListWorkflows id={info.id} title={info.title} columns={info.list_metadata.schema} onBuild={props.onBuild} onClose={props.onClose} />;
    case "download":
      return <ListDownload id={info.id} title={info.title} onClose={props.onClose} />;
    case "delete":
      return <Confirm t={t} title={t("deleteListConfirm")} help={t("deleteListHelp")} yes={t("delete")} danger onClose={props.onClose} onYes={() => (props.onClose(), void act("slackLists.delete", { list_id: info.id }))} />;
  }
  return null;
}
