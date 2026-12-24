// The line over a list open on a page of its own: its star (moving it to the
// Files tab's Starred), its name, when it was last edited (its versions), using
// it where it is a template, its workflows, sharing it, its details beside it (ⓘ) and its ⋮. In a
// conversation's tab the conversation's head stands there, and the list keeps
// sharing it and its ⋮ alone at its top.
import { act } from "../act";
import { ViewOnly } from "../AskAccess";
import { EditedAgo } from "../EditedAgo";
import { EmojiWords } from "../EmojiFace";
import { GivenDetails } from "../GivenDetails";
import { FileStar } from "../FileSections";
import * as I from "../icons";
import { openInSplit, useSplitOffered } from "../splitView";
import { setListed, useMyPref } from "../myPrefs";
import { useNameRules } from "../quick";
import { saveFile } from "../SavedFiles";
import { UseTemplate } from "../TemplateHead";
import type { Words } from "../words";
import { useList } from "./Cell";
import { ListMenu, ListWindows, type ListWhat } from "./ListMenu";
import type { ListData, ListEdits } from "./useListData";

/** Whether the reader starred a file (the Files tab's Starred), and starring it. */
export function useFileStar(id: string): [boolean, (on: boolean) => void] {
  const starred = useMyPref("starred_files").split(",").includes(id);
  return [starred, (on) => void setListed("starred_files", id, on)];
}

/** Making a file a to-do, as a file's ⋮ does. */
export const fileTodo = (t: Words, id: string, say: (text: string) => void) => void act("todos.create", { file_id: id }).then((went) => went && say(t("todoAdded")));

type HeadProps = {
  data: ListData;
  edits: ListEdits;
  // On a page of its own; else in a conversation's tab.
  alone: boolean;
  what: ListWhat;
  onWhat: (what: ListWhat) => void;
  details: boolean;
  onDetails: () => void;
  onBuild: (workflow: string) => void;
  say: (text: string) => void;
  // Open in a split view beside what was open, what closes it (✕).
  onClose?: () => void;
};

/** The list's ⋮, the same in its head and at the foot of its details. */
export function ListMenuOf(props: HeadProps) {
  const { t } = useList();
  const offered = useSplitOffered();
  const { info } = props.data;
  return (
    <ListMenu
      data={props.data}
      edits={props.edits}
      onWhat={props.onWhat}
      onDetails={() => !props.details && props.onDetails()}
      onSave={() => saveFile(t, info.id, props.say)}
      onTodo={() => fileTodo(t, info.id, props.say)}
      onSplit={props.onClose || !offered ? undefined : () => openInSplit({ kind: "given", view: `list:${info.id}` })}
    />
  );
}

/** Whether the reader may share the list, as the workspace lets lists be shared (admin › settings). */
export function useListShares(data: ListData): boolean {
  const list = useList();
  const rules = useNameRules();
  return list.writes && (data.info.access === "owner" || !(rules.listOwnerShares || data.sharing.owner_shares));
}

export function ListHead(props: HeadProps) {
  const list = useList();
  const { t } = list;
  const { info } = props.data;
  const shares = useListShares(props.data);
  // Turned to the items it put away (ListArchived.tsx), its name says so.
  const named = props.what === "archived" ? t("archivedTitle", { title: info.title || t("untitledList") }) : info.title || t("untitledList");
  const windows = <ListWindows data={props.data} edits={props.edits} what={props.what} onBuild={props.onBuild} onClose={() => props.onWhat("")} />;
  // In a split view: ☆, its name, ⋮ and ✕.
  if (props.onClose)
    return (
      <>
        <div className="m-given-head m-split-head">
          <FileStar t={t} file={info.id} name={info.title || t("untitledList")} />
          <h1 className="m-given-name"><EmojiWords text={named} /></h1>
          <span className="m-viewer-gap" />
          <ListMenuOf {...props} />
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        {windows}
      </>
    );
  if (!props.alone)
    return (
      <>
        <div className="m-canvas-top">
          {!list.writes && <ViewOnly t={t} file={info.id} levels={["write"]} />}
          <div className="m-canvas-own">
            {shares && <button type="button" className="m-outline m-small" onClick={() => props.onWhat("share")}>{t("share")}</button>}
            <ListMenuOf {...props} />
          </div>
        </div>
        {windows}
      </>
    );
  return (
    <>
      <div className="m-given-head" data-view-head="">
        <FileStar t={t} file={info.id} name={info.title || t("untitledList")} />
        <h1 className="m-given-name"><EmojiWords text={named} /></h1>
        <span className="m-viewer-gap" />
        {!list.writes && <ViewOnly t={t} file={info.id} levels={["write"]} />}
        <EditedAgo t={t} at={info.updated} by={list.named.users[info.last_editor ?? ""]} onVersions={() => props.onWhat("versions")} />
        {info.list_metadata.is_template && <UseTemplate t={t} kind="list" id={info.id} />}
        {list.writes && <button type="button" className="m-outline m-small" onClick={() => props.onWhat("workflows")}>{t("workflowWord")}</button>}
        {shares && <button type="button" className="m-outline m-small" onClick={() => props.onWhat("share")}>{t("share")}</button>}
        <button type="button" className="m-icon-button" aria-pressed={props.details} aria-label={t("fileDetailsView")} title={t("fileDetailsView")} onClick={props.onDetails}>
          <I.Info size={18} />
        </button>
        <ListMenuOf {...props} />
      </div>
      {windows}
    </>
  );
}

/** The list's details beside it (ⓘ), with sharing it and its ⋮ at their foot. */
export function ListDetails(props: HeadProps) {
  const list = useList();
  const { info } = props.data;
  const shares = useListShares(props.data);
  return (
    <GivenDetails
      t={list.t}
      language={list.language}
      kind="list"
      id={info.id}
      title={info.title}
      owner={info.user}
      created={info.created}
      me={list.me}
      names={list.named.users}
      channelName={list.named.channels}
      onShare={shares ? () => props.onWhat("share") : undefined}
      viewers={info.viewers}
      openPerson={list.openPerson}
      openChannel={list.openChannel}
      menu={<ListMenuOf {...props} />}
    />
  );
}
