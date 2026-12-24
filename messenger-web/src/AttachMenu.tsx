// The box's "+": a file there is already, picked and put in (FileAttach.tsx),
// words made a snippet, a workflow's link, and files of this computer. A
// workflow goes by its link, where the caret was, its card under the words
// (GivenInBox.tsx); a file goes in the box as one put up, a canvas or a list as
// its card, its link after the words once they are sent.
import { linkOrigin } from "@leafen/shared-web/serverOrigin";
import { useRef, useState, type RefObject } from "react";

import { canvasPath, listPath, teamHere } from "./address";
import { caretToEnd } from "./boxWords";
import { choose, ensureLines, escapeHTML } from "./editing";
import { FileAttach } from "./FileAttach";
import { GIVEN_KINDS } from "./fileKinds";
import * as I from "./icons";
import type { Filed } from "./readFiles";
import { insertChip, linkChip } from "./simpleLink";
import { Under } from "./Under";
import type { useAttachments } from "./useAttachments";
import type { Words } from "./words";
import { WorkflowPick } from "./workflow/WorkflowPick";

export function AttachMenu(props: {
  t: Words; language: string; names: Record<string, string>; me: string; box: RefObject<HTMLDivElement | null>; attach: Pick<ReturnType<typeof useAttachments>, "add" | "pick">;
  // A canvas or a list put in stands as its card alone (GivenInBox.tsx), its link going after the words; else it is
  // put in them.
  asCards?: boolean;
  onSnippet?: () => void;
  // Files alone, as a message edited in place takes.
  filesOnly?: boolean;
  // What was put in the words is there to be kept.
  onPut: () => void;
}) {
  const { t, box, attach } = props;
  const [open, setOpen] = useState<"" | "menu" | "file" | "workflow">("");
  const input = useRef<HTMLInputElement>(null);
  // Where the caret was as the menu was opened, none for the words' end.
  const caret = useRef<Range | null>(null);
  const toggle = () => {
    const selection = window.getSelection();
    caret.current = selection?.rangeCount && box.current?.contains(selection.anchorNode) ? selection.getRangeAt(0).cloneRange() : null;
    setOpen(open ? "" : "menu");
  };
  // Back in the box, where writing goes on.
  const back = () => {
    const words = box.current;
    if (!words) return null;
    words.focus();
    ensureLines(words);
    if (caret.current && words.contains(caret.current.startContainer)) choose(caret.current);
    else caretToEnd(words);
    return words;
  };
  const putLink = (html: string, chip: boolean) => {
    const words = back();
    if (!words) return;
    if (chip) insertChip(words, html);
    else document.execCommand("insertHTML", false, html);
    props.onPut();
  };
  const putFile = (file: Filed) => {
    const given = GIVEN_KINDS[file.mimetype];
    if (!given || props.asCards) return attach.pick(file, given), void back();
    const link = `${linkOrigin()}${(given === "list" ? listPath : canvasPath)(teamHere(), file.id)}`;
    putLink(linkChip(link, file.title || t(given === "list" ? "untitledList" : "untitled")), true);
  };
  const row = (Icon: typeof I.Files, word: string, run: () => void, keys?: string) => (
    <button type="button" role="menuitem" onClick={run}><Icon size={18} /><span>{word}</span>{keys && <kbd>{keys}</kbd>}</button>
  );
  const upload = () => (setOpen(""), input.current?.click());
  return (
    <span className="m-menu-holder">
      <button type="button" className="m-icon-button" aria-label={t("attach")} title={t("attach")} aria-expanded={open === "menu"} onMouseDown={(event) => event.preventDefault()} onClick={toggle}>
        {open === "menu" ? <I.Close size={18} /> : <I.Plus size={18} />}
      </button>
      <input ref={input} type="file" multiple hidden onChange={(event) => (attach.add([...(event.target.files ?? [])]), (event.target.value = ""))} />
      {open === "menu" && (
        <Under label={t("attach")} role="menu" over className="m-attach-menu" onClose={() => setOpen("")}>
          {row(I.Files, t("fileWord"), () => setOpen("file"))}
          {props.onSnippet && row(I.CodeBlock, t("snippetText"), () => (setOpen(""), props.onSnippet?.()), "⌘⇧Enter")}
          {!props.filesOnly && row(I.Workflow, t("workflowWord"), () => setOpen("workflow"))}
          {row(I.Computer, t("uploadFromComputer"), upload)}
        </Under>
      )}
      {open === "file" && <FileAttach t={t} language={props.language} names={props.names} me={props.me} onClose={() => setOpen("")} onPick={putFile} onUpload={upload} />}
      {open === "workflow" && <WorkflowPick t={t} title="attachWorkflow" yes="insertWord" onClose={() => setOpen("")}
        onPick={(one) => putLink(`<a href="${escapeHTML(`${linkOrigin()}${one.link}`).replace(/"/g, "&quot;")}">${escapeHTML(one.title)}</a>\u200b`, false)} />}
    </span>
  );
}
