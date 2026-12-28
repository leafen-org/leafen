import { type MutableRefObject, type RefObject, useLayoutEffect, useState } from "react";
import { holdStyleWrite, startWithMeasures } from "./heldStyleWrites";
import { ArrowLeft, ArrowRight } from "@/icons/leafen";
import { readsRightToLeft } from "@/lib/readingDirection";
import type { TimelineRenderedRow } from "./TimelineRows";
import type { TimelineAwayLane } from "./timelineLaneProjection";
import { timelineTableCover } from "./timelineShownEdge";
import { TIMELINE_NAME_MOST } from "./timelineBarFit";
import { useChooseCard } from "./cardSelection";
import { BROUGHT_IN, inlineSpan, useTimelineBringing, type BringSide } from "./useTimelineBringing";
import styles from "./databaseSheet";

/** The edge a bar lies past, along the reading direction: the days' start or their end. */
type Side = BringSide;
/** A row its arrow stands for: a bar drawn, or one dated past the canvas's window (`away`). */
type MarkedRow = Pick<TimelineRenderedRow, "row" | "lane" | "start" | "end">;
/** A bar wholly past that edge, or one the edge cuts, its other part shown. */
type Mark = { item: MarkedRow; side: Side; whole: boolean; away?: TimelineAwayLane };

/** Where a pulled-out title starts past the shown days' start (.timelineBarLabel), and its gap after a bar's end. */
const TITLE_PULLED_IN = 27;
const TITLE_AFTER_END = 5;
const BAR_PADDING = 6;
/**
 * A bar narrower than this keeps its title at its own start and slides off
 * with it, never pulled out beside the arrow.
 */
const TITLE_PULLED_FROM = 50;

/**
 * A row whose bar lies past an edge of the shown days keeps a gray arrow at that edge of its
 * lane, 8px in, a row dated past the canvas's window too. The days shown start past the table
 * laid over them, so its arrows stand 8px past the table's edge. A bar wholly past keeps its
 * arrow in a 220px box at the edge, pressed as the arrow and showing its dates beside it with
 * the pointer anywhere in it (DatabaseTimelineOffRange.module.css); a bar the edge cuts keeps
 * the arrow over its shown part, and at the start the title of one 50px or wider comes out
 * beside it (.timelineBarLabel), a narrower one's staying at its own start. Where the bar's
 * shown part is too short for its title, the title runs on past the bar's end, 5px after it
 * once that end comes nearer the edge than the pulled-out title, so it slides under the table
 * with the bar; a long name to 400px, or as far as the shown part goes where that is more. On a phone every title stays at its bar's own start, the arrow over it.
 * Pressing the arrow brings the bar 200px in from that edge, one near the window's end
 * followed as the window is drawn again (useTimelineBringing), one past the window by
 * drawing the window again around it (onBringAway), and chooses it alone, the focus left
 * on the page, so Escape or a press on the empty room lets it go. Its edges are the days'
 * start and end, so where they run from the right a later bar's arrow stands at the left,
 * pointing there.
 */
export function TimelineOffRangeMarkers({ scrollRef, barElements, items, away, onBringAway, layoutKey, dateOf, titleOf }: {
  scrollRef: RefObject<HTMLDivElement | null>;
  barElements: MutableRefObject<Map<string, HTMLElement>>;
  items: readonly TimelineRenderedRow[];
  /** The rows dated past the canvas's window, each wholly past its side. */
  away: readonly TimelineAwayLane[];
  /** Brings in a row dated past the window, its end (or start) this far from the shown middle. */
  onBringAway?(item: TimelineAwayLane, fromMiddle: number): void;
  /** Changes when a bar moves or the table opens, so the marks are measured again. */
  layoutKey: string;
  /** The dates it names beside the arrow of a bar wholly past. */
  dateOf(item: MarkedRow): string;
  titleOf(item: MarkedRow): string;
}) {
  const [marks, setMarks] = useState<Mark[]>([]);
  const choose = useChooseCard();
  const bring = useTimelineBringing(barElements);
  // Started with the view's other first measures (startWithMeasures), once
  // the canvas it is drawn in has its box: a canvas drawn new with its bars
  // (a view switched to) lays this out before its own box is set, and,
  // starting then, a phone's timeline, with no table to measure again after,
  // never drew an arrow.
  useLayoutEffect(() => startWithMeasures(() => {
    const scroller = scrollRef.current;
    if (!scroller) return undefined;
    let frame = 0;
    const measure = () => {
      frame = 0;
      const view = scroller.getBoundingClientRect(), rtl = readsRightToLeft(scroller), cover = timelineTableCover(scroller);
      const shownEnd = scroller.clientWidth, pinned = cover + TITLE_PULLED_IN, phone = scroller.closest('[data-phone="true"]') !== null;
      const next: Mark[] = [];
      const titlesOut: [bar: HTMLElement, at: number | null, most?: number][] = [];
      for (const item of items) {
        const bar = barElements.current.get(item.row.id);
        if (!bar) continue;
        const span = inlineSpan(view, scroller.clientWidth, bar.getBoundingClientRect(), rtl), spanEnd = span.start + span.length;
        const titleWidth = bar.querySelector<HTMLElement>(`.${styles.timelineBarLabel!.split(" ")[0]}`)?.scrollWidth ?? 0;
        // Its whole name's, however much of it shows now.
        const name = bar.querySelector<HTMLElement>(`.${styles.timelineBarTitle!.split(" ")[0]}`), beside = titleWidth - (name?.clientWidth ?? 0);
        const whole = beside + (name?.scrollWidth ?? 0), most = Math.max(TIMELINE_NAME_MOST, Math.floor(spanEnd - BAR_PADDING - pinned - beside));
        // Pulled out past the start but too long for the bar's shown part: past its end, at most where it is pulled to;
        // a bar under 50px keeps it at its own start (BAR_PADDING in), where the sticky title would have pinned it.
        const pulled = !phone && span.start + BAR_PADDING < pinned, kept = span.length < TITLE_PULLED_FROM;
        const out = pulled && !kept && spanEnd - BAR_PADDING < pinned + whole ? Math.min(pinned, spanEnd + TITLE_AFTER_END) : null;
        titlesOut.push(out !== null ? [bar, out - span.start, most] : [bar, pulled && kept ? BAR_PADDING : null]);
        // A short bar's title runs on past its end (.timelineBar[data-narrow]); while that shows, it is not past.
        const reach = out === null ? span.start + Math.max(span.length, bar.scrollWidth) : out + Math.min(whole, beside + most);
        if (span.start >= shownEnd) next.push({ item, side: "end", whole: true });
        else if (reach <= cover) next.push({ item, side: "start", whole: true });
        else {
          if (span.start < cover) next.push({ item, side: "start", whole: false });
          if (spanEnd > shownEnd) next.push({ item, side: "end", whole: false });
        }
      }
      holdStyleWrite(() => {
        for (const [bar, at, most = TIMELINE_NAME_MOST] of titlesOut) {
          if (most > TIMELINE_NAME_MOST) bar.style.setProperty("--timeline-title-most", `${most}px`);
          else bar.style.removeProperty("--timeline-title-most");
          if (at === null) {
            delete bar.dataset.titleOut;
            bar.style.removeProperty("--timeline-title-out");
          } else {
            bar.dataset.titleOut = "true";
            bar.style.setProperty("--timeline-title-out", `${at}px`);
          }
        }
      });
      setMarks((current) => current.length === next.length && current.every((mark, index) =>
        mark.item.row.id === next[index]!.item.row.id && mark.side === next[index]!.side && mark.whole === next[index]!.whole
          && mark.item.lane === next[index]!.item.lane) ? current : next);
    };
    const schedule = () => { if (!frame) frame = window.requestAnimationFrame(measure); };
    // First with the view's other first measures, its writes after theirs (heldStyleWrites).
    measure();
    scroller.addEventListener("scroll", schedule, { passive: true });
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(schedule);
    observer?.observe(scroller);
    // The table's width moves the days' shown start without a scroll.
    const table = scroller.parentElement?.querySelector("[data-timeline-table-pane]");
    if (table) observer?.observe(table);
    return () => {
      scroller.removeEventListener("scroll", schedule);
      observer?.disconnect();
      if (frame) window.cancelAnimationFrame(frame);
    };
  }), [barElements, items, layoutKey, scrollRef]);

  function bringIn({ item, side, away: far }: Mark) {
    const scroller = scrollRef.current;
    if (!scroller) return;
    choose?.(item.row.id);
    // Its end comes 200px before the end edge, its start 200px past the table, from the middle.
    if (far) {
      onBringAway?.(far, side === "end" ? scroller.clientWidth / 2 - BROUGHT_IN : timelineTableCover(scroller) + BROUGHT_IN - scroller.clientWidth / 2);
      return;
    }
    bring(scroller, item.row.id, side);
  }

  // Its measured marks for the bars drawn now (a bar gone past the window is measured again a moment later), then the rows past it.
  const drawn = new Set(items.map((item) => item.row.id));
  return <>{[...marks.filter((mark) => drawn.has(mark.item.row.id)), ...away.map((far): Mark => ({ item: far, side: far.side, whole: true, away: far }))].map((mark) => {
    const date = mark.whole ? dateOf(mark.item) : "";
    // Drawn pointing right and left; turned over with the screen (styles.css).
    const Arrow = mark.side === "end" ? ArrowRight : ArrowLeft;
    return (
      <div key={`${mark.away ? "far" : "off"}:${mark.item.row.id}:${mark.side}`} className={styles.timelineOffRange} data-side={mark.side}
        data-cut={mark.whole ? undefined : "true"} style={{ gridRow: mark.item.lane + 1, gridColumn: "1 / -1" }}>
        <button type="button" className={styles.timelineOffRangeButton} data-timeline-off-range={mark.item.row.id}
          aria-label={date ? `${titleOf(mark.item)} · ${date}` : titleOf(mark.item)}
          onClick={(event) => { event.currentTarget.blur(); bringIn(mark); }}>
          {date ? <span className={styles.timelineOffRangeDate}>{date}</span> : null}
          <span className={styles.timelineOffRangeArrow} aria-hidden="true"><Arrow size="micro" /></span>
        </button>
      </div>
    );
  })}</>;
}
