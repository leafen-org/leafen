// A sidebar row dragged to another section: by the mouse's own presses —
// pressed on a row, moved past a few pixels, let go over a section's head or
// Starred's hint — not the browser's drag and drop, so a press and a move
// however they come drag it alike. While it is dragged a copy of the row
// follows the pointer and the section under it is lit; let go, the click that
// ends it opens nothing.
import { useRef, type PointerEvent as Press } from "react";

type Drop = (id: string) => void;
type Dragging = { id: string; x: number; y: number; row: HTMLElement; ghost?: HTMLElement; over?: Element };

// Where a row may be let go, each with what it does then (none: not here).
const targets = new Map<Element, () => Drop | undefined>();
let dragging: Dragging | null = null;
const PAST = 5;

/** A ref for where a dragged row may be let go, calling drop with its conversation. */
export function useDropTarget(drop: Drop | undefined) {
  const latest = useRef(drop);
  latest.current = drop;
  return (node: HTMLElement | null) => {
    if (!node) return;
    targets.set(node, () => latest.current);
    return () => void targets.delete(node);
  };
}

/** What a row listens to to be dragged: its conversation's ID, none for one that is not. */
export function dragFrom(id: string | undefined) {
  if (!id) return {};
  return {
    onPointerDown: (event: Press<HTMLElement>) => {
      if (event.pointerType !== "mouse" || event.button !== 0 || dragging) return;
      dragging = { id, x: event.clientX, y: event.clientY, row: event.currentTarget };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", end);
      window.addEventListener("pointercancel", cancel);
      window.addEventListener("blur", cancel);
    },
  };
}

function light(target: Element | undefined) {
  if (!dragging || target === dragging.over) return;
  dragging.over?.removeAttribute("data-drop-over");
  target?.setAttribute("data-drop-over", "");
  dragging.over = target;
}

function move(event: PointerEvent) {
  const now = dragging;
  if (!now) return;
  if (!now.ghost) {
    if (Math.hypot(event.clientX - now.x, event.clientY - now.y) < PAST) return;
    const ghost = now.row.cloneNode(true) as HTMLElement;
    ghost.classList.add("m-drag-ghost");
    ghost.setAttribute("aria-hidden", "true");
    ghost.removeAttribute("tabindex");
    ghost.style.width = `${now.row.offsetWidth}px`;
    (now.row.closest(".m-sidebar") ?? document.body).append(ghost);
    now.ghost = ghost;
    document.documentElement.classList.add("m-row-dragging");
  }
  window.getSelection()?.removeAllRanges();
  now.ghost.style.transform = `translate(${event.clientX - now.row.offsetWidth / 2}px, ${event.clientY - now.row.offsetHeight / 2}px)`;
  const under = document.elementFromPoint(event.clientX, event.clientY);
  light(under ? [...targets.entries()].find(([target, drop]) => drop() && target.contains(under))?.[0] : undefined);
}

function stop() {
  window.removeEventListener("pointermove", move);
  window.removeEventListener("pointerup", end);
  window.removeEventListener("pointercancel", cancel);
  window.removeEventListener("blur", cancel);
  const was = dragging;
  dragging = null;
  if (!was?.ghost) return null;
  was.ghost.remove();
  was.over?.removeAttribute("data-drop-over");
  document.documentElement.classList.remove("m-row-dragging");
  // The click a drag ends with opens nothing; one that never comes lets the next through.
  const swallow = (event: MouseEvent) => (event.stopPropagation(), event.preventDefault());
  window.addEventListener("click", swallow, { capture: true, once: true });
  setTimeout(() => window.removeEventListener("click", swallow, { capture: true }), 0);
  return was;
}

function end() {
  const was = stop();
  if (was?.over) targets.get(was.over)?.()?.(was.id);
}

function cancel() {
  stop();
}
