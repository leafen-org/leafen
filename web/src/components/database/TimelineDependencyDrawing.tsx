import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react";
import { readsRightToLeft } from "@/lib/readingDirection";
import depStyles from "./timelineDeps.module.css";
import { TimelineArrowhead } from "./TimelineDependencyArrows";
import { timelineDependencyLine, type TimelineDependencyEnds } from "./timelineDependencyLine";
import type { TimelineLinkDrawing } from "./useTimelineSuccessorChoice";

// Where no bar takes it, the line's free end stands this far past the
// pointer along the reading direction, as a link's end stands before its
// successor's start (timelineDependencyLine's tip).
const PAST_POINTER = 2;
const BEFORE_SUCCESSOR = 3;
// How far before the source's end, its whole pixel, the pointer goes before
// its free line turns red.
const BACK_PAST_END = 10;

/** Where a drawn line runs, and whether its free end has gone back before the bar it starts from. */
export type TimelineDrawnLinkEnds = TimelineDependencyEnds & { back?: boolean };

/**
 * Where the line a held pointer draws from `source` (a bar) runs, on its
 * lanes along the reading direction as the links are (TimelineCanvas
 * measureBars): to the start of `successor`, the bar under the pointer that
 * would take the link, wherever that start stands; else to just past the
 * pointer at its height, `back` once the pointer stands more than 10px
 * before the source's end — on the source itself too, as Notion's (read
 * 2026-12-05 in Chrome at 1440, dpr 1, two tabs at different times, month
 * and week zoom: the same 10px at every zoom and height, the end at its
 * whole pixel on the timeline's own lanes).
 */
export function drawnLinkEnds(source: Element, clientX: number, clientY: number, successor: Element | null): TimelineDrawnLinkEnds | null {
  const lanes = source.closest("[data-timeline-lanes]");
  if (!lanes) return null;
  const base = lanes.getBoundingClientRect(), from = source.getBoundingClientRect(), rtl = readsRightToLeft(lanes);
  const along = (x: number) => rtl ? base.right - x : x - base.left;
  const x1 = along(rtl ? from.left : from.right), y1 = from.top - base.top + from.height / 2;
  const to = successor?.getBoundingClientRect();
  if (to) return { x1, y1, x2: along(rtl ? to.right : to.left), y2: to.top - base.top + to.height / 2 };
  const pointer = along(clientX), x2 = x1 + Math.round(pointer - x1) + PAST_POINTER + BEFORE_SUCCESSOR;
  return { x1, y1, x2, y2: Math.round(clientY - base.top), back: pointer < Math.floor(x1) - BACK_PAST_END };
}

/**
 * The line a held pointer draws from a bar's end handle to make a new
 * dependency (useTimelineSuccessorChoice), as Notion's (read 2026-12-04 and
 * 2026-12-05 in Chrome, light and dark, two tabs at different times): in a
 * layer of its own over the bars that takes no pointer, shaped as a made link
 * at rest (timelineDependencyLine, its open arrowhead), from 1 inside the
 * bar's end. On another bar, anywhere on it, it runs to that bar's start, as
 * the link it would make, in the links' yellow wherever that bar starts, and
 * stays on it as the pointer leaves it until another bar is reached
 * (`successorUnder`, useTimelineSuccessorChoice); before any is reached its
 * tip stands just past the pointer, at the pointer's height,
 * running back past the bar's end where the pointer has gone before it, red
 * (Notion's #e56458, the ✕'s) once more than 10px before it, arrowhead and
 * all (drawnLinkEnds). While it is drawn its lanes are marked, so no bar
 * shows its handles and the bar pointed at points with the hand
 * (timelineDeps.module.css).
 *
 * It is drawn on the press's own frame from where the press measured it, and
 * after that once a frame as the pointer moves; only this layer is drawn
 * again for it, never the timeline's bars.
 */
export function TimelineDependencyDrawing({ drawing, successorUnder, markerId }: {
  drawing: { get(): TimelineLinkDrawing | null; subscribe(listener: () => void): () => void };
  successorUnder(target: EventTarget | null): HTMLElement | null;
  markerId: string;
}) {
  const current = useSyncExternalStore(drawing.subscribe, drawing.get);
  const [moved, setMoved] = useState<{ of: TimelineLinkDrawing; ends: TimelineDrawnLinkEnds | null } | null>(null);
  const under = useRef(successorUnder); under.current = successorUnder;
  useLayoutEffect(() => {
    const lanes = current?.bar.closest("[data-timeline-lanes]");
    if (!lanes) return;
    lanes.setAttribute("data-dependency-drawing", "true");
    return () => lanes.removeAttribute("data-dependency-drawing");
  }, [current]);
  useEffect(() => {
    if (!current) return;
    let frame = 0, last: PointerEvent | null = null;
    const draw = () => { frame = 0; if (last) setMoved({ of: current, ends: drawnLinkEnds(current.bar, last.clientX, last.clientY, under.current(last.target)) }); };
    const move = (event: PointerEvent) => { last = event; if (!frame) frame = window.requestAnimationFrame(draw); };
    document.addEventListener("pointermove", move, true);
    return () => { document.removeEventListener("pointermove", move, true); window.cancelAnimationFrame(frame); };
  }, [current]);
  if (!current) return null;
  const ends = moved?.of === current ? moved.ends : current.ends;
  return (
    <svg className={`${depStyles.depOverlay} ${depStyles.depDrawing}`} data-timeline-dependency-drawing="true" data-back={ends?.back ? "true" : undefined} aria-hidden="true">
      <TimelineArrowhead id={markerId} />
      {ends ? <path className={depStyles.depPath} d={timelineDependencyLine(ends, false).d} markerEnd={`url(#${markerId})`} /> : null}
    </svg>
  );
}
