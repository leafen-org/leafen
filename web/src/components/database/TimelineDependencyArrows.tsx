import { useEffect, useMemo, useState, type PointerEvent as ReactPointerEvent } from "react";
import { afterNextPaint } from "@/lib/afterPress";
import depStyles from "./timelineDeps.module.css";
import { timelineDependencyLine } from "./timelineDependencyLine";

/** A dependency link as the timeline draws it, from its predecessor bar's end to its successor bar's start, along the reading direction (timelineDependencyLine places it). */
export type TimelineArrow = { key: string; predecessor: string; successor: string; x1: number; x2: number; y1: number; y2: number };
/** The open arrowhead at a line's end, its tip 1.5 past it (timelineDependencyLine). */
export function TimelineArrowhead({ id }: { id: string }) {
  return <defs><marker id={id} markerUnits="userSpaceOnUse" viewBox="-6 -8 12 16" refX="0" refY="0" markerWidth="12" markerHeight="16" orient="auto" overflow="visible">
    <polyline className={depStyles.depArrowHead} points="-3.5,-6 1.5,0 -3.5,6" />
  </marker></defs>;
}

/** A bar as measured on its lanes along the reading direction: its start, its end and its middle's height (TimelineCanvas measureBars). */
export type TimelineBarRect = { left: number; right: number; midY: number };

/** Each link between two drawn bars, as a successor and its predecessor, from the one's end to the other's start. */
export function useTimelineArrows(rects: Readonly<Record<string, TimelineBarRect>>, pairs: readonly (readonly [string, string])[]) {
  return useMemo(() => pairs.flatMap(([successorId, predecessorId]) => {
    const successor = rects[successorId], predecessor = rects[predecessorId];
    return successor && predecessor ? [{ key: `${predecessorId}->${successorId}`, predecessor: predecessorId, successor: successorId,
      x1: predecessor.right, y1: predecessor.midY, x2: successor.left, y2: successor.midY }] : [];
  }), [rects, pairs]);
}

/**
 * The timeline's dependency links, as Notion's (read 2026-11-24 in Chrome
 * at 1440, dark, on an owner's synthetic timeline A→B→C, two tabs at
 * different times): a 2px line with an open arrowhead, which takes no
 * pointer, from just inside one bar's end to just before the next one's
 * start (timelineDependencyLine).
 * For one who may change the timeline each line has a 16px band along it
 * that does: pointed at, its arrowhead turns into a red ✕ in a 16px rounded
 * square, and pressing that takes the link away, with nothing asked; the
 * line itself neither changes nor does anything when pressed. For one who
 * only reads it (a published site's visitor) there is no band: nothing
 * changes under the pointer, as Notion's public timeline.
 *
 * Each link is drawn in a layer of its own under the bars, so a bar and its
 * handles take the pointer over a band; the one pointed at rises just over
 * the bars, its line, band and ✕ alike, so the ✕ by the next bar's start
 * takes the press over that bar's edge (Notion's, read 2026-12-03 in Chrome
 * at 1440, dpr 1: one svg per link at 83, bars at 85, the pointed link's at
 * 86; the ✕'s centre and its whole circle answer the press, the edge's
 * resize still takes the pointer above and below it). While a successor is
 * being chosen (`choosing`, the bars show the start handles that take a new
 * link) the one pointed at stays under the bars, so it never covers the
 * handle being aimed at; its ✕ still shows and answers where no bar is.
 *
 * The press hides the line on its own frame and hands the link to `onDelete`
 * after it is painted, which takes it out of the timeline's links and to the
 * server (TimelineView); a link the server keeps comes back with the links.
 */
export function TimelineDependencyArrows({ arrows, markerId, onDelete, choosing = false }: {
  arrows: readonly TimelineArrow[];
  markerId: string;
  onDelete?: (successorRowId: string, predecessorRowId: string) => void;
  choosing?: boolean;
}) {
  const [pointed, setPointed] = useState<string | null>(null);
  const [gone, setGone] = useState<string | null>(null);
  // The links read anew (the one taken away left them, or came back) show as they are.
  useEffect(() => setGone(null), [arrows]);
  if (!arrows.length) return null;
  const take = (arrow: TimelineArrow) => {
    if (!onDelete) return;
    setGone(arrow.key);
    setPointed(null);
    afterNextPaint(() => onDelete(arrow.successor, arrow.predecessor));
  };
  // The ✕'s press is its own: the lanes under it neither start a bar nor a drag.
  const hold = (event: ReactPointerEvent<SVGGElement>) => { event.stopPropagation(); event.preventDefault(); };
  return (
    <>
      <svg className={depStyles.depMarkers} aria-hidden="true"><TimelineArrowhead id={markerId} /></svg>
      {arrows.map((arrow) => {
        if (arrow.key === gone) return null;
        const shown = onDelete && pointed === arrow.key;
        // Pointed at, the line reaches its tip, where the ✕ takes the arrowhead's place.
        const { d: path, mark } = timelineDependencyLine(arrow, Boolean(shown));
        return <svg key={arrow.key} className={depStyles.depOverlay} data-pointed={shown && !choosing ? "true" : undefined} aria-hidden="true">
          <path className={depStyles.depPath} data-timeline-dependency-edge={arrow.key} d={path} markerEnd={shown ? undefined : `url(#${markerId})`} />
          {onDelete ? <g onPointerEnter={() => setPointed(arrow.key)} onPointerLeave={() => setPointed((current) => current === arrow.key ? null : current)}>
            <path className={depStyles.depHit} d={path} data-timeline-dependency-hit={arrow.key} />
            {/* Its ✕ where its arrowhead was, its far side on the next bar's start, as Notion's. */}
            {shown ? <g className={depStyles.depDelete} transform={`translate(${mark.x} ${mark.y})`} data-timeline-dependency-delete={arrow.key}
              onPointerDown={hold} onClick={(event) => { event.stopPropagation(); take(arrow); }}>
              <rect width="16" height="16" rx="5" className={depStyles.depDeleteGround} />
              <circle cx="8" cy="8" r="6" className={depStyles.depDeleteMark} />
              <path d="M5.9 5.9 L10.1 10.1 M10.1 5.9 L5.9 10.1" className={depStyles.depDeleteCross} />
            </g> : null}
          </g> : null}
        </svg>;
      })}
    </>
  );
}
