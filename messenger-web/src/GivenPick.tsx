// Picking a canvas or a list the reader may open — to put in another as a
// card, or at a conversation's top — by its title, or starting from a
// template. At a conversation's top ("tab", Slack's "탭 추가") both are listed,
// and what makes a new one stands at its foot.
import { useState, type ReactNode } from "react";

import { callMethod } from "./api";
import { Over } from "./Confirm";
import { EmojiWords } from "./EmojiFace";
import * as I from "./icons";
import { ReadEnd } from "./ReadEnd";
import { useSoon } from "./readFiles";
import { useRead } from "./useRead";
import type { Words } from "./words";

type Listed = { id: string; title?: string; user?: string; filetype?: string };

export function GivenPick(props: {
  t: Words; names: Record<string, string>; except?: string; kind?: "canvas" | "list" | "tab"; templates?: boolean; title?: string; foot?: ReactNode;
  // The one picked so far, where a press picks one and the foot's button adds it.
  chosen?: string;
  // What its search says, and its own look, where its window is another's (리스트에 추가).
  placeholder?: string;
  look?: string;
  onClose: () => void; onPick: (id: string, kind: "canvas" | "list") => void;
}) {
  const { t, kind = "canvas" } = props;
  const [find, setFind] = useState("");
  const asked = useSoon(find.trim());
  const read = useRead<Listed>(`${kind}|${props.templates ? "templates" : "all"}|${asked}`, async (cursor) => {
    const page = Number(cursor || 1);
    const answer = await callMethod("files.list", { types: kind === "tab" ? "canvas,list" : kind, count: "50", page: String(page), query: asked, ...(props.templates ? { templates: "true" } : {}) });
    if (!answer.ok) return { why: answer.error };
    const files = (answer.files as Listed[]) ?? [];
    return { items: files, next: files.length === 50 ? String(page + 1) : "" };
  });
  const title = props.title ?? t("addCanvasCard");
  const shown = read.items.filter((one) => one.id !== props.except);
  return (
    <Over onClose={props.onClose}>
      <div className={`m-modal m-canvas-pick${props.look ? ` ${props.look}` : ""}`} role="dialog" aria-label={title} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{title}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={props.onClose}><I.Close size={18} /></button>
        </div>
        <label className="m-dms-find m-files-find">
          <I.Search size={14} />
          <input autoFocus value={find} placeholder={props.placeholder ?? t(kind === "tab" ? "searchFiles" : kind === "list" ? "searchLists" : "searchCanvases")} onChange={(event) => setFind(event.target.value)} />
        </label>
        <div className="m-canvas-pick-list" role="listbox">
          {shown.map((one) => (
            <button key={one.id} type="button" role="option" aria-selected={props.chosen === one.id} className="m-files-line"
              onClick={() => props.onPick(one.id, kind === "list" || one.filetype === "list" ? "list" : "canvas")}>
              <span className="m-file-mark">{kind === "list" || one.filetype === "list" ? <I.ListTable size={18} /> : <I.Canvas size={18} />}</span>
              <span className="m-attached-words">
                <strong><EmojiWords text={one.title || t("untitled")} /></strong>
                <small>{props.names[one.user ?? ""] ?? ""}</small>
              </span>
            </button>
          ))}
          <ReadEnd t={t} read={read} words={t(props.templates ? "templatesFailed" : kind === "tab" ? "filesFailed" : kind === "list" ? "listsFailed" : "canvasesFailed")} />
          {read.known && !read.left && !read.why && shown.length === 0 && <p className="m-empty">{t(props.templates ? "noTemplates" : kind === "tab" ? "noFilesShown" : kind === "list" ? "noLists" : "noCanvases")}</p>}
        </div>
        {props.foot && <div className="m-canvas-pick-foot">{props.foot}</div>}
      </div>
    </Over>
  );
}
