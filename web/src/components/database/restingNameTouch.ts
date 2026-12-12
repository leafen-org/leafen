import { useLayoutEffect, useSyncExternalStore } from "react";
import { Selection, TextSelection } from "@tiptap/pm/state";
import { appleTouchDevice } from "@/lib/iosViewport";
import { followScreenKind } from "@/lib/screenKind";
import { fingerDown, fingerTapped, tappedWordEdge, wideTouchScreen, type FingerDown } from "@/lib/wideTouchTap";
import { focusEditorNow, independentTiptapEditor } from "../editor/nativeTiptapFocus";
// Mentions a press opens, resting or not: the field's own press opens them (its engine's click).
const OPENED_MENTIONS = "[data-mention=\"page\"], [data-mention=\"external\"], [data-mention=\"date\"]";

/**
 * A database's name on a wide touch screen — a tablet's, an opened fold's —
 * while the caret is elsewhere ("resting"): its words only, neither editable
 * nor selectable, so a long press on it leaves everything as it was, raising
 * no keyboard and choosing nothing. A tap takes the caret into it where
 * tapped, whatever held the caret before: left to the browser, a tap from the
 * page's text put the caret at the name's start. Any other way the caret
 * comes to it — its menu's "제목 편집", a line joined to it, a key — makes it
 * editable as the focus arrives, and it rests again once the focus has gone
 * elsewhere in the page; another window in front leaves it being written. A
 * pointer's screen and a phone keep it editable throughout.
 *
 * The field's editor stays editable as it is; only its element's
 * `contenteditable` is set aside while it rests, which the editor neither
 * reads back nor watches, and set again should the editor write it.
 */
export function useNameRestsOnWideTouch(field: () => HTMLElement | null) {
  const wide = useSyncExternalStore(followScreenKind, wideTouchScreen, () => false);
  useLayoutEffect(() => {
    if (!wide) return undefined;
    let stop: (() => void) | null = null, frame = 0;
    const attach = () => {
      const element = field();
      if (element?.isConnected) stop = restOnTouch(element);
      // Drawn into a block whose view isn't in the page yet: it is there a frame later.
      else frame = window.requestAnimationFrame(attach);
    };
    attach();
    return () => { window.cancelAnimationFrame(frame); stop?.(); };
    // The field's element is its owner's for the field's life.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wide]);
}

function restOnTouch(element: HTMLElement) {
  const held = () => element.ownerDocument.activeElement === element;
  const rest = () => {
    if (held()) return;
    element.dataset.nameResting = "true";
    if (element.getAttribute("contenteditable") !== "false") element.setAttribute("contenteditable", "false");
  };
  const wake = () => {
    delete element.dataset.nameResting;
    if (element.getAttribute("contenteditable") !== "true") element.setAttribute("contenteditable", "true");
  };
  // Its editor writes `contenteditable` again when it redraws the field whole.
  const written = new MutationObserver(() => { if (!held() && element.getAttribute("contenteditable") !== "false") rest(); });
  written.observe(element, { attributes: true, attributeFilter: ["contenteditable"] });
  // The focus come by any way makes it editable; gone elsewhere in the page, it rests (at a
  // focusout the page's focus is no longer the field's; another window in front keeps it).
  const focused = () => wake();
  const left = () => rest();
  // A press that began on it resting: a finger's or a mouse's, where and when, and whether it woke
  // the name. One on a mention that opens is the mention's.
  let press: (FingerDown & { finger: boolean; woke: boolean }) | null = null;
  const down = (event: PointerEvent) => {
    const mention = event.target instanceof Element && event.target.closest(OPENED_MENTIONS) !== null;
    press = held() || !event.isPrimary || mention ? null
      : { ...fingerDown(event), finger: event.pointerType !== "mouse", woke: false };
  };
  // A tap, or a mouse's press, wakes the name as it ends and puts the caret where it was — on an
  // iPhone or iPad at the tapped word's edge, as the system puts it in any text being written
  // (tappedWordEdge). A finger's lifting comes before the browser's own press of a tap, which
  // then finds the name holding the focus; left to it, a tap from the page's text put the caret
  // at the name's start.
  const up = (event: PointerEvent) => {
    if (!press || press.pointer !== event.pointerId || held()) return;
    if (press.finger && !fingerTapped(press, event)) return;
    const editor = independentTiptapEditor(element);
    if (!editor || editor.isDestroyed) return;
    press.woke = true;
    const wordEdge = press.finger && appleTouchDevice();
    wake();
    const hit = editor.view.posAtCoords({ left: event.clientX, top: event.clientY });
    focusEditorNow(editor, (doc) => {
      const line = doc.firstChild;
      if (!hit || !line) return Selection.atEnd(doc);
      const at = Math.min(Math.max(hit.pos, 1), 1 + line.content.size) - 1;
      // One character a mention, as its place in the line counts it.
      return TextSelection.near(doc.resolve(1 + (wordEdge ? tappedWordEdge(line.textBetween(0, line.content.size, undefined, "\uFFFC"), at) : at)));
    });
  };
  // A press that didn't wake it gives a resting name nothing of the browser's own — not the focus,
  // nor a caret, nor a press of the page's (a press the browser was kept from is no editor's): a
  // mouse's before its release, a finger's held or moved.
  const mouseDown = (event: MouseEvent) => { if (press && !press.woke) event.preventDefault(); };
  const ended = () => { press = null; };
  element.addEventListener("focus", focused);
  element.addEventListener("blur", left);
  element.addEventListener("pointerdown", down, true);
  element.addEventListener("pointerup", up, true);
  element.addEventListener("mousedown", mouseDown, true);
  element.addEventListener("click", ended);
  rest();
  return () => {
    written.disconnect();
    element.removeEventListener("focus", focused);
    element.removeEventListener("blur", left);
    element.removeEventListener("pointerdown", down, true);
    element.removeEventListener("pointerup", up, true);
    element.removeEventListener("mousedown", mouseDown, true);
    element.removeEventListener("click", ended);
    wake();
  };
}
