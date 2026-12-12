import { TextSelection } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { appleTouchDevice } from "@/lib/iosViewport";
import { fingerDown, fingerTapped, tappedWordEdge, wideTouchScreen, type FingerDown } from "@/lib/wideTouchTap";
import { actedSince } from "./nativeTiptapCaretClear";

/** Where a mouse's press from a field landed. */
export type FieldPress = { left: number; top: number };

// What a press opens or acts on rather than placing a caret: a part the
// text doesn't run through (a database, a mention, a resting name) or a link.
const NOT_TEXT = "[contenteditable=\"false\"], a[href]";

/**
 * A press from a field in the page (a database's name or title, a box in its
 * table) into the page's text puts the caret where pressed.
 *
 * - A press from an input (a database's title box) is placed a frame after
 *   its mouseup (`released`, then caretFromField): Chrome put the caret on an
 *   empty line far below, and the page jumped there, the engine holding the
 *   database chosen (2026-11-06).
 * - On a wide touch screen a finger's tap from a field written as rich text (a
 *   database's name) takes the caret into the page's text as the finger
 *   lifts, before the browser's own handling of the tap — on an iPhone or
 *   iPad at the tapped word's edge, as the system places a tap in any text
 *   being written (tappedWordEdge). Left to the browser, the system put the
 *   caret at the start of the page's first line; placed later, after the
 *   tap, the keyboard's suggestions went on from the word it had last seen.
 *   A mouse's press from such a field, and a phone's tap, are the browser's.
 *
 * The page's editor takes the press's pointer and mouse events here.
 */
export function pressesFromFields() {
  let tap: FingerDown | null = null;
  let press: FieldPress | null = null;
  // The field in the page that holds the focus, not the page's text itself.
  const heldField = (view: EditorView) => {
    const active = view.dom.ownerDocument.activeElement;
    return active instanceof HTMLElement && active !== view.dom && view.dom.contains(active) ? active : null;
  };
  const onText = (view: EditorView, target: EventTarget | null) => {
    const part = target instanceof Element ? target.closest(NOT_TEXT) : null;
    return !(part && part !== view.dom && view.dom.contains(part));
  };
  return {
    pointerdown: (view: EditorView, event: PointerEvent) => {
      const field = heldField(view);
      tap = field?.contentEditable === "true" && event.isPrimary && event.pointerType !== "mouse" && wideTouchScreen()
        && !(event.target instanceof Node && field.contains(event.target)) && onText(view, event.target) ? fingerDown(event) : null;
      return false;
    },
    pointerup: (view: EditorView, event: PointerEvent) => {
      const down = tap;
      tap = null;
      if (!down || !fingerTapped(down, event) || !heldField(view) || !view.editable) return false;
      const hit = view.posAtCoords({ left: event.clientX, top: event.clientY });
      const place = hit ? view.state.doc.resolve(hit.pos) : null;
      if (!hit || !place?.parent.inlineContent) return false;
      // One character a mention or another inline leaf, as its place in the line counts it.
      const at = appleTouchDevice()
        ? place.start() + tappedWordEdge(place.parent.textBetween(0, place.parent.content.size, undefined, "￼"), place.parentOffset)
        : hit.pos;
      view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, at)));
      view.focus();
      return false;
    },
    mousedown: (view: EditorView, event: MouseEvent) => {
      const field = heldField(view);
      press = field?.matches("input, textarea, select") && !(event.target instanceof Node && field.contains(event.target))
        ? { left: event.clientX, top: event.clientY } : null;
      return false;
    },
    /** At a press's mouseup: the press, when it came from an input, kept no longer. */
    released: () => {
      const held = press;
      press = null;
      return held;
    },
  };
}

/**
 * Puts the caret where a press from an input landed, a frame after its
 * mouseup: what it returns is that frame's step. A key or another press
 * before that frame left the caret where the person meant it, and the place
 * pressed may hold another line by now: then it stays (2026-11-09: a to-do's
 * box checked, a press on a line, ⌘← and Enter at once, and what was typed
 * next went into the empty line Enter had put where the pressed line was).
 */
export function caretFromField(view: EditorView, press: FieldPress) {
  const overtaken = actedSince(view.dom.ownerDocument);
  return () => {
    const acted = overtaken();
    if (acted || view.isDestroyed || !view.hasFocus() || !view.dom.ownerDocument.getSelection()?.isCollapsed) return;
    const hit = view.posAtCoords(press);
    if (hit && view.state.doc.resolve(hit.pos).parent.inlineContent) {
      view.dispatch(view.state.tr.setSelection(TextSelection.create(view.state.doc, hit.pos)));
    }
  };
}
