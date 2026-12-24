import { type CSSProperties, type Key, type RefObject, startTransition, useEffect, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { defaultRangeExtractor, measureElement, type Range, useVirtualizer, useWindowVirtualizer, type Virtualizer } from "@tanstack/react-virtual";
import { afterNextPaint } from "./afterPress";

// A list drawn a part at a time (`progressive`) no longer than this draws
// whole at once.
const PROGRESSIVE_LEAST = 20;
// The least a line stands high, for finding the lines the window shows.
const LEAST_LINE = 30;

/** How many of a list's `count` lines stand above the window's foot, at
 * most; none while all of it is above the window's top. */
function linesInView(list: HTMLElement | null, count: number) {
  const box = list?.getBoundingClientRect();
  if (box && box.bottom < 0) return 0;
  let lines = 0;
  for (let at = box?.top ?? 0; lines < count && at < window.innerHeight; lines += 1) at += LEAST_LINE;
  return lines;
}

// Lines drawn above and below those in view.
const OVERSCAN = 8;
const NONE_KNOWN: ReadonlyMap<number, number> = new Map();

/** Marks a page whose scrolling is held still for a while — under a panel
 * that hangs beside it, its `overflow-y` hidden — and still scrolls what it
 * holds. */
export const SCROLL_HELD_ATTRIBUTE = "data-scroll-held";

/** The element that scrolls `element` up and down, or null for the window.
 * A box that scrolls only sideways (a wide table's) does not count; a page
 * held still does, so a list, gallery or table drawn while it is held — a
 * view's layout changed under its settings or in the new view's panel —
 * follows it once it scrolls again, every row drawn. */
export function scrollingAncestor(element: HTMLElement): HTMLElement | null {
  for (let node = element.parentElement; node; node = node.parentElement) {
    if ((/(auto|scroll)/u.test(window.getComputedStyle(node).overflowY) || node.hasAttribute(SCROLL_HELD_ATTRIBUTE))
      && node.scrollHeight > node.clientHeight + 1) return node;
  }
  return null;
}

/** A gap's style: its height, and no part in the browser's scroll anchoring,
 * which would otherwise follow a gap as the rows above it draw and jump the
 * page. */
export function windowGapStyle(size: number): CSSProperties {
  return { height: size, overflowAnchor: "none" };
}

// The lists that keep their items' lines (useWindowedRows `lines`), marked so.
const HELD_LINES = "data-windowed-lines";
const heldLines = new WeakMap<Element, () => readonly string[]>();

/** Every item's line a windowed list in `root` holds, drawn or not; undefined where none keeps them. */
export function windowedLines(root: Element | null): readonly string[] | undefined {
  const list = root?.querySelector(`[${HELD_LINES}]`);
  return list ? heldLines.get(list)?.() : undefined;
}

// Safari's engine, every browser's on an iPhone too.
const webkit = typeof navigator !== "undefined" && /AppleWebKit/u.test(navigator.userAgent) && !/Chrome|Chromium|Edg\/|Android/u.test(navigator.userAgent);

/** A drawn line's height as it is laid out, its fraction of a pixel with it: rounded, eight lines of 228.9px stood a
 * pixel off the gap that takes their place, and the page moved by it as they went. */
function lineHeight<T extends Element>(line: T, entry: ResizeObserverEntry | undefined, list: Virtualizer<HTMLElement, T> | Virtualizer<Window, T>) {
  return entry?.borderBoxSize?.[0]?.blockSize ?? measureElement(line, entry, list as Virtualizer<HTMLElement, T>);
}

export type WindowedRowEntry = { kind: "row"; index: number; key: Key } | { kind: "gap"; size: number; key: string };

export type WindowedRows = {
  /** The rows to draw in order, with gaps standing in for the rows between. */
  entries: readonly WindowedRowEntry[];
  /** Space standing in for the rows after the last one drawn. */
  after: number;
  /** Measures a drawn row as it draws, when the list is windowed; the row
   * carries its index as `data-index`. */
  measure?: (element: HTMLElement | null) => void;
  /** Brings a row into the drawn range and into view, or to the view's middle. */
  reveal(index: number, align?: "auto" | "center"): void;
};

/** Has a list stand `height` high at least, or lets go of it: once what it
 * now draws is laid out under the height it held, its lines being size
 * containers of their own whose words come a layout after them. */
function holdHeight(list: HTMLElement, height: number | undefined) {
  const least = height === undefined ? "" : `${height}px`;
  if (list.style.minHeight === least) return;
  if (!least) void list.offsetHeight;
  list.style.minHeight = least;
}

/**
 * A long list of rows drawn only around what its page shows, as TanStack
 * Virtual places them in the element (or window) that scrolls the page: rows
 * are measured as they draw and gaps stand in for the rest, so the page
 * scrolls as if every row were there. `pinned` rows (one being dragged or
 * edited) stay drawn. A list of `threshold` rows or fewer draws whole —
 * `progressive`, the lines its first frame shows before that frame and the
 * rest after it, that many lines a frame as work that gives way to a press,
 * a gap standing in for them meanwhile: a page opening with three tables of
 * 50 rows made all their cells in one go before its first frame
 * (2026-11-13: 18k components, some 350–430 ms). `lines`, the lines of the
 * items it holds, each in order, drawn or not, are kept on the list for what
 * acts on them all (windowedLines: ⌘A choosing a view's every item).
 */
export function useWindowedRows({ listRef, count, threshold, estimateSize, getItemKey, pinned, pinFor, progressive = 0, lines }: {
  listRef: RefObject<HTMLElement | null>;
  count: number;
  threshold: number;
  estimateSize: (index: number) => number;
  getItemKey: (index: number) => Key;
  pinned: readonly number[];
  /** Lines kept drawn for where the window starts, as a group's heads that stay at the page's top. */
  pinFor?: (start: number) => readonly number[];
  /** Lines drawn a frame after the first, or none to draw whole at once. */
  progressive?: number;
  /** The lines of the items it holds, in order, drawn or not. */
  lines?: () => readonly string[];
}): WindowedRows {
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list || !lines) return;
    heldLines.set(list, lines);
    list.setAttribute(HELD_LINES, "");
  });
  // How high the list holds itself while it leaves lines out: null as high as
  // it stands, undefined not at all.
  const held = useRef<number | null | undefined>(undefined);
  // The items a short list draws (null once it is long), and how high each
  // stood as the list grew long.
  const shortKeys = useRef<readonly Key[] | null>(null);
  const stood = useRef<ReadonlyMap<Key, number>>(new Map());
  // undefined until the list has drawn and its scroller is known.
  const [scroller, setScroller] = useState<HTMLElement | null | undefined>(undefined);
  const [margin, setMargin] = useState(0);
  const large = count > threshold;
  // A short list grown long, before its lines are taken out: it holds the
  // height it stands at, laid out so the hold is there as they go, and they
  // keep the heights they stood at where they are left out — guessed again, a
  // list of tall lines was suddenly much shorter and its page went back up it.
  // Its scroller is found at once, so the lines in view stay as they are: the
  // list drawn empty first, the browser followed a grouped table's head to
  // the page's top.
  if (large && shortKeys.current) {
    const list = listRef.current, keys = shortKeys.current;
    shortKeys.current = null;
    if (list) {
      const heights = new Map<Key, number>();
      for (const line of list.querySelectorAll<HTMLElement>(":scope > [data-index]")) {
        const key = keys[Number(line.dataset.index)];
        if (key !== undefined) heights.set(key, line.offsetHeight);
      }
      stood.current = heights;
      holdHeight(list, list.offsetHeight);
      void list.offsetHeight;
      const found = scroller === undefined ? scrollingAncestor(list) : null;
      if (found) setScroller(found);
    }
  }
  const windowed = large && scroller !== undefined;
  // How high its lines stand, by what the list guesses for one of the kind.
  const [known, setKnown] = useState(NONE_KNOWN);
  const learned = useRef(false);
  // How many lines a list drawn whole has drawn: -1 until it has lines and
  // its first frame's are found, null once all are.
  const [drawn, setDrawn] = useState<number | null>(progressive > 0 && (count === 0 || count > PROGRESSIVE_LEAST) ? -1 : null);
  const partial = progressive > 0 && !large && drawn !== null;
  // The lines down to the window's foot, found where the list stands before
  // they are painted; a short list draws whole.
  useLayoutEffect(() => {
    if (!partial || drawn !== -1 || count === 0) return;
    const lines = linesInView(listRef.current, count);
    setDrawn(count <= PROGRESSIVE_LEAST || lines >= count ? null : lines);
  }, [count, drawn, listRef, partial]);
  // A scroll that brings lines not yet drawn into view — the page's place
  // given back as it opens, a quick scroll — draws them before it paints.
  useEffect(() => {
    if (!partial || drawn === null || drawn < 0) return undefined;
    const reach = () => {
      const lines = linesInView(listRef.current, count);
      if (lines > drawn) flushSync(() => setDrawn((current) => current === null || current >= lines ? current : lines >= count ? null : lines));
    };
    document.addEventListener("scroll", reach, { capture: true, passive: true });
    return () => document.removeEventListener("scroll", reach, { capture: true });
  }, [count, drawn, listRef, partial]);
  // The rest once each frame has painted, a press first.
  useEffect(() => {
    if (!partial || drawn === null || drawn < 0) return undefined;
    return afterNextPaint(() => startTransition(() => {
      setDrawn((current) => current === null || current + progressive >= count ? null : current + progressive);
    }));
  }, [count, drawn, partial, progressive]);
  // A list that leaves lines out holds the height of all of them itself, not
  // by its gaps alone. WebKit lays a size container out before it styles what
  // was just drawn in it: the lines and the gap taken out are gone by then and
  // those put in not there yet, so for that layout the list stood shorter by
  // all of them, and a page scrolled past its end was pulled back to it — over
  // and over, a long table's end never reached. Written as each draw ends, the
  // height is there for the next one; before the virtualizer moves the page or
  // the scroller is looked for, both of which lay the page out.
  useLayoutEffect(() => {
    const list = listRef.current;
    if (list) holdHeight(list, held.current === null ? list.offsetHeight : held.current);
  });
  // The list keeps its own lines still as those above them are measured. WebKit, holding the page by a line in view as
  // well, does so for the layout it makes halfway through a draw (above), and moved the page by hundreds of pixels; it
  // holds it by what is around the list instead, which still keeps its place as what stands above it grows.
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!webkit || !windowed || !list) return undefined;
    list.style.overflowAnchor = "none";
    return () => { list.style.overflowAnchor = ""; };
  }, [listRef, windowed]);
  // Found once the list is long, when what scrolls the page overflows.
  useLayoutEffect(() => {
    if (large && listRef.current) setScroller(scrollingAncestor(listRef.current));
  }, [large, listRef]);
  // How far down the scrolled content the list begins; what is above it may
  // grow or shrink at any time.
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!windowed || !list) return;
    const measure = () => {
      const top = list.getBoundingClientRect().top;
      const next = scroller ? top - scroller.getBoundingClientRect().top + scroller.scrollTop : top + window.scrollY;
      setMargin((current) => Math.abs(current - next) < 0.5 ? current : next);
    };
    measure();
    const observer = new ResizeObserver(measure);
    for (const child of Array.from((scroller ?? document.body).children)) observer.observe(child);
    window.addEventListener("resize", measure);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [listRef, scroller, windowed]);

  const rangeExtractor = (range: Range) => {
    const indexes = new Set(defaultRangeExtractor(range));
    for (const index of [...pinned, ...pinFor?.(range.startIndex) ?? []]) if (index >= 0 && index < range.count) indexes.add(index);
    return [...indexes].sort((left, right) => left - right);
  };
  const guess = (index: number) => {
    const size = estimateSize(index);
    return known.get(size) ?? size;
  };
  const sizeOf = (index: number) => (stood.current.size ? stood.current.get(getItemKey(index)) : undefined) ?? guess(index);
  const shared = { count, estimateSize: sizeOf, getItemKey, overscan: OVERSCAN, scrollMargin: margin, rangeExtractor, measureElement: lineHeight };
  const inElement = useVirtualizer<HTMLElement, HTMLElement>({
    ...shared, enabled: windowed && scroller !== null, getScrollElement: () => scroller ?? null,
    // Starts where its scroller stands: a list that grows past `threshold`
    // while scrolled down — the next members read at its end, a row added
    // under a long table — stays where the person is instead of the scroller
    // being sent back to its top as the list turns windowed.
    initialOffset: () => scroller?.scrollTop ?? 0,
  });
  const inWindow = useWindowVirtualizer<HTMLElement>({ ...shared, enabled: windowed && scroller === null });
  const virtualizer = scroller ? inElement : inWindow;
  // A line not drawn yet is taken to stand as high as the least of its kind drawn first, before those are painted: guessed
  // higher than it stands, as a gallery's card with no preview was, the list grew shorter as its last lines were measured
  // and its page was pulled down from the end. Learned again at the list's top alone, where no line above what shows is
  // guessed at and what shows stays where it is.
  useLayoutEffect(() => {
    if (!windowed || learned.current && (virtualizer.range?.startIndex ?? 0) > OVERSCAN) return;
    const least = new Map<number, number>();
    for (const item of virtualizer.getVirtualItems()) {
      const size = virtualizer.itemSizeCache.get(item.key), kind = estimateSize(item.index);
      if (size) least.set(kind, Math.min(size, least.get(kind) ?? size));
    }
    learned.current ||= least.size > 0;
    if ([...least].some(([kind, size]) => (known.get(kind) ?? kind) !== size)) setKnown(new Map([...known, ...least]));
  });

  if (!large) {
    const shown = partial ? Math.max(0, Math.min(count, drawn ?? count)) : count;
    let after = 0, all = 0;
    if (shown < count) for (let index = 0; index < count; index += 1) {
      const size = estimateSize(index);
      all += size;
      if (index >= shown) after += size;
    }
    held.current = after > 0 ? all : undefined;
    const keys = Array.from({ length: shown }, (_, index) => getItemKey(index));
    shortKeys.current = keys;
    return {
      entries: keys.map((key, index) => ({ kind: "row", index, key })),
      after,
      reveal() { if (partial) setDrawn(null); },
    };
  }
  // A long list draws nothing until its scroller is found, before paint.
  if (!windowed) {
    held.current = null;
    return { entries: [], after: count * estimateSize(0), reveal() {} };
  }
  const entries: WindowedRowEntry[] = [];
  let cursor = margin;
  for (const item of virtualizer.getVirtualItems()) {
    if (item.start > cursor + 0.5) entries.push({ kind: "gap", size: item.start - cursor, key: `gap:${item.index}` });
    entries.push({ kind: "row", index: item.index, key: item.key });
    cursor = Math.max(cursor, item.end);
  }
  const total = virtualizer.getTotalSize();
  held.current = total;
  return {
    entries,
    after: Math.max(0, margin + total - cursor),
    measure: virtualizer.measureElement,
    reveal: (index, align = "auto") => virtualizer.scrollToIndex(index, { align }),
  };
}
