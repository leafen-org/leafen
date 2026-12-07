import { useEffect, useRef, useState, type RefObject } from "react";
import { DRAG_START } from "@/lib/dragReorderPointer";
import { drawnLinkEnds, type TimelineDrawnLinkEnds } from "./TimelineDependencyDrawing";

/** A dependency handle on a bar (TimelineBar): "from" at its end starts a link, "to" at another's start takes it. */
const DEPENDENCY_HANDLE = "data-timeline-dependency-handle";
const BAR = "[data-timeline-row-id]";

const onHandle = (target: EventTarget | null, side?: "from" | "to") =>
  target instanceof Element && Boolean(target.closest(side ? `[${DEPENDENCY_HANDLE}="${side}"]` : `[${DEPENDENCY_HANDLE}]`));

/** A lane where new rows are made ("+ 새로 만들기", a group's: TimelineCreateLane), told of a link released on it by TIMELINE_LINK_DROPPED. */
export const NEW_ROW_LANE = "data-timeline-new-row-lane";
export const TIMELINE_LINK_DROPPED = "leafen:timeline-link-dropped";
/** A link released on such a lane: where along it, and the bar it was drawn from, which a row made there follows. */
export type TimelineLinkDrop = { clientX: number; predecessorId: string };

/** A link being drawn by a held pointer: from its bar, and where its line ran at the press. */
export type TimelineLinkDrawing = { from: string; bar: Element; ends: TimelineDrawnLinkEnds | null };

// The link being drawn, kept apart from the timeline's state: only its own layer is drawn again as it comes and goes (TimelineDependencyDrawing).
function drawingStore() {
  let value: TimelineLinkDrawing | null = null;
  const listeners = new Set<() => void>();
  return {
    get: () => value,
    set(next: TimelineLinkDrawing | null) { if (value !== next) { value = next; listeners.forEach((listener) => listener()); } },
    subscribe(listener: () => void) { listeners.add(listener); return () => { listeners.delete(listener); }; },
  };
}

/**
 * The bar under `target` a link drawn from `from` reaches: any other bar of
 * this timeline, wherever on it — its title, its ends, its handles — as
 * Notion's.
 */
function successorBar(target: EventTarget | null, canvas: HTMLElement | null, from: string | null) {
  const bar = target instanceof Element ? target.closest<HTMLElement>(BAR) : null;
  return bar && from && canvas?.contains(bar) && bar.dataset.timelineRowId !== from ? bar : null;
}

/**
 * The lane of this timeline where new rows are made under a released link
 * that no bar takes: a row is made there, as a press there makes one, and
 * linked after the bar it was drawn from, as Notion's (TimelineCreateLane).
 */
function newRowLane(target: EventTarget | null, canvas: HTMLElement | null) {
  const lane = target instanceof Element ? target.closest(`[${NEW_ROW_LANE}]`) : null;
  return lane && canvas?.contains(lane) ? lane : null;
}

/**
 * The bar a new dependency link is being drawn from, while its successor is
 * chosen (the other bars show the handles that take it), and the one rule
 * that ends the choosing.
 *
 * Notion's (read 2026-12-03 and 2026-12-05 in Chrome, two tabs at different
 * times): a press on a bar's end handle draws a line after the pointer
 * (TimelineDependencyDrawing), and its release ends it — on another bar,
 * anywhere on it, it makes the link; on a lane where new rows are made
 * ("+ 새로 만들기", a group's), a new row there from the day under the
 * pointer, as a press there makes it, linked after the bar (Notion's, read
 * 2026-12-05 twice: the lane shows the bar it would make as the pointer
 * goes over it, the line's end staying at the pointer). Once the line has
 * reached another bar it stays on it wherever the pointer goes — another
 * lane, the bar it starts from, past the days — until it reaches another,
 * and a release anywhere but a lane making new rows makes the link to it
 * (Notion's, read 2026-12-05 in three tabs at different times: let go in
 * that bar's lane past it, in another bar's lane, on the bar drawn from and
 * over the database's title, the link was made; on "+ 새로 만들기" a new
 * row was made there instead, twice). Never having reached one,
 * anywhere else (an empty lane, the bar it starts from) nothing is left
 * chosen. Here a drag from the handle ends the same way. A press released where it began leaves the successor to be
 * chosen by a second press on another bar's start handle, as the keyboard
 * chooses it (Enter on the end handle, then on the other's): that second way
 * stays as it was, and is ended by a press anywhere but a dependency handle,
 * by Esc, or by pressing the same end handle again. The press that ends it
 * inside this timeline does only that — the lane under it neither makes a
 * row nor opens or moves a bar.
 */
export function useTimelineSuccessorChoice(canvasRef: RefObject<HTMLElement | null>, link: (successorId: string, predecessorId: string) => void) {
  const [from, setFrom] = useState<string | null>(null);
  const [drawing] = useState(drawingStore);
  const chosen = useRef<string | null>(null);
  // Where the end handle was pressed, while held, and whether its bar was being drawn from already.
  const held = useRef<{ x: number; y: number; again: boolean } | null>(null);
  // The last other bar the held pointer reached, which keeps the line and takes the link wherever it is let go until another is reached.
  const reached = useRef<HTMLElement | null>(null);
  const successorFor = (target: EventTarget | null) => {
    const bar = successorBar(target, canvasRef.current, chosen.current);
    if (bar && held.current) reached.current = bar;
    const kept = reached.current;
    return bar ?? (held.current && kept?.isConnected ? kept : null);
  };
  const latestSuccessorFor = useRef(successorFor); latestSuccessorFor.current = successorFor;
  const swallowClick = useRef(false);
  const choose = (rowId: string | null) => { chosen.current = rowId; setFrom(rowId); };
  const latestLink = useRef(link); latestLink.current = link;
  const take = (rowId: string) => {
    const predecessorId = chosen.current;
    held.current = null;
    reached.current = null;
    drawing.set(null);
    choose(null);
    if (predecessorId && predecessorId !== rowId) latestLink.current(rowId, predecessorId);
  };
  const latestTake = useRef(take); latestTake.current = take;
  useEffect(() => {
    const end = () => { held.current = null; reached.current = null; drawing.set(null); if (chosen.current !== null) { chosen.current = null; setFrom(null); } };
    const move = (event: PointerEvent) => { if (held.current && !held.current.again) latestSuccessorFor.current(event.target); };
    const down = (event: PointerEvent) => {
      swallowClick.current = false;
      if (chosen.current === null || onHandle(event.target)) return;
      end();
      if (event.target instanceof Node && canvasRef.current?.contains(event.target)) {
        event.stopPropagation();
        event.preventDefault();
        swallowClick.current = true;
      }
    };
    const up = (event: PointerEvent) => {
      const press = held.current;
      if (!press || onHandle(event.target, "to")) return;
      if (press.again) return end();
      if (Math.hypot(event.clientX - press.x, event.clientY - press.y) < DRAG_START) {
        held.current = null;
        reached.current = null;
        drawing.set(null);
        return;
      }
      // A lane making new rows takes it before the bar the line kept; anywhere else that bar takes it.
      const predecessorId = chosen.current, lane = newRowLane(event.target, canvasRef.current);
      const successor = lane ? null : latestSuccessorFor.current(event.target);
      held.current = null;
      drawing.set(null);
      if (successor?.dataset.timelineRowId) return latestTake.current(successor.dataset.timelineRowId);
      end();
      if (lane && predecessorId) lane.dispatchEvent(new CustomEvent<TimelineLinkDrop>(TIMELINE_LINK_DROPPED, { detail: { clientX: event.clientX, predecessorId } }));
    };
    const click = (event: MouseEvent) => {
      if (!swallowClick.current) return;
      swallowClick.current = false;
      event.stopPropagation();
      event.preventDefault();
    };
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || chosen.current === null) return;
      event.stopPropagation();
      event.preventDefault();
      end();
    };
    document.addEventListener("pointerdown", down, true);
    document.addEventListener("pointermove", move, true);
    document.addEventListener("pointerup", up, true);
    document.addEventListener("pointercancel", end, true);
    document.addEventListener("click", click, true);
    document.addEventListener("keydown", key, true);
    return () => {
      document.removeEventListener("pointerdown", down, true);
      document.removeEventListener("pointermove", move, true);
      document.removeEventListener("pointerup", up, true);
      document.removeEventListener("pointercancel", end, true);
      document.removeEventListener("click", click, true);
      document.removeEventListener("keydown", key, true);
    };
  }, [canvasRef, drawing]);
  return {
    from,
    /** The link a held pointer is drawing, from its press until it is let go. */
    drawing,
    /** The bar the link being drawn would be made to, with the pointer on `target`: the one under it, else the last one it reached. */
    successorUnder: (target: EventTarget | null) => successorFor(target),
    /** The end handle pressed by a pointer at `at`, on its bar. */
    start(rowId: string, at: { clientX: number; clientY: number; currentTarget?: EventTarget | null }) {
      const again = chosen.current === rowId;
      held.current = { x: at.clientX, y: at.clientY, again };
      reached.current = null;
      // Pressed again, it only ends the choosing on its release: no line. Else
      // its line is measured here, before anything is drawn anew for the press.
      const bar = at.currentTarget instanceof Element ? at.currentTarget.closest(BAR) : null;
      if (!again && bar) drawing.set({ from: rowId, bar, ends: drawnLinkEnds(bar, at.clientX, at.clientY, null) });
      choose(rowId);
    },
    /** The end handle pressed by the keyboard: drawn from, or no longer. */
    toggle(rowId: string) { choose(chosen.current === rowId ? null : rowId); },
    /** Another bar's start handle taking the link, by a release on it or the keyboard. */
    take,
  };
}
