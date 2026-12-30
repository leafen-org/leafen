/**
 * The line a block draws at the start of what it holds — a quote's, a tab
 * box's — stands whole beside a table in it. A table that keeps to its block
 * draws before its first column: its rows' box strip in its own ground, and,
 * scrolled sideways, its columns, 44px past it (DatabaseTableChrome). Where a
 * line stands nearer than that, the table draws up to the line and no further:
 * the strip's ground is as wide as the room there is (--table-line-room), and
 * what is scrolled is cut there. Only a row's box, where it shows, stands over
 * the line, as it does before the table scrolls.
 *
 * A block that draws such a line says how far into it the line ends, where it
 * draws it (--start-line-end); how much room a table has is measured, whatever
 * stands between them.
 */

const STRIP = 44;
/** How far a key's focus is drawn round a box (--keyboard-focus-ring). */
const RING = 6;
/** A row's box and a head's, and the strips they stand in. */
const BOXES = "[data-table-row-select], [data-table-select-all]";
const FADES = `[data-table-row-gutter-cell], ${BOXES}`;

const gutterOf = (style: CSSStyleDeclaration) => parseFloat(style.getPropertyValue("--table-gutter-width")) || 0;

/** The room before the first column up to the nearest such line, none where it is as wide as the strip or no block draws one. */
function roomUpToLine(scroller: HTMLElement): number | null {
  const style = getComputedStyle(scroller), rtl = style.direction === "rtl", box = scroller.getBoundingClientRect();
  const first = rtl ? box.right - gutterOf(style) : box.left + gutterOf(style);
  for (let block = scroller.parentElement; block && !block.hasAttribute("data-page-scroll"); block = block.parentElement) {
    const line = parseFloat(getComputedStyle(block).getPropertyValue("--start-line-end")) || 0;
    if (!line) continue;
    const held = block.getBoundingClientRect(), room = rtl ? held.right - line - first : first - held.left - line;
    return room >= 0 && room < STRIP ? room : null;
  }
  return null;
}

/** Measures the room and says it on the table's scroll box, for its strips to take. */
export function noteStartLine(scroller: HTMLElement) {
  const room = scroller.dataset.rowGutter === "true" && scroller.dataset.pageWide !== "true" ? roomUpToLine(scroller) : null;
  const said = room === null ? "" : `${Math.round(room * 100) / 100}px`;
  if (scroller.style.getPropertyValue("--table-line-room") !== said) {
    if (said) scroller.style.setProperty("--table-line-room", said);
    else scroller.style.removeProperty("--table-line-room");
  }
}

/** The box without its handle layer (its page locked) is neither narrowed nor cut. */
export function leaveStartLine(scroller: HTMLElement) {
  scroller.style.removeProperty("--table-line-room");
  scroller.style.clipPath = "";
}

/** The room noted, or none. */
const roomOf = (scroller: HTMLElement) => {
  const room = parseFloat(scroller.style.getPropertyValue("--table-line-room"));
  return Number.isNaN(room) ? null : room;
};

/** Cuts a table scrolled sideways at the line, but where a box shows over it. */
export function cutAtStartLine(scroller: HTMLElement) {
  const room = roomOf(scroller);
  if (room === null || scroller.scrollLeft === 0) {
    if (scroller.style.clipPath) scroller.style.clipPath = "";
    return;
  }
  const style = getComputedStyle(scroller), rtl = style.direction === "rtl", box = scroller.getBoundingClientRect(), start = gutterOf(style) - room;
  const x = (at: number) => (rtl ? `calc(100% - ${at}px)` : `${at}px`);
  const points = [`${x(start)} 0`, `${rtl ? "0" : "100%"} 0`, `${rtl ? "0" : "100%"} 100%`, `${x(start)} 100%`];
  // Up along the line, round each box that shows.
  for (const { place, ring, under } of shownBoxes(scroller).sort((one, other) => other.place.top - one.place.top)) {
    const from = (rtl ? box.right - place.right : place.left - box.left) - ring, end = place.bottom - box.top + ring;
    const top = Math.max(place.top - ring, under) - box.top;
    if (from < start && top < end) points.push(`${x(start)} ${end}px`, `${x(from)} ${end}px`, `${x(from)} ${top}px`, `${x(start)} ${top}px`);
  }
  const cut = `polygon(${points.join(", ")})`;
  if (scroller.style.clipPath !== cut) scroller.style.clipPath = cut;
}

/** The boxes drawn now or fading in or out, whatever shows them — a pointer, a choice, the focus — a row's from `under` a head that slid over it. */
function shownBoxes(scroller: HTMLElement) {
  const fading = new Set(scroller.getAnimations({ subtree: true }).map(({ effect }) => effect instanceof KeyframeEffect ? effect.target : null));
  const drawn = (element: Element) => {
    const { opacity, visibility } = getComputedStyle(element);
    return visibility === "visible" && (opacity !== "0" || fading.has(element));
  };
  const heads = [...scroller.querySelectorAll<HTMLElement>("[data-sticky-head]")].map((head) => head.getBoundingClientRect());
  return [...scroller.querySelectorAll<HTMLElement>(BOXES)].filter((box) => drawn(box.parentElement!) && drawn(box)).map((box) => {
    const place = box.getBoundingClientRect(), over = box.closest("[data-sticky-head]") ? [] : heads.filter(({ top, bottom }) => top < place.bottom && bottom > place.top);
    return { place, ring: box.matches(":focus-visible") ? RING : 0, under: Math.max(-Infinity, ...over.map(({ bottom }) => bottom)) };
  });
}

/** Calls `cut` in the frame a box begins or ends to show, takes or loses the focus, or a head slides with the page; the stop comes back. */
export function followShownBoxes(scroller: HTMLElement, cut: () => void) {
  let frame = 0, left = 0;
  const step = () => { frame = 0; cut(); left -= 1; if (left > 0) frame = requestAnimationFrame(step); };
  const within = (frames: number) => { if (roomOf(scroller) === null) return; left = Math.max(left, frames); frame ||= requestAnimationFrame(step); };
  const next = () => within(1);
  const faded = (event: Event) => { if (event.target instanceof Element && event.target.matches(FADES)) next(); };
  // A head slides by the page's own scrolling, read where it stands in the frame after (useStickyViewHeads).
  const paged = ({ target }: Event) => {
    if (target !== scroller && target instanceof Node && target.contains(scroller) && scroller.hasAttribute("data-sticky-heads")) within(2);
  };
  const fades = ["transitionrun", "transitionend", "transitioncancel"], focus = ["focusin", "focusout"];
  for (const name of fades) scroller.addEventListener(name, faded);
  for (const name of focus) scroller.addEventListener(name, next);
  document.addEventListener("scroll", paged, { capture: true, passive: true });
  return () => {
    cancelAnimationFrame(frame);
    for (const name of fades) scroller.removeEventListener(name, faded);
    for (const name of focus) scroller.removeEventListener(name, next);
    document.removeEventListener("scroll", paged, true);
  };
}

/** The row or head level with a pointer on the ground between a table's cut and where its rows' strips start: it shows its box as if pointed at, so the box is there to go to. */
export function lineBesideCut(scroller: HTMLElement, on: Element | null, { clientX, clientY }: PointerEvent): HTMLElement | null {
  const room = roomOf(scroller);
  // What stands there is the page or a margin of a block round the table, not a button or a window over them.
  if (room === null || !on || scroller.contains(on) || on.closest("button") || on.closest("[data-page-scroll]") !== scroller.closest("[data-page-scroll]")) return null;
  const style = getComputedStyle(scroller), box = scroller.getBoundingClientRect(), gutter = gutterOf(style);
  const across = style.direction === "rtl" ? box.right - clientX : clientX - box.left;
  if (across < gutter - STRIP || across >= gutter - room) return null;
  for (const line of scroller.querySelectorAll<HTMLElement>("[data-table-head], [data-table-row-id]")) {
    const place = line.getBoundingClientRect();
    if (clientY >= place.top && clientY < place.bottom) return line;
  }
  return null;
}
