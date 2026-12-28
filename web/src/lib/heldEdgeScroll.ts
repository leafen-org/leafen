import { scrollSteps, scrollWays, type ScrollAxis, type Scrolling } from "./edgeAutoScroll";

// What the pointer carries over a view — a range of cells, a filled value, a timeline's bar, a gallery's card —
// scrolls it within 50px of its room's edge, a little faster with each px on towards the edge and as far again
// past it, up and down and across alike: 33 to 38px a second for each.
const BAND = 50;
const FASTEST = 100;
// How far towards an edge the pointer goes before that counts: a hand moving along it wanders by less.
const WANDER = 8;
const PER_PX = { y: 33.5, x: 37.5 };

/**
 * How fast a pointer this far in from an edge (past it, under 0) scrolls a
 * view it carries something over, in px a second, having come `nearer` to it.
 */
function heldScrollSpeed(fromEdge: number, nearer: number, axis: ScrollAxis) {
  const into = Math.min(FASTEST, BAND - fromEdge, nearer - WANDER);
  return into > 0 ? PER_PX[axis] * (into + 1) : 0;
}

type Point = { clientX: number; clientY: number };
/** Which way a view scrolls now along each axis: 1 down or right, -1 up or left, 0 not at all. */
export type HeldWays = Record<ScrollAxis, -1 | 0 | 1>;

/**
 * Scrolls a view while the pointer holds something of it near an edge of the
 * room it is shown in, resting or not (heldScrollSpeed): along each axis the
 * nearest box around `held` that still scrolls that way, a dashboard's widget
 * before its page, and only while `held` itself goes on past that edge. What
 * was picked up near an edge already scrolls it only as fast as it has come
 * nearer since: a bar's end pulled back from there would run on with the days.
 * `moved` hears each step, and any other scroll under the pointer (a wheel's),
 * so what is held keeps to where the pointer now is. It listens until `stop`.
 */
export function heldEdgeScroll({ held, axes, pressed, at, across, moved }: {
  /** The view's own box, as long and as wide as all it holds. */
  held(): HTMLElement | null;
  axes: readonly ScrollAxis[];
  /** Where the pointer was pressed. */
  pressed: Point;
  /** Where the pointer is; null before it carries anything. */
  at(): Point | null;
  /** The left and right of the room a box scrolling across shows, where something lies over it (a table's frozen columns); null for no scroll there now. */
  across?(scroller: HTMLElement): readonly [number, number] | null;
  moved(ways: HeldWays): void;
}) {
  // How far back from each edge the pointer has been since it was pressed.
  const least = { x: pressed.clientX, y: pressed.clientY }, most = { ...least };
  const found = (): Scrolling[] => {
    const view = held(), pointer = at();
    if (!view || !pointer) return [];
    least.x = Math.min(least.x, pointer.clientX); most.x = Math.max(most.x, pointer.clientX);
    least.y = Math.min(least.y, pointer.clientY); most.y = Math.max(most.y, pointer.clientY);
    const own = view.getBoundingClientRect();
    return axes.flatMap((axis): Scrolling[] => {
      for (let element: HTMLElement | null = view; element; element = element.parentElement) {
        const ways = scrollWays(element, axis);
        if (!ways || !ways.on && !ways.back) continue;
        const room = roomOf(element, axis, across);
        if (!room) return [];
        const [from, to] = room, [start, end] = axis === "y" ? [own.top, own.bottom] : [own.left, own.right];
        const point = axis === "y" ? pointer.clientY : pointer.clientX;
        const on = ways.on && (element === view || end > to + 1) ? heldScrollSpeed(to - point, point - least[axis], axis) : 0;
        const back = ways.back && (element === view || start < from - 1) ? heldScrollSpeed(point - from, most[axis] - point, axis) : 0;
        if (on || back) return [{ element, axis, speed: on >= back ? on : -back }];
      }
      return [];
    });
  };
  const waysOf = (scrolled: readonly Scrolling[]): HeldWays => ({ x: way(scrolled, "x"), y: way(scrolled, "y") });
  const steps = scrollSteps(found, (scrolled) => moved(waysOf(scrolled)));
  // A step on its way tells where things stand itself.
  const scrolled = () => { if (at() && !steps.scrolling()) moved(waysOf(found())); };
  window.addEventListener("scroll", scrolled, { capture: true, passive: true });
  return {
    /** The pointer moved: which way the view scrolls from there, if it does. */
    follow(): HeldWays { steps.follow(); return waysOf(found()); },
    stop() { steps.stop(); window.removeEventListener("scroll", scrolled, { capture: true }); },
  };
}

function way(scrolled: readonly Scrolling[], axis: ScrollAxis): -1 | 0 | 1 {
  const speed = scrolled.find((one) => one.axis === axis)?.speed ?? 0;
  return speed > 0 ? 1 : speed < 0 ? -1 : 0;
}

/** The part of a box's room the window shows along an axis. */
function roomOf(element: HTMLElement, axis: ScrollAxis, across?: (scroller: HTMLElement) => readonly [number, number] | null): readonly [number, number] | null {
  const box = element.getBoundingClientRect();
  const room = axis === "x" && across ? across(element) : axis === "y" ? [box.top + element.clientTop, box.top + element.clientTop + element.clientHeight] as const
    : [box.left + element.clientLeft, box.left + element.clientLeft + element.clientWidth] as const;
  return room && [Math.max(0, room[0]), Math.min(axis === "y" ? window.innerHeight : window.innerWidth, room[1])];
}
