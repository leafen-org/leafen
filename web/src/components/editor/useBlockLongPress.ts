import { useEffect, useRef, type MouseEvent, type PointerEvent } from "react";
import { phoneScreen, touchScreen } from "@/lib/screenKind";
import { pressOpenedBlockMenu } from "./drawnHandles";

/** How long a finger rests before it is a long press. */
const LONG_PRESS_MS = 500;
/** How far a finger goes before it is a scroll rather than a press. */
const SLOP = 10;
/**
 * Where a long press is the browser's or the part's own: the block's text (the
 * system's selection), a caption, a field, a link, a player or a frame (the
 * system's own menu or controls), and an inline database's cells and views.
 * A file's row, a button over its name, is its block's (its press opens the
 * file, its long press the block's menu), and a picture is its block's, its
 * long press opening the block's "작업" sheet; so are a page line and an
 * inline database's title row on a screen wider than a phone's (blockTakes).
 */
const NOT_THE_BLOCKS = [
  "[data-rt-editable]", "[data-native-caption]", "[data-native-table-cell]", "pre", "input", "textarea", "select",
  "a[href]", "video", "audio", "iframe", "[data-inline-database-wrapper]",
].join(", ");

/**
 * A sub-page's or a link to a page's line, the one link that is its whole
 * block (PageBlockContent). On a touch screen wider than a phone's, a tablet's
 * or an opened fold's, it is the block's to hold: its press opens the page,
 * its long press the block's menu by the finger, the one way there with no
 * pointer to bring out "⋮⋮" (and no system menu or preview over it,
 * EditorPageLinks.module.css). A phone keeps the system's own menu for it.
 */
const PAGE_LINE = "a[data-page-card]";

/**
 * An inline database's title row away from its title's words and its buttons
 * (the room between its name and its tools): on a screen wider than a
 * phone's its block's to hold too, its long press the database's block menu.
 * Its name, its buttons, its views and its cells keep their own.
 */
const DATABASE_HEAD = "[data-database-chrome][data-title-row]";
const HEAD_PARTS = "button, input, textarea, select, a[href], [role='textbox'], [contenteditable='true'], [role='tab']";

/** Whether a finger held on `target`, in `outside` (NOT_THE_BLOCKS), is on a part its block takes all the same. */
function blockTakes(outside: Element, target: Element) {
  if (phoneScreen()) return false;
  if (outside.matches(PAGE_LINE)) return true;
  const head = outside.matches("[data-inline-database-wrapper]") ? target.closest(DATABASE_HEAD) : null;
  // A part of the head's own (the page around it is a field too).
  const part = target.closest(HEAD_PARTS);
  return head !== null && (part === null || !head.contains(part));
}

/**
 * A block's long press on a touch screen opens its menu where the finger is,
 * on a block with no text of its own (a file's or a PDF's row or a picture:
 * on a phone the "작업" sheet; on a tablet, the block chosen and its menu
 * beside the finger; a tablet's sub-page, link to a page and inline database
 * too). A phone's row of a file or a
 * PDF shows no tools, so this is how its menu ("바꾸기", "다운로드") is reached.
 * The click the finger's lifting ends in is the long press's, not the row's
 * nor the menu's (swallowReleaseClick). Android Chrome's own long press
 * ("contextmenu") opens the same menu.
 *
 * `group` is the block's own element: a press in a block inside it is that
 * block's. `open` is called with the finger's place.
 */
export function useBlockLongPress({ enabled, inner, open }: {
  enabled: boolean;
  /** Whether the press is this block's: not in a block inside it, not in its text. */
  inner: (target: Element, group: HTMLElement) => boolean;
  open: (point: { x: number; y: number }, group: HTMLElement) => void;
}) {
  const press = useRef<{ id: number; x: number; y: number; group: HTMLElement; timer: number } | null>(null);
  // Whether this press opened the menu, which then takes Android's own long press too.
  const fired = useRef(false);
  const stop = () => {
    if (press.current) window.clearTimeout(press.current.timer);
    press.current = null;
  };
  useEffect(() => stop, []);
  const fire = () => {
    const held = press.current;
    if (!held) return;
    stop();
    fired.current = true;
    swallowReleaseClick(held.id);
    // The block it chooses is the menu's, with no "+ ⋮⋮" beside it.
    pressOpenedBlockMenu();
    open({ x: held.x, y: held.y }, held.group);
  };
  return {
    onPointerDown(event: PointerEvent<HTMLElement>) {
      fired.current = false;
      if (!enabled || event.pointerType !== "touch" || !event.isPrimary || !touchScreen()) return;
      const target = event.target instanceof Element ? event.target : null;
      // A press in a window the block drew elsewhere (its menu) is not on it.
      if (!target || !event.currentTarget.contains(target) || !inner(target, event.currentTarget)) return;
      const outside = target.closest(NOT_THE_BLOCKS);
      if (outside && !blockTakes(outside, target)) return;
      stop();
      press.current = { id: event.pointerId, x: event.clientX, y: event.clientY, group: event.currentTarget,
        timer: window.setTimeout(fire, LONG_PRESS_MS) };
    },
    onPointerMove(event: PointerEvent<HTMLElement>) {
      const held = press.current;
      if (held && event.pointerId === held.id && Math.hypot(event.clientX - held.x, event.clientY - held.y) > SLOP) stop();
    },
    onPointerUp: stop,
    onPointerCancel: stop,
    /** Android's long press: the same menu, and not the browser's. */
    onContextMenuCapture(event: MouseEvent<HTMLElement>) {
      if (!press.current && !fired.current) return;
      event.preventDefault();
      event.stopPropagation();
      fire();
    },
  };
}

/** How long after the finger lifts its click may come. */
const RELEASE_CLICK_MS = 800;

/**
 * Takes the click a long press ends in, wherever it lands: on the block, or
 * on the menu drawn under the finger — a phone's sheet rises over the press's
 * place, and that click pressed its row there (2026-11-30: a phone's
 * document card held, the file opened and the sheet closed as the finger
 * lifted; 2026-11-13 a row's file opened). A press after it is the menu's:
 * the next press anywhere lets it go, as does the finger's lifting with no
 * click after it (an iPad gives none: its first press in the menu, "추가
 * 옵션", did nothing while the block waited for one), or a cancel.
 */
function swallowReleaseClick(pointerId: number) {
  let timer = 0;
  const take = (event: Event) => {
    event.preventDefault();
    event.stopPropagation();
    end();
  };
  const lifted = (event: Event) => {
    if ((event as globalThis.PointerEvent).pointerId !== pointerId) return;
    if (event.type === "pointercancel") { end(); return; }
    window.clearTimeout(timer);
    timer = window.setTimeout(end, RELEASE_CLICK_MS);
  };
  const end = () => {
    window.clearTimeout(timer);
    window.removeEventListener("click", take, true);
    window.removeEventListener("pointerdown", end, true);
    window.removeEventListener("pointerup", lifted, true);
    window.removeEventListener("pointercancel", lifted, true);
  };
  window.addEventListener("click", take, true);
  window.addEventListener("pointerdown", end, true);
  window.addEventListener("pointerup", lifted, true);
  window.addEventListener("pointercancel", lifted, true);
}
