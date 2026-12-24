// A canvas's ⋮: sharing it, its link, printing it; its details; saving it,
// making it a to-do and moving it to Starred; its threads and cover; a copy
// and a template of it; its versions, its automations, its keys and reading
// it; and deleting it. On a page of its own sharing, the details and the star
// stand in the head over it (CanvasHead). The windows these open are
// CanvasWindows.
import { useState } from "react";

import { act, acted } from "../act";
import { GivenShare } from "../GivenShare";
import { FileSectionLines } from "../FileSections";
import * as I from "../icons";
import { useFrontline } from "../guest";
import { fileTodo } from "../list/ListHead";
import { isFileSaved, saveFile } from "../SavedFiles";
import { broadcast } from "../liveBus";
import { MenuParts } from "../MenuParts";
import { useNameRules } from "../quick";
import { Submenu, SubmenuRow } from "../Submenu";
import { startFrom } from "../TemplateHead";
import { asName, type Word, type Words } from "../words";
import type { CanvasInfo, CanvasProps } from "./CanvasPane";
import { GivenDeleteAsk } from "./DeleteAsk";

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
  const rules = useNameRules(), frontline = useFrontline();
  const close = () => (setOpen(false), setUnder(""));
  const item = (word: Word, run: () => void, Icon?: typeof I.Plus, danger = false, keys = "") => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (close(), run())}>
      {Icon && <Icon size={16} />}
      <span>{t(word)}</span>
      {keys && <kbd>{keys}</kbd>}
    </button>
  );
  const copy = async () => {
    const answer = await acted("canvases.copy", { canvas_id: info.id, title: asName(t("copyOf", { name: info.title || t("untitled") })) });
    if (answer.ok) props.onOpen(String(answer.canvas_id));
  };
  return (
    <span className="m-menu-holder">
      <button type="button" className={tab ? "m-icon-button m-canvas-more" : "m-icon-button"} aria-label={t("moreOptions")} title={t("moreOptions")} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={close} />
          <div className="m-menu m-canvas-menu" role="menu">
            <MenuParts t={t} menu="given" rows={{
              share: tab && shares && item("shareCanvas", () => props.onWhat("share"), I.Forward),
              "copy-link": item("copyLink", () => broadcast({ type: "copy_canvas_link", file: info.id }), I.LinkIcon),
              print: rules.canvasPrinting && item("printCanvas", () => window.print()),
              details: tab && item("fileDetailsView", props.onDetails, I.Info),
              split: props.onSplit && item("openInSplit", props.onSplit, I.SidePane),
              save: item(isFileSaved(info.id) ? "removeFromSaved" : "addToSaved", () => saveFile(t, info.id, props.say), I.Bookmark),
              todo: item("addTodo", () => fileTodo(t, info.id, props.say), I.CheckCircle),
              "add-to-section": tab && (
                <SubmenuRow open={under === "move"} onOpen={() => setUnder("move")} onClose={() => setUnder("")} row={<><I.Folder size={16} /><span>{t("moveToSection")}</span><I.CaretRight size={14} /></>}>
                  <Submenu><FileSectionLines t={t} file={info.id} name={info.title || t("untitled")} onDone={close} /></Submenu>
                </SubmenuRow>
              ),
              threads: item("seeAllThreads", props.onThreads),
              cover: props.onCover && item(props.hasCover ? "removeCover" : "addCoverImage", props.onCover),
              start: info.is_template && !frontline && item("useTemplate", () => void startFrom(t, "canvas", info.id)),
              duplicate: item("makeCopy", () => void copy()),
              template: writes && item(info.is_template ? "notTemplate" : "makeTemplate", () => void act("canvases.setTemplate", { canvas_id: info.id, template: String(!info.is_template) }).then((went) => went && props.onInfo())),
              versions: rules.canvasVersions && item("seeVersions", () => props.onWhat("versions")),
              automations: writes && item("manageAutomations", props.onAutomations),
              accessibility: (
                <SubmenuRow open={under === "reach"} onOpen={() => setUnder("reach")} onClose={() => setUnder("")} row={<><span>{t("prefAccessibility")}</span><I.CaretRight size={14} /></>}>
                  <Submenu>
                    {item("scTitle", () => broadcast({ type: "open_shortcuts" }), undefined, false, MAC ? "⌘ /" : "Ctrl /")}
                    {props.onReading && item(props.reading ? "canvasWriteView" : "canvasReadView", props.onReading, undefined, false, MAC ? "⌘ Option R" : "Ctrl Alt R")}
                  </Submenu>
                </SubmenuRow>
              ),
              unpublish: info.is_template && Boolean(info.everyone) && shares
                && item("wfUnpublish", () => void act("canvases.access.delete", { canvas_id: info.id, everyone: "true" }).then((went) => went && props.onInfo())),
              delete: props.access === "owner" && item("deleteCanvas", () => props.onWhat("delete"), undefined, true),
            }} />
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
    return <GivenDeleteAsk t={t} kind="canvas" id={info.id} title={info.title} owner={info.owner} created={info.created} me={me} names={names} onClose={props.onClose} />;
  return null;
}
