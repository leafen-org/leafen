type Side = "before" | "after";
type Input = { clientX: number; clientY: number };
type Saved = { transform: string; transition: string; zIndex: string; position: string };

/** One direction a list runs in: what its rows' places, the pointer and the scroll are read along. */
type Along = {
  start: "top" | "left"; end: "bottom" | "right"; client: "clientY" | "clientX"; translate: "translateY" | "translateX";
  scroll: "scrollTop" | "scrollLeft"; overflow: "overflowY" | "overflowX";
  scrollSize: "scrollHeight" | "scrollWidth"; clientSize: "clientHeight" | "clientWidth";
};
const VERTICAL: Along = { start: "top", end: "bottom", client: "clientY", translate: "translateY", scroll: "scrollTop",
  overflow: "overflowY", scrollSize: "scrollHeight", clientSize: "clientHeight" };
const HORIZONTAL: Along = { start: "left", end: "right", client: "clientX", translate: "translateX", scroll: "scrollLeft",
  overflow: "overflowX", scrollSize: "scrollWidth", clientSize: "clientWidth" };
const span = (rect: DOMRect, along: Along) => ({ start: rect[along.start], end: rect[along.end], size: rect[along.end] - rect[along.start] });

/** How long the other rows take to make way (200ms ease). */
const MAKE_WAY = "transform 200ms ease";

/**
 * A list's rows moved live while one is dragged, a menu's lists (the
 * relation picker, the files editor and view settings › 속성) and a table's
 * column heads along the head alike (the head dragged goes with the pointer,
 * the heads it passes slide over by its width in 200ms, the columns under
 * them stay): the
 * dragged row goes with the pointer along the list and the rows it passes
 * slide over by its place. A row is passed once the dragged row's middle
 * crosses into it; a column head goes to the head whose middle is nearest the
 * pointer, wherever it was grabbed, so a wide head reaches a narrow one's
 * place only past halfway between their middles and no sooner for being
 * held near its far end; a board's heads, all as wide, are passed by the
 * dragged one's own middle instead (`byMiddle`): 140px on it stays, 180 it is
 * past the next, 288 on. Where the rows stood at the start stays the measure, so a
 * row sliding away doesn't change where the dragged one lands; a list
 * scrolled during the drag counts its scroll. Along a line read from the
 * right, the row passed toward the left lands after it. A `head`, the name of
 * a part of the list (a status's groups), makes way as a row does, so the list
 * reads as it would once let go: past it the row leads its part, an empty one
 * too, and the name the list starts with stays first.
 */
export function startLiveReorder(source: string, rows: { id: string; element: HTMLElement; head?: boolean }[], start: Input,
  axis: "vertical" | "horizontal" = "vertical", byMiddle = false) {
  const along = axis === "vertical" ? VERTICAL : HORIZONTAL;
  const placed = rows.filter(({ element }) => element.isConnected)
    .map(({ id, element, head }) => ({ id, element, head, home: span(element.getBoundingClientRect(), along) }))
    .filter(({ home }) => home.size > 0)
    .sort((a, b) => a.home.start - b.home.start);
  const from = placed.findIndex(({ id }) => id === source);
  if (from < 0) return null;
  const scroller = scrollingAncestor(placed[from].element, along);
  const scrolled = () => (scroller?.[along.scroll] ?? 0);
  const scrollStart = scrolled();
  // How far its list scrolls as it stands: a row carried past the list's end would draw it on for as long as it is held there.
  const room = scroller ? scroller[along.scrollSize] - scroller[along.clientSize] : undefined;
  // Read from the right, a row further left comes later in the list.
  const reversed = axis === "horizontal" && getComputedStyle(placed[from].element).direction === "rtl";
  const saved = new Map<HTMLElement, Saved>(placed.map(({ element }) => [element, {
    transform: element.style.transform, transition: element.style.transition,
    zIndex: element.style.zIndex, position: element.style.position,
  }]));
  const dragged = placed[from].element;
  if (getComputedStyle(dragged).position === "static") dragged.style.position = "relative";
  // Over the rows it passes, wherever it stands itself (heads kept at the page's top, over what goes under them).
  dragged.style.zIndex = String((Number.parseInt(getComputedStyle(dragged).zIndex, 10) || 0) + 1);
  dragged.style.transition = "none";
  // The dragged row's place: what the rows after it slide back by, or the
  // rows before it on by, gaps between rows included.
  // A head stands further off than a row does: beside one, the place is the row and the gap two rows leave.
  const gapAt = placed.findIndex((row, index) => !row.head && placed[index + 1]?.head === false);
  const own = placed[from].home.size + (gapAt < 0 ? 0 : placed[gapAt + 1].home.start - placed[gapAt].home.end);
  const after = !placed[from + 1] ? 0 : placed[from + 1].head ? own : placed[from + 1].home.start - placed[from].home.start;
  const before = !placed[from - 1] ? 0 : placed[from - 1].head ? own : placed[from].home.end - placed[from - 1].home.end;
  const first = placed[0].head ? 1 : 0;
  let at = from;

  return {
    room,
    place(input: Input) {
      const moved = input[along.client] - start[along.client] + (scrolled() - scrollStart);
      at = from;
      if (axis === "horizontal") {
        const passes = (byMiddle ? (placed[from].home.start + placed[from].home.end) / 2 : start[along.client]) + moved;
        const off = (index: number) => Math.abs((placed[index].home.start + placed[index].home.end) / 2 - passes);
        placed.forEach((_, index) => { if (off(index) < off(at)) at = index; });
      } else {
        const middle = (placed[from].home.start + placed[from].home.end) / 2 + moved;
        for (let index = from + 1; index < placed.length && middle > placed[index].home.start; index += 1) at = index;
        if (at === from) for (let index = from - 1; index >= first && middle < placed[index].home.end; index -= 1) at = index;
      }
      dragged.style.transform = `${along.translate}(${moved}px)`;
      placed.forEach(({ element }, index) => {
        if (index === from) return;
        const shift = index > from && index <= at ? -after : index < from && index >= at ? before : 0;
        element.style.transition = MAKE_WAY;
        element.style.transform = shift ? `${along.translate}(${shift}px)` : "";
      });
    },
    /** Where the dragged row lands: the row it took the place of, and on which side. */
    landing(): { target: string; side: Side } | null {
      // Back past a head, the row ends the part over it: after the row there, or its name where it has none.
      if (at < from && placed[at].head) return { target: placed[at - 1].id, side: "after" };
      return at === from ? null : { target: placed[at].id, side: (at > from) !== reversed ? "after" : "before" };
    },
    /** Every row back where the list draws it, at once. */
    end() {
      for (const [element, style] of saved) {
        element.style.transition = "none";
        element.style.transform = style.transform;
        element.style.zIndex = style.zIndex;
        element.style.position = style.position;
      }
      window.requestAnimationFrame(() => { for (const [element, style] of saved) element.style.transition = style.transition; });
    },
  };
}

export type LiveReorder = NonNullable<ReturnType<typeof startLiveReorder>>;

/** The box that scrolls a row's list along its direction, if any. */
export function listScroller(element: HTMLElement, axis: "vertical" | "horizontal") {
  return scrollingAncestor(element, axis === "vertical" ? VERTICAL : HORIZONTAL);
}

function scrollingAncestor(element: HTMLElement, along: Along) {
  for (let parent = element.parentElement; parent; parent = parent.parentElement) {
    const overflow = getComputedStyle(parent)[along.overflow];
    if ((overflow === "auto" || overflow === "scroll") && parent[along.scrollSize] > parent[along.clientSize]) return parent;
  }
  return null;
}
