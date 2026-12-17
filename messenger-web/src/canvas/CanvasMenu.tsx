// A canvas's own buttons, at its top right: sharing it, and ⋮ — its link,
// sharing, a copy, a template of it, its versions, its cover, printing and
// deleting it.
import { useState } from "react";

import { act, acted } from "../act";
import { Confirm } from "../Confirm";
import { GivenShare } from "../GivenShare";
import * as I from "../icons";
import { broadcast } from "../liveBus";
import { useNameRules } from "../quick";
import type { Word, Words } from "../words";
import type { CanvasInfo } from "./CanvasPane";
import { CanvasVersions } from "./CanvasVersions";

export function CanvasMenu(props: {
  t: Words;
  language: string;
  names: Record<string, string>;
  channelName: (id: string) => string | undefined;
  info: CanvasInfo;
  access: CanvasInfo["access"];
  hasCover: boolean;
  onCover?: () => void;
  onInfo: () => void;
  onOpen: (id: string) => void;
  onThreads: () => void;
}) {
  const { t, info } = props;
  const [open, setOpen] = useState(false);
  const [what, setWhat] = useState<"" | "share" | "versions" | "delete">("");
  const writes = props.access !== "read";
  // As the workspace lets canvases be shared, printed and gone back in.
  const rules = useNameRules();
  const shares = writes && (!rules.canvasOwnerShares || props.access === "owner");
  const item = (word: Word, run: () => void, danger = false) => (
    <button type="button" role="menuitem" className={danger ? "m-danger" : undefined} onClick={() => (setOpen(false), run())}><span>{t(word)}</span></button>
  );
  const copy = async () => {
    const answer = await acted("canvases.copy", { canvas_id: info.id, title: t("copyOf", { name: info.title || t("untitled") }) });
    if (answer.ok) props.onOpen(String(answer.canvas_id));
  };
  return (
    <div className="m-canvas-own">
      {shares && <button type="button" className="m-outline m-small" onClick={() => setWhat("share")}>{t("share")}</button>}
      <span className="m-menu-holder">
        <button type="button" className="m-icon-button" aria-label={t("canvasMenu")} title={t("canvasMenu")} aria-expanded={open} onClick={() => setOpen(!open)}><I.Kebab size={18} /></button>
        {open && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
            <div className="m-menu m-canvas-menu" role="menu">
              {item("copyLink", () => broadcast({ type: "copy_canvas_link", file: info.id }))}
              {shares && item("shareCanvas", () => setWhat("share"))}
              <div className="m-menu-line" role="separator" />
              {props.onCover && item(props.hasCover ? "removeCover" : "addCoverImage", props.onCover)}
              {item("seeAllThreads", props.onThreads)}
              {rules.canvasVersions && item("seeVersions", () => setWhat("versions"))}
              {item("makeCopy", () => void copy())}
              {writes && item(info.is_template ? "notTemplate" : "makeTemplate", () => void act("canvases.setTemplate", { canvas_id: info.id, template: String(!info.is_template) }).then((went) => went && props.onInfo()))}
              {rules.canvasPrinting && item("printCanvas", () => window.print())}
              {props.access === "owner" && <div className="m-menu-line" role="separator" />}
              {props.access === "owner" && item("deleteCanvas", () => setWhat("delete"), true)}
            </div>
          </>
        )}
      </span>
      {what === "share" && <GivenShare t={t} kind="canvas" names={props.names} channelName={props.channelName} info={info} onClose={() => setWhat("")} />}
      {what === "versions" && <CanvasVersions t={t} language={props.language} names={props.names} id={info.id} writes={writes} onClose={() => setWhat("")} />}
      {what === "delete" && (
        <Confirm t={t} title={t("deleteCanvasConfirm")} help={t("deleteCanvasHelp")} yes={t("delete")} danger onClose={() => setWhat("")} onYes={() => (setWhat(""), void act("canvases.delete", { canvas_id: info.id }))} />
      )}
    </div>
  );
}
