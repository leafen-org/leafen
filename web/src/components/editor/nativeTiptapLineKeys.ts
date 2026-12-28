import { Extension } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { takeDomSelection } from "@/lib/tiptapDomSelection";
import { detectKeyboardShortcutPlatform } from "@/lib/keyboardShortcuts";
import { visibleText } from "./caretAcrossEditors";

/**
 * Home and End go to the start and end of the caret's line on screen, on
 * every system — macOS on its own leaves them to scroll the page and keeps
 * the caret where it was; End takes the caret to the end of a wrapped line.
 * With Shift they widen the selection as the system's own text does: on a
 * Mac to the start or end of the whole text (in the page body across its
 * blocks: Shift+End in a line's middle chooses on to the last block's end),
 * elsewhere to the line's ends.
 * Every text engine (page body, plain fields, table cells, formulas) carries
 * this one rule.
 *
 * The whole text's ends are the editor's to say (wholeTextEdge): the
 * browser's own stop at a field standing apart in the text, a picture's
 * caption or code, and Shift+End above one chose to its own line's end.
 *
 * Only the browser knows where a line on screen ends, so the caret moves
 * there first and the editor takes that place as its own selection in the
 * same key: left to hear of it in the browser's next selection event, a key
 * pressed on End's heels (Backspace, Enter, "/", a mark key while
 * suggesting) was judged where the caret had been. The caret already stands
 * where the editor's selection is then, so the editor leaves it as drawn: at
 * a wrapped line's end it stays on that line, not the next one's start.
 */
export const NativeTiptapLineKeys = Extension.create({
  name: "nativeLineKeys",
  addKeyboardShortcuts() {
    const move = (forward: boolean, extend: boolean) => () => {
      const { view, state } = this.editor;
      if (!this.editor.isEditable || imeComposing(view) || !view.hasFocus() || !(state.selection instanceof TextSelection)) return false;
      const selection = view.dom.ownerDocument.getSelection();
      if (!selection?.rangeCount || typeof selection.modify !== "function") return false;
      if (extend && detectKeyboardShortcutPlatform() === "mac") {
        takeDomSelection(view);
        const { doc, tr, selection: { anchor } } = view.state, edge = wholeTextEdge(view, forward);
        if (edge === null) return false;
        view.dispatch(tr.setSelection(TextSelection.create(doc, anchor, edge)));
        revealPlace(view, edge);
        return true;
      }
      selection.modify(extend ? "extend" : "move", forward ? "forward" : "backward", "lineboundary");
      takeDomSelection(view);
      revealCaret(view.dom, selection);
      return true;
    };
    return {
      Home: move(false, false), End: move(true, false),
      "Shift-Home": move(false, true), "Shift-End": move(true, true),
    };
  },
});

/** The first or last place for a caret in a text's lines as they are drawn, a closed toggle's passed over; null with none. */
function wholeTextEdge(view: EditorView, last: boolean) {
  const { state } = view;
  return visibleText(view, state, last ? state.doc.content.size : 0, last ? -1 : 1)?.from ?? null;
}

/** Scrolls until a place in a view's text shows. */
export function revealPlace(view: EditorView, pos: number) {
  reveal(view.dom, view.domAtPos(pos).node, () => view.coordsAtPos(pos));
}

/** Scrolls until the browser's own caret shows. */
function revealCaret(root: HTMLElement, selection: Selection) {
  const focus = selection.focusNode;
  if (!focus) return;
  const at = root.ownerDocument.createRange();
  at.setStart(focus, selection.focusOffset);
  at.collapse(true);
  reveal(root, focus, () => at.getClientRects()[0] ?? at.getBoundingClientRect());
}

/**
 * Scrolls the boxes around the caret, nearest first, until it shows, as
 * the browser does for its own caret moves: selection.modify scrolls
 * nothing, and End on a long line of code with wrapping off left its end
 * out of sight.
 */
function reveal(root: HTMLElement, focus: Node, place: () => { left: number; right: number; top: number; bottom: number }) {
  if (!root.contains(focus)) return;
  for (let box = focus instanceof Element ? focus : focus.parentElement; box && box !== root.ownerDocument.body; box = box.parentElement) {
    const style = getComputedStyle(box);
    const across = /auto|scroll/u.test(style.overflowX) && box.scrollWidth > box.clientWidth;
    const down = /auto|scroll/u.test(style.overflowY) && box.scrollHeight > box.clientHeight;
    if (!across && !down) continue;
    const caret = place(), frame = box.getBoundingClientRect();
    if (!caret.right && !caret.bottom && !caret.left && !caret.top) return;
    // Across, a caret out of sight comes to the middle, as the browser's does (End shows a line's end, Home its start).
    const left = frame.left + box.clientLeft, right = left + box.clientWidth;
    const top = frame.top + box.clientTop, bottom = top + box.clientHeight;
    if (across && (caret.left < left || caret.right > right)) box.scrollLeft += caret.left - (left + box.clientWidth / 2);
    if (down) {
      if (caret.top < top) box.scrollTop -= top - caret.top;
      else if (caret.bottom > bottom) box.scrollTop += caret.bottom - bottom;
    }
  }
}
