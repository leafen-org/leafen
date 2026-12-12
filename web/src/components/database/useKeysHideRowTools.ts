import { useEffect, type RefObject } from "react";
import { touchScreen } from "@/lib/screenKind";
import { layerOrigin } from "@/lib/overlayLayer";
import type { CellToolsShown } from "./cellToolsShown";

const MODIFIERS = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock", "Fn", "OS"]);
// What the keys write in a value's editor over its cell, not a checkbox's box.
const EDITOR_FIELD = '[data-cell-editor] :is(input:not([type="checkbox"]), textarea, [contenteditable="true"])';

/**
 * A key pressed in a table puts away what its rows show under a still pointer —
 * a row's "+ ⋮⋮" and box, its "열기", a value's tools — until the mouse moves or
 * presses. A key in a window or picker opened from the table counts too: a
 * select's picker closed by Escape leaves the row under the pointer bare until
 * it moves. A chosen or dragged row keeps its box. A value's editor open over
 * its cell — a text's, a number's, a title's box — puts them away too, on every
 * row, until it closes and the mouse moves, the editor covering the rows.
 * The table's scroll box (a timeline's table's rows) carries it as
 * `data-keys-pressed` for the styles (DatabaseTableRows, DatabaseTimelineTable);
 * the cell's tools are the table's own (cellToolsShown).
 */
export function useKeysHideRowTools(scrollRef: RefObject<HTMLElement | null>, cellTools: CellToolsShown) {
  useEffect(() => {
    const box = scrollRef.current;
    if (!box) return;
    let last: { x: number; y: number } | null = null;
    const putAway = () => {
      if (box.dataset.keysPressed !== "true") box.dataset.keysPressed = "true";
      cellTools.pointerLeave();
    };
    const hide = (event: KeyboardEvent) => {
      if (MODIFIERS.has(event.key) || touchScreen() || !(event.target instanceof Element)) return;
      if (box.contains(event.target) || box.contains(layerOrigin(event.target))) putAway();
    };
    const editing = (target: EventTarget | null) => target instanceof Element && box.contains(target) && target.matches(EDITOR_FIELD);
    const opened = (event: FocusEvent) => { if (!touchScreen() && editing(event.target)) putAway(); };
    const show = (event: PointerEvent) => {
      const moved = event.type === "pointerdown" || !last || last.x !== event.clientX || last.y !== event.clientY;
      last = { x: event.clientX, y: event.clientY };
      if (!moved || box.dataset.keysPressed !== "true" || editing(document.activeElement)) return;
      delete box.dataset.keysPressed;
      if (box.contains(event.target as Node | null)) cellTools.pointerOver(event.target);
    };
    window.addEventListener("keydown", hide, true);
    box.addEventListener("focusin", opened);
    window.addEventListener("pointermove", show, { capture: true, passive: true });
    window.addEventListener("pointerdown", show, { capture: true, passive: true });
    return () => {
      window.removeEventListener("keydown", hide, true);
      box.removeEventListener("focusin", opened);
      window.removeEventListener("pointermove", show, true);
      window.removeEventListener("pointerdown", show, true);
    };
  }, [scrollRef, cellTools]);
}
