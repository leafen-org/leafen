import type { EditorView } from "@tiptap/pm/view";

/**
 * Whether something drawn outside the editor lies over its text at a point:
 * a card, a menu or a tip standing over the page there. The caret's place
 * across a line can't be read through it — the browser finds a point's place
 * by what is drawn on top — so a move that looks for the text under the
 * caret takes the next line in order instead (textAcross): with a
 * discussion's card left standing over the three lines under its deleted
 * words, ↓ from the line's middle and from its end puts the next letter at
 * the start of the line right under it. Before, the covered lines were
 * passed over and the caret went on to the first line past the card.
 */
export function layerOverText(view: EditorView, coords: { left: number; top: number }) {
  const box = view.dom.getBoundingClientRect();
  if (coords.left < box.left || coords.left > box.right || coords.top < box.top || coords.top > box.bottom) return false;
  const top = view.dom.ownerDocument.elementFromPoint(coords.left, coords.top);
  return top !== null && !view.dom.contains(top) && !top.contains(view.dom);
}
