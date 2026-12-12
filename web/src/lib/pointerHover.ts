import { useState, type PointerEvent } from "react";
import type { ListState } from "react-stately";
import "@/app/heldHover.css";

// Hover moves a highlight only when the pointer really moves (2026-10-16: a
// slash menu opened under a pointer left where a click put
// the caret highlighted the row under it, and Enter picked that row). A menu
// that opens, filters or scrolls under a still pointer gets the browser's
// enter and move events too; those keep the pointer where it was.

let last: { x: number; y: number } | null = null;
let movedEvent: Event | null = null;
// Where the pointer was before its last real move.
let movedFrom: { x: number; y: number } | null = null;
let watching = false;

// A wheel rolls the page under a still pointer, and the hover tools go with
// it: no property of a database page shows its handle after one, not even
// the one now under the pointer, until the pointer moves, so a scroll
// doesn't flash tools along the way. A table's rows keep their "+ ⋮⋮ ☐" away
// so too, while the row now under the pointer shows its "열기" and a board's
// card its tools, as :hover does.
// The root carries `data-pointer-still` meanwhile for the tools' styles; it
// names few elements, so marking it restyles little. Its value says why:
// "wheel", "closed" or "came" (holdHoverUntilPointerMoves), or "keys" (a key
// pressed after a close).
type Still = "wheel" | "closed" | "came" | "keys";
let still: Still | null = null;
let lastKind = "";
function holdStill(why: Still) {
  still = why;
  document.documentElement.dataset.pointerStill = why;
  if (why === "keys") letHeldRegionsGo();
}
function wheel(event: WheelEvent) {
  if (still || event.ctrlKey) return;
  holdStill("wheel");
}

function remember(event: globalThis.PointerEvent) {
  const moved = event.type === "pointermove" && last !== null && (last.x !== event.clientX || last.y !== event.clientY);
  if (moved) { movedEvent = event; movedFrom = last; }
  if (still && (moved || event.type === "pointerdown")) {
    still = null;
    delete document.documentElement.dataset.pointerStill;
  }
  if (event.type === "pointerdown" && held.size) letHeldRegionsGo();
  last = { x: event.clientX, y: event.clientY };
  lastKind = event.pointerType;
}

/**
 * What a pointer brings out stays away while the pointer has not moved since
 * the page changed under it. "closed": the last menu, picker or window open
 * over the page has just closed (pageFloats.ts markOpenLayers) — a block's
 * "+ ⋮⋮" and their tips, a cover's tools, a table row's handles wait for the
 * pointer to move or press, though the pointer, or the focus the close gave
 * back, is on them — so do a sidebar row's arrow, "+" and "⋯", its ground
 * staying, a key keeping them away too, the focus given back to the row
 * showing them; closed by Escape over a block's "⋮⋮", the block stays
 * chosen with no handle beside it, and a 2px move brings the handle and its
 * tip. A page's head under the pointer then keeps its buttons (아이콘 추가,
 * 커버 추가, …) away until the pointer leaves it and comes back
 * (data-hover-held), or presses. "came": a part came in under the pointer at its own
 * press (a cover just added): its tools wait for the pointer to move, the
 * head's buttons it stands in staying as they were. A key pressed after a
 * close lets the focus show its tips and the head its buttons again ("keys").
 */
export function holdHoverUntilPointerMoves(why: "closed" | "came" = "closed") {
  if (typeof document === "undefined" || !last || lastKind === "touch") return;
  holdStill(why);
  if (why === "closed") holdRegionsUntilLeft(last);
}

/** Whether a close left the pointer's hover tools away and no key came since (holdHoverUntilPointerMoves). */
export function hoverHeldByClose() {
  return still === "closed";
}

// A page's head, whose buttons a pointer brings out by coming into it.
const HELD_UNTIL_LEFT = "[data-page-header-root]";
const held = new Set<Element>();
function holdRegionsUntilLeft(at: { x: number; y: number }) {
  for (const region of held) if (!region.isConnected) held.delete(region);
  // Under what is closing, if it is still drawn there.
  const region = document.elementsFromPoint(at.x, at.y).map((element) => element.closest(HELD_UNTIL_LEFT)).find(Boolean);
  if (!region || held.has(region)) return;
  held.add(region);
  region.setAttribute("data-hover-held", "");
  region.addEventListener("pointerleave", () => letRegionGo(region), { once: true });
}
function letRegionGo(region: Element) {
  held.delete(region);
  region.removeAttribute("data-hover-held");
}
function letHeldRegionsGo() {
  for (const region of [...held]) letRegionGo(region);
}

/** Starts telling a pointer that moves from one the page moved under. */
export function watchPointerMoves() {
  if (watching || typeof window === "undefined") return;
  watching = true;
  // On the window, before anything below it reads the event.
  window.addEventListener("pointerdown", remember, { capture: true, passive: true });
  window.addEventListener("pointermove", remember, { capture: true, passive: true });
  window.addEventListener("wheel", wheel, { capture: true, passive: true });
  window.addEventListener("keydown", () => { if (still === "closed") holdStill("keys"); }, { capture: true, passive: true });
}
watchPointerMoves();

/** Where the pointer last was in the window, as its last move or press said. */
export function pointerAt(): { x: number; y: number } | null {
  watchPointerMoves();
  return last;
}

/** Whether this move took the pointer somewhere new (never a touch). */
export function pointerMoved(event: PointerEvent<Element>) {
  watchPointerMoves();
  return event.pointerType !== "touch" && event.nativeEvent === movedEvent;
}

/** Whether the pointer came into this element only as the page moved under
 * it, still where it last was (a menu opening, filtering or scrolling
 * there). The browser tells such an enter before the move it makes up. */
export function pointerStill(event: Pick<globalThis.PointerEvent, "pointerType" | "clientX" | "clientY">) {
  watchPointerMoves();
  return event.pointerType !== "touch" && last !== null && last.x === event.clientX && last.y === event.clientY;
}

/**
 * Whether the pointer has moved onto an element (or pressed it) and not left
 * it since — never one the page brought under a still pointer, which the
 * browser's own :hover counts — with the handlers that tell it, spread on the
 * element. A block's hover tools wait for this and :hover both (CodeBlock):
 * a page scrolled under a still pointer tells no leave.
 */
export function usePointedByMove() {
  const [pointed, setPointed] = useState(false);
  return [pointed, {
    onPointerMove: (event: PointerEvent<Element>) => { if (!pointed && pointerMoved(event)) setPointed(true); },
    onPointerDown: (event: PointerEvent<Element>) => { if (!pointed && event.pointerType !== "touch") setPointed(true); },
    onPointerLeave: () => { if (pointed) setPointed(false); },
  }] as const;
}

// After the arrow keys move a list's highlight, the pointer takes it back
// only as it goes into another row (the "/" menu, search, the relation,
// select, link, page and people lists, the property type menus and the emoji
// grid: ↓↓ rings a row; the pointer's first move leaves the ring where it
// is, only grounding the row it lands on; moving on into the next row takes
// the highlight there, the ring gone, and ↓ goes on from it). A list's keys
// say so here (`keysMovedHighlight`); its first pointer move after them
// marks the row the pointer is on, and the highlight moves only once the
// pointer is in another row, or comes back into the list. A list that came
// up under a still pointer is held so too: the pointer's moves inside the
// row it came up on take nothing (the "/" menu and a row page's property type
// list: its row only shaded, ↓ going on from the lit row or lighting the first).
const keysHeld = new WeakMap<Element, { row?: string | null }>();
const pointerCameIn = new WeakSet<Element>();

function hold(list: Element, held: { row?: string | null }) {
  keysHeld.set(list, held);
  // Out of the list and back, the pointer comes into a row again.
  list.addEventListener("pointerleave", () => { if (keysHeld.get(list) === held) held.row = null; }, { once: true });
}

/** Says the keys just moved this list's highlight: the pointer leaves it there until it moves into another row. */
export function keysMovedHighlight(list: Element | null | undefined) {
  if (list) keysHeld.set(list, {});
}

/** The row (its `data-key`) the pointer's move over a list (the handler's
 * element) takes the highlight to, or null: after the keys only once it
 * moves into another row, and only a row `canTake` allows. A list keeping
 * its own highlight (a type menu, a grid) moves it there. */
export function pointerTakenRow(event: PointerEvent<HTMLElement>, canTake: (key: string) => boolean = () => true) {
  if (!pointerMoved(event)) return null;
  const list = event.currentTarget;
  const row = event.target instanceof Element ? event.target.closest<HTMLElement>("[data-key]") : null;
  const key = row && list.contains(row) ? row.dataset.key ?? null : null;
  // Its first move starting inside it: it came up under the pointer, held on the row there.
  // (A list may be drawn as its rows alone, `display: contents`, with no box of its own.)
  if (!pointerCameIn.has(list)) {
    pointerCameIn.add(list);
    const from = movedFrom, at = from ? document.elementFromPoint(from.x, from.y) : null;
    const under = at?.closest<HTMLElement>("[data-key]");
    if (at && list.contains(at) && !keysHeld.has(list)) hold(list, { row: under && list.contains(under) ? under.dataset.key ?? null : null });
  }
  const held = keysHeld.get(list);
  if (held) {
    if (held.row === undefined) {
      held.row = key;
      hold(list, held);
      return null;
    }
    if (key === held.row) return null;
    held.row = key;
  }
  if (key === null || !canTake(key)) return null;
  keysHeld.delete(list);
  return key;
}

/** A list's move handler that highlights the row the pointer moved onto,
 * after the keys only once it moves into another row; `onTake` hears when
 * the pointer takes the highlight. */
export function movedPointerHover<T>(state: ListState<T>, onTake?: () => void) {
  watchPointerMoves();
  return (event: PointerEvent<HTMLElement>) => {
    const key = pointerTakenRow(event, (row) => Boolean(state.collection.getItem(row)) && !state.disabledKeys.has(row));
    if (key === null) return;
    const manager = state.selectionManager;
    onTake?.();
    if (manager.isFocused && manager.focusedKey === key) return;
    manager.setFocused(true);
    manager.setFocusedKey(key);
  };
}
