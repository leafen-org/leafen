// The ⠿ beside the block the pointer is on, as Slack's: dragged, the block
// moves; pressed, its menu — a link to it, what kind of line it is, in a
// callout or not, and taking it away.
import type { Editor } from "@tiptap/core";
import { NodeSelection } from "@tiptap/pm/state";
import { useState } from "react";

import * as I from "../icons";
import type { Word, Words } from "../words";
import type { Over } from "./useBlockOver";

export function BlockHandle(props: {
  t: Words;
  editor: Editor;
  over: Over | null;
  // Its menu open, which keeps the block it is of.
  open: boolean;
  onOpen: (open: boolean) => void;
  edited: string;
  onCopyLink: (section: string) => void;
  onComment: (over: Over) => void;
  onReact: (over: Over, at: DOMRect) => void;
}) {
  const { t, editor, over, open, onOpen: setOpen } = props;
  const [kinds, setKinds] = useState(false);
  if (!over) return null;
  // A line of a list leaves it to become something else.
  const listed = over.type === "listItem" || over.type === "taskItem";
  const on = () => (listed ? editor.chain().focus(over.at + 2).clearNodes() : editor.chain().focus(over.at + 1));
  const line = listed || over.type === "paragraph" || over.type === "heading";
  const act = (run: () => void) => () => {
    setOpen(false);
    setKinds(false);
    run();
  };
  return (
    <div className="m-canvas-handle" style={{ top: over.top }}>
      <button
        type="button"
        draggable
        aria-label={t("sectionMenu")}
        title={t("sectionMenu")}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        onDragStart={(event) => {
          const { view } = editor;
          const chosen = NodeSelection.create(view.state.doc, over.at);
          view.dispatch(view.state.tr.setSelection(chosen));
          const slice = chosen.content();
          const { dom, text } = view.serializeForClipboard(slice);
          event.dataTransfer.clearData();
          event.dataTransfer.setData("text/html", dom.innerHTML);
          event.dataTransfer.setData("text/plain", text);
          event.dataTransfer.effectAllowed = "copyMove";
          const shown = view.nodeDOM(over.at);
          if (shown instanceof HTMLElement) event.dataTransfer.setDragImage(shown, 0, 0);
          view.dragging = { slice, move: true };
        }}
      >
        <span aria-hidden="true">⠿</span>
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => (setOpen(false), setKinds(false))} />
          <div className="m-menu" role="menu">
            {over.id && <button type="button" role="menuitem" onClick={act(() => props.onCopyLink(over.id))}><span>{t("copySectionLink")}</span></button>}
            {over.id && <button type="button" role="menuitem" onClick={act(() => props.onComment(over))}><span>{t("addComment")}</span></button>}
            {over.id && (
              <button type="button" role="menuitem" onClick={(event) => {
                const at = event.currentTarget.getBoundingClientRect();
                act(() => props.onReact(over, at))();
              }}><span>{t("reactToSection")}</span></button>
            )}
            {line && (
              <button type="button" role="menuitem" aria-expanded={kinds} onClick={() => setKinds(!kinds)}><span>{t("turnInto")}</span><I.CaretRight size={12} /></button>
            )}
            {kinds &&
              ([
                ["blockParagraph", () => on().setParagraph().run()],
                ["blockH1", () => on().setHeading({ level: 1 }).run()],
                ["blockH2", () => on().setHeading({ level: 2 }).run()],
                ["blockH3", () => on().setHeading({ level: 3 }).run()],
                ["blockChecklist", () => on().toggleTaskList().run()],
                ["blockBullet", () => on().toggleBulletList().run()],
                ["blockOrdered", () => on().toggleOrderedList().run()],
                ["blockQuote", () => on().toggleBlockquote().run()],
              ] as [Word, () => void][]).map(([word, run]) => (
                <button key={word} type="button" role="menuitem" className="m-canvas-sub" onClick={act(run)}><span>{t(word)}</span></button>
              ))}
            {(line || over.type === "callout") && (
              <button type="button" role="menuitem" onClick={act(() => void on().toggleWrap("callout").run())}><span>{t(over.type === "callout" ? "removeCallout" : "addCallout")}</span></button>
            )}
            <div className="m-menu-line" role="separator" />
            <button
              type="button"
              role="menuitem"
              className="m-danger"
              onClick={act(() => {
                const { doc } = editor.state;
                const node = doc.nodeAt(over.at);
                if (!node) return;
                // The only line of a list goes with the list.
                const at = doc.resolve(over.at);
                const gone = listed && at.parent.childCount === 1 ? { from: at.before(), to: at.after() } : { from: over.at, to: over.at + node.nodeSize };
                // A canvas always has a line to write on.
                if (doc.childCount <= 2 && doc.resolve(gone.from).depth === 0) editor.chain().focus().insertContentAt(gone, { type: "paragraph" }).run();
                else editor.chain().focus().deleteRange(gone).run();
              })}
            >
              <span>{t("removeSection")}</span>
            </button>
            {props.edited && <p className="m-menu-note">{props.edited}</p>}
          </div>
        </>
      )}
    </div>
  );
}
