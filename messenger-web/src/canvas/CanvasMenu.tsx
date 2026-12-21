// A canvas's ⋮, as Slack's: its link, sharing it, its details, saving it,
// making it a to-do and moving it to Starred; its cover; its threads and
// versions; a copy, a template of it, printing it; its keys and reading it;
// and deleting it. On a page of its own sharing, the details and the star
// stand in the head over it (CanvasHead). The windows these open are
// CanvasWindows.
import { useState } from "react";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import { GivenShare } from "../GivenShare";
import { FileSectionLines } from "../FileSections";
import * as I from "../icons";
import { fileTodo } from "../list/ListHead";
import { isFileSaved, saveFile } from "../SavedFiles";
import { broadcast } from "../liveBus";
import { useNameRules } from "../quick";
import { Submenu, SubmenuRow } from "../Submenu";
import type { Word, Words } from "../words";
import type { CanvasInfo, CanvasProps } from "./CanvasPane";

/** What a canvas has open over it or beside it. */
export type CanvasWhat = "" | "share" | "versions" | "delete";

export type CanvasMenuProps = {
  t: Words;
  info: CanvasInfo;
  access: CanvasInfo["access"];
  hasCover: boolean;
  onCover?: () => void;
  onInfo: () => void;
  onOpen: (id: string) => void;
  onThreads: () => void;
  onWhat: (what: CanvasWhat) => void;
  onDetails: () => void;
  onAutomations: () => void;
  // Reading it with nothing to write in, for one who may write.
  reading: boolean;
  onReading?: () => void;
  say: (text: string) => void;
  // In a conversation's tab, with no head of its own.
  tab: boolean;
  // Opens it in a split view (none where it is in one).
  onSplit?: () => void;
};

const MAC = /Mac|iPhone|iPad/.test(navigator.platform);

/** Whether the reader may share the canvas, as the workspace and its owner let it be shared. */
export function useCanvasShares(info: CanvasInfo | null, access: CanvasInfo["access"]): boolean {
  const rules = useNameRules();
  return access !== "read" && (access === "owner" || !(rules.canvasOwnerShares || info?.owner_shares));
}

export function CanvasMenu(props: CanvasMenuProps) {
  const { t, info, tab } = props;
  const [open, setOpen] = useState(false);
  const [under, setUnder] = useState<"" | "move" | "reach">("");
  const writes = props.access !== "read";
  const shares = useCanvasShares(info, props.access);
  const rules = useNameRules();
  const close = () => (setOpen(false), setUnder(""));
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false, keys = "") => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (close(), run())}>
      {Icon && <Icon size={16} />}
      <span>{t(word)}</span>
      {keys && <kbd>{keys}</kbd>}
    </button>
  );
  const line = <div className="m-menu-line" role="separator" />;
  const copy = async () => {
    const answer = await acted("canvases.copy", { canvas_id: info.id, title: t("copyOf", { name: info.title || t("untitled") }) });
    if (answer.ok) props.onOpen(String(answer.canvas_id));
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className={tab ? "m-icon-button m-canvas-more" : "m-icon-button"} aria-label={t("moreOptions")} title={t("moreOptions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-canvas-menu" role="menu">
            {item("copyLink", () => broadcast({ type: "copy_canvas_link", file: info.id }), I.LinkIcon)}
            {tab && shares && item("shareCanvas", () => props.onWhat("share"), I.Forward)}
            {tab && item("fileDetailsView", props.onDetails, I.Info)}
            {item(isFileSaved(info.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, info.id, props.say), I.Bookmark)}
            {item("addTodo", () => fileTodo(t, info.id, props.say), I.CheckCircle)}
            {tab && (
              <SubmenuRow open={under === "move"} onOpen={() => setUnder("move")} onClose={() => setUnder("")} row={<><I.Folder size={16} /><span>{t("moveToSection")}</span><I.CaretRight size={14} /></>}>
                <Submenu><FileSectionLines t={t} file={info.id} onDone={close} /></Submenu>
              </SubmenuRow>
            )}
            {line}
            {props.onCover && item(props.hasCover ? "removeCover" : "addCoverImage", props.onCover)}
            {props.onCover && line}
            {item("seeAllThreads", props.onThreads)}
            {rules.canvasVersions && item("seeVersions", () => props.onWhat("versions"))}
            {writes && item("manageAutomations", props.onAutomations)}
            {line}
            {item("makeCopy", () => void copy())}
            {writes && item(info.is_template ? "notTemplate" : "makeTemplate", () => void act("canvases.setTemplate", { canvas_id: info.id, template: String(!info.is_template) }).then((went) => went && props.onInfo()))}
            {rules.canvasPrinting && item("printCanvas", () => window.print())}
            {line}
            <SubmenuRow open={under === "reach"} onOpen={() => setUnder("reach")} onClose={() => setUnder("")} row={<><span>{t("prefAccessibility")}</span><I.CaretRight size={14} /></>}>
              <Submenu>
                {item("scTitle", () => broadcast({ type: "open_shortcuts" }), undefined, false, MAC ? "⌘ /" : "Ctrl /")}
                {props.onReading && item(props.reading ? "canvasWriteView" : "canvasReadView", props.onReading, undefined, false, MAC ? "⌘ Option R" : "Ctrl Alt R")}
              </Submenu>
            </SubmenuRow>
            {props.onSplit && line}
            {props.onSplit && item("openInSplit", props.onSplit, I.SidePane)}
            {props.access === "owner" && line}
            {props.access === "owner" && item("deleteCanvas", () => props.onWhat("delete"), undefined, true)}
          </div>
        </>
      )}
    </span>
  );
}

/** The windows a canvas's menu and head open over it: sharing and deleting it. */
export function CanvasWindows(props: { canvas: CanvasProps; what: CanvasWhat; info: CanvasInfo; onClose: () => void }) {
  const { info, canvas } = props;
  const { t, names, me, channelName, link, workspace, say } = canvas;
  if (props.what === "share") return <GivenShare t={t} kind="canvas" {...{ names, me, channelName, link, workspace, say }} info={info} onClose={props.onClose} />;
  if (props.what === "delete")
    return <Confirm t={t} title={t("deleteCanvasConfirm")} help={t("deleteCanvasHelp")} yes={t("delete")} danger onClose={props.onClose} onYes={() => (props.onClose(), void act("canvases.delete", { canvas_id: info.id }))} />;
  return null;
}
