// The find box at a canvas's top corner (⌘F): what is looked for, how many
// places hold it, the next and the one before (Enter and ⇧Enter, ⌘F and ⇧⌘F),
// and, where the reader writes in it, putting them another way.
import type { Editor } from "@tiptap/core";
import { useEditorState } from "@tiptap/react";
import { useEffect, useRef, useState } from "react";

import * as I from "../icons";
import type { Words } from "../words";
import { endFind, findPlugin, findWords, foundIn, goFound, replaceFound } from "./find";
import "./find.css";

export function FindBar({ t, editor, writing, turn, onClose }: { t: Words; editor: Editor; writing: boolean; turn: { by: number; at: number }; onClose: () => void }) {
  const [words, setWords] = useState(() => editor.state.doc.textBetween(editor.state.selection.from, editor.state.selection.to, " ").slice(0, 200));
  const [other, setOther] = useState<string | null>(null);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => {
    editor.registerPlugin(findPlugin());
    if (words) findWords(editor, words);
    // The words chosen are looked for now, no longer chosen: the bar over them goes.
    editor.commands.setTextSelection(editor.state.selection.from);
    field.current?.select();
    return () => void (!editor.isDestroyed && endFind(editor));
  }, []);
  // The key pressed again goes on from where it is.
  useEffect(() => {
    if (!turn.at) return;
    goFound(editor, turn.by);
    field.current?.focus();
  }, [turn]);
  const found = useEditorState({ editor, selector: ({ editor: now }) => ({ many: foundIn(now).places.length, at: foundIn(now).at }) });
  const many = words ? found.many : 0;
  return (
    <div
      className="m-canvas-find"
      role="search"
      aria-label={t("canvasFind")}
      onKeyDown={(event) => {
        if (event.nativeEvent.isComposing) return;
        if (event.key === "Escape") (event.preventDefault(), event.stopPropagation(), onClose());
        else if (event.key === "Enter" && event.target === field.current) (event.preventDefault(), goFound(editor, event.shiftKey ? -1 : 1));
      }}
    >
      <div className="m-canvas-find-head">
        <strong>{t("canvasFind")}</strong>
        <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={onClose}><I.Close size={16} /></button>
      </div>
      <div className="m-canvas-find-field">
        <input ref={field} autoFocus value={words} placeholder={t("canvasFindWhat")} aria-label={t("canvasFindWhat")}
          onChange={(event) => (setWords(event.target.value), findWords(editor, event.target.value))} />
        <button type="button" className="m-icon-button" aria-label={t("canvasFindBefore")} title={t("canvasFindBefore")} disabled={!many} onClick={() => goFound(editor, -1)}><I.ArrowUp size={16} /></button>
        <button type="button" className="m-icon-button" aria-label={t("canvasFindNext")} title={t("canvasFindNext")} disabled={!many} onClick={() => goFound(editor, 1)}><I.ArrowDown size={16} /></button>
      </div>
      <div className="m-canvas-find-foot">
        <span role="status">{many ? t("canvasFoundAt", { at: found.at + 1, many }) : words ? t("canvasFoundNone") : ""}</span>
        {writing && other === null && <button type="button" className="m-link-button" onClick={() => setOther("")}>{t("canvasReplace")}</button>}
      </div>
      {writing && other !== null && (
        <>
          <div className="m-canvas-find-field">
            <input autoFocus value={other} placeholder={t("canvasReplaceWith")} aria-label={t("canvasReplaceWith")} onChange={(event) => setOther(event.target.value)}
              onKeyDown={(event) => event.key === "Enter" && !event.nativeEvent.isComposing && many > 0 && (event.preventDefault(), replaceFound(editor, other, false))} />
          </div>
          <div className="m-canvas-find-foot">
            <button type="button" className="m-link-button" disabled={!many} onClick={() => replaceFound(editor, other, false)}>{t("canvasReplace")}</button>
            <button type="button" className="m-link-button" disabled={!many} onClick={() => replaceFound(editor, other, true)}>{t("canvasReplaceAll")}</button>
          </div>
        </>
      )}
    </div>
  );
}
