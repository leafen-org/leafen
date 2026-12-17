// The block of a canvas the pointer is on, or beside: a line of a list is
// one of its own, as Slack's.
import type { Editor } from "@tiptap/core";
import type { Node } from "@tiptap/pm/model";
import { useEffect, useRef, useState, type RefObject } from "react";

export type Over = { at: number; top: number; id: string; type: string; words: string };

const LINES = new Set(["listItem", "taskItem"]);

/** The block a place in a canvas is in: the line of a list nearest it, or
 * what stands right on the page. */
export function sectionAt(doc: Node, pos: number): { at: number; node: Node } | null {
  const point = doc.resolve(Math.max(0, Math.min(pos, doc.content.size)));
  let at = point.pos;
  if (point.depth > 0 && !LINES.has(point.nodeAfter?.type.name ?? "")) {
    let depth = point.depth;
    while (depth > 1 && !LINES.has(point.node(depth).type.name)) depth--;
    at = point.before(depth);
  }
  const node = doc.nodeAt(at);
  return node && { at, node };
}

/** A block's words, its lines apart. */
export const wordsOf = (node: Node) => node.textBetween(0, node.content.size, " ").trim();

/** The block pointed at, none while the pointer is elsewhere — or the one it
 * was on for as long as something opened there is (held). */
export function useBlockOver(editor: Editor, box: RefObject<HTMLDivElement | null>, held: boolean): Over | null {
  const [over, setOver] = useState<Over | null>(null);
  const holding = useRef(held);
  holding.current = held;
  useEffect(() => {
    const place = box.current;
    if (!place) return;
    const look = (event: MouseEvent) => {
      if (holding.current) return;
      const inside = editor.view.dom.getBoundingClientRect();
      // The block at the pointer's height, the pointer in the margin or on it.
      // Beside it, the end of the line at that height: a line of a list within another too.
      const on = event.clientX > inside.left + 40 && event.clientX < inside.right - 10;
      const found = editor.view.posAtCoords({ left: on ? event.clientX : inside.right - 10, top: event.clientY });
      if (!found) return;
      const section = sectionAt(editor.state.doc, found.inside >= 0 ? found.inside : found.pos);
      if (!section || section.node.type.name === "title") return setOver(null);
      const { at, node } = section;
      const shown = editor.view.nodeDOM(at);
      if (!(shown instanceof HTMLElement)) return;
      const top = shown.getBoundingClientRect().top - place.getBoundingClientRect().top + place.scrollTop;
      setOver({ at, top, id: String(node.attrs.id ?? ""), type: node.type.name, words: wordsOf(node) });
    };
    const away = () => !holding.current && setOver(null);
    place.addEventListener("mousemove", look);
    place.addEventListener("mouseleave", away);
    return () => {
      place.removeEventListener("mousemove", look);
      place.removeEventListener("mouseleave", away);
    };
  }, [editor, box]);
  return over;
}
