// A canvas's keys for the block the caret is in, heard before the editor's own
// and the app's: ⌘⌥T its comments, ⌘⌥E a reaction to it, ⌃Enter its menu, ⌃⌥Q
// a link to it, ⌃⇧↑ ⌃⇧↓ a list's line moved among the others, ⌃` the next kind
// of line, ⇧⌘U a link on the words chosen, ⌘O a file put in, ⌘Enter into the
// card chosen and Esc out of it; and ⌘F ⇧⌘F finding in the canvas, wherever in it the focus is.
import type { Editor } from "@tiptap/core";
import { NodeSelection, TextSelection } from "@tiptap/pm/state";
import { useEffect, useRef } from "react";

import { shortcutCode } from "../keyboardLayout";
import { prefNow } from "../myPrefs";
import { inCode } from "./codeNames";
import { LINES, sectionAt, wordsOf } from "./useBlockOver";

const MAC = /Mac|iPhone|iPad/.test(navigator.platform);

type Section = { id: string; words: string; at: number; box: DOMRect };

/** Moves the list's line the caret is in past the one before it or after it. */
function moveLine(editor: Editor, by: 1 | -1) {
  const { state, view } = editor;
  const { $from, from, to } = state.selection;
  let depth = $from.depth;
  while (depth > 0 && !LINES.has($from.node(depth).type.name)) depth--;
  if (depth === 0) return;
  const list = $from.node(depth - 1);
  const place = $from.index(depth - 1);
  const other = place + by >= 0 && place + by < list.childCount ? list.child(place + by) : null;
  if (!other) return;
  const line = $from.node(depth);
  const start = $from.before(depth);
  const moved = by < 0 ? start - other.nodeSize : start + other.nodeSize;
  const change = state.tr.delete(start, start + line.nodeSize).insert(moved, line);
  const inLine = (pos: number) => moved + Math.min(pos - start, line.nodeSize - 1);
  view.dispatch(change.setSelection(TextSelection.between(change.doc.resolve(inLine(from)), change.doc.resolve(inLine(to)))).scrollIntoView());
}

// The line the caret is in out of the lists it is in, those under it left as a list of their own after it, and of no kind.
function plain(editor: Editor) {
  for (let left = 20; left > 0; left--) {
    const line = [...LINES].find((name) => editor.isActive(name));
    if (!line || !editor.commands.liftListItem(line)) break;
  }
  return editor.chain().focus().clearNodes();
}

// The kinds of line ⌃` goes through, in their order.
const TURNS: [(editor: Editor) => boolean, (editor: Editor) => void][] = [
  [(editor) => editor.isActive("paragraph"), (editor) => void (inCode(editor.state) ? editor.chain().focus().toggleCodeBlock() : plain(editor)).run()],
  ...([1, 2, 3] as const).map((level): (typeof TURNS)[number] => [(editor) => editor.isActive("heading", { level }), (editor) => plain(editor).setHeading({ level }).run()]),
  [(editor) => editor.isActive("bulletList"), (editor) => editor.chain().focus().clearNodes().toggleBulletList().run()],
  [(editor) => editor.isActive("orderedList"), (editor) => editor.chain().focus().clearNodes().toggleOrderedList().run()],
  [(editor) => editor.isActive("taskList"), (editor) => editor.chain().focus().clearNodes().toggleTaskList().run()],
  [(editor) => editor.isActive("blockquote"), (editor) => plain(editor).toggleBlockquote().run()],
  [(editor) => inCode(editor.state), (editor) => plain(editor).toggleCodeBlock().run()],
];

function turnLine(editor: Editor) {
  // A paragraph stands in a list's line and in a quote too: the last kind that holds is the line's.
  const now = TURNS.map(([is]) => is(editor)).lastIndexOf(true);
  TURNS[(now + 1) % TURNS.length]![1](editor);
}

export function useCanvasKeys(o: {
  editor: Editor;
  // The canvas whole, its panes too.
  whole: React.RefObject<HTMLElement | null>;
  writing: boolean;
  says: boolean;
  onComment: (section: Section) => void;
  onReact: (section: Section) => void;
  onMenu: (at: number) => void;
  onCopyLink: (section: string) => void;
  onLink: () => void;
  onFile: () => void;
  onFind: (by: number) => void;
}) {
  const latest = useRef(o);
  latest.current = o;
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const { editor, whole, writing, says } = latest.current;
      if (event.isComposing || event.defaultPrevented || !whole.current?.checkVisibility()) return;
      const took = (run: () => void) => {
        event.preventDefault();
        event.stopPropagation();
        run();
      };
      const code = shortcutCode(event);
      const command = MAC ? event.metaKey && !event.ctrlKey : event.ctrlKey && !event.metaKey;
      const { altKey, shiftKey } = event;
      const focused = document.activeElement;
      if (command && !altKey && code === "KeyF" && (whole.current.contains(focused) || (focused === document.body && prefNow("cmd_f_search") !== "true"))) return took(() => latest.current.onFind(shiftKey ? -1 : 1));
      const { state } = editor;
      const { selection } = state;
      const card = selection instanceof NodeSelection ? editor.view.nodeDOM(selection.from) : null;
      // Esc in the card chosen, with no menu open and not at work in its list, goes back to the canvas, the card still chosen.
      if (event.key === "Escape" && card instanceof HTMLElement && focused !== card && card.contains(focused) && !focused?.closest("[role=grid]") && !document.querySelector(".m-menu-catch")) return took(() => editor.view.focus());
      if (!editor.view.hasFocus()) return;
      const section = (): Section | null => {
        const found = sectionAt(state.doc, selection.from);
        const shown = found && editor.view.nodeDOM(found.at);
        const id = String(found?.node.attrs.id ?? "");
        return found && id && found.node.type.name !== "title" && shown instanceof HTMLElement ? { id, words: wordsOf(found.node), at: found.at, box: shown.getBoundingClientRect() } : null;
      };
      const of = (run: (here: Section) => void) => {
        const here = section();
        if (here) took(() => run(here));
      };
      const control = event.ctrlKey && !event.metaKey;
      if (command && altKey && !shiftKey && code === "KeyT" && says) return of(latest.current.onComment);
      if (command && altKey && !shiftKey && code === "KeyE" && says) return of(latest.current.onReact);
      if (control && altKey && !shiftKey && code === "KeyQ") return of((here) => latest.current.onCopyLink(here.id));
      if (!writing) return;
      if (event.key === "Enter" && command && !altKey && !shiftKey && card instanceof HTMLElement) {
        const inside = card.querySelector<HTMLElement>("button, a[href], input, [tabindex='0']");
        return inside ? took(() => inside.focus()) : undefined;
      }
      if (event.key === "Enter" && control && !altKey && !shiftKey) return of((here) => latest.current.onMenu(here.at));
      if (control && shiftKey && !altKey && (event.key === "ArrowUp" || event.key === "ArrowDown")) return took(() => moveLine(editor, event.key === "ArrowUp" ? -1 : 1));
      if (control && !shiftKey && !altKey && event.code === "Backquote" && !editor.isActive("title")) return took(() => turnLine(editor));
      if (command && shiftKey && !altKey && code === "KeyU" && !selection.empty && !editor.isActive("title")) return took(latest.current.onLink);
      if (command && !shiftKey && !altKey && code === "KeyO") return took(latest.current.onFile);
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);
}
