import { monitorForElements } from "@atlaskit/pragmatic-drag-and-drop/element/adapter";

// The band at each end that scrolls, as a share of the list's height, and the
// speed in it, in the list's heights a second: one rule for the sidebar and
// the page, the band and the speed growing with the list, so a long list
// scrolls as fast for its size as a short one (the same from its foot and
// from its top, with no wind-up).
const BAND_SHARE = 0.103;
const SLOWEST = 0.09;
const SPEED = 2.96;
const CURVE = 2.1;
// A frame's step is capped, so a frame held up doesn't jump the list.
const LONGEST_FRAME = 50;

/** How fast a pointer this far from an edge of a list this tall scrolls it, in px a second. */
export function edgeScrollSpeed(fromEdge: number, height: number) {
  const band = height * BAND_SHARE;
  if (band <= 0 || fromEdge >= band || fromEdge < 0) return 0;
  const into = (band - fromEdge) / band;
  return height * (SLOWEST + SPEED * into ** CURVE);
}

export type ScrollAxis = "x" | "y";
/** A box to scroll now along an axis, in px a second: down and right over 0, up and left under it. */
export type Scrolling = { element: Element; axis: ScrollAxis; speed: number };

/**
 * The ways a box still scrolls along an axis, or null where it doesn't at
 * all. Down and right scroll away from where it starts, except across a box
 * read from the right, whose scrollLeft runs down from 0 at its right.
 */
export function scrollWays(element: Element, axis: ScrollAxis): { on: boolean; back: boolean } | null {
  const [size, room, scrolled] = axis === "y" ? [element.clientHeight, element.scrollHeight, element.scrollTop]
    : [element.clientWidth, element.scrollWidth, element.scrollLeft];
  if (room <= size) return null;
  const style = getComputedStyle(element), overflow = axis === "y" ? style.overflowY : style.overflowX;
  if (!/(auto|scroll)/.test(overflow) && element !== document.scrollingElement) return null;
  const far = Math.abs(scrolled) + size < room - 1, near = Math.abs(scrolled) >= 1;
  return axis === "x" && style.direction === "rtl" ? { on: near, back: far } : { on: far, back: near };
}

/**
 * Scrolls what `now` finds, a frame at a time and by whole px, for as long as
 * it finds anything; `moved` hears each step with what it scrolled.
 */
export function scrollSteps(now: () => readonly Scrolling[], moved?: (found: readonly Scrolling[]) => void) {
  let frame = 0, last = 0;
  const carried = { x: 0, y: 0 };
  const step = (time: number) => {
    frame = 0;
    const found = now();
    if (!found.length) { last = 0; carried.x = carried.y = 0; return; }
    const elapsed = last ? Math.min(LONGEST_FRAME, time - last) : 1000 / 60;
    last = time;
    for (const { element, axis, speed } of found) {
      carried[axis] += speed * elapsed / 1000;
      const whole = Math.trunc(carried[axis]);
      if (!whole) continue;
      carried[axis] -= whole;
      if (axis === "y") element.scrollTop += whole; else element.scrollLeft += whole;
    }
    frame = window.requestAnimationFrame(step);
    moved?.(found);
  };
  return {
    follow() { if (!frame && now().length) frame = window.requestAnimationFrame(step); },
    /** Whether a step is on its way, which tells where things stand then. */
    scrolling: () => frame !== 0,
    stop() { if (frame) window.cancelAnimationFrame(frame); frame = 0; last = 0; carried.x = carried.y = 0; },
  };
}

/**
 * A drag held near a list's or a page's top or foot scrolls it: slowly where
 * the band starts, faster towards the edge (edgeScrollSpeed). The pointer
 * counts only over it. It ends as the drag does. Returns its cleanup.
 */
export function edgeAutoScroll(element: HTMLElement) {
  let pointer: { x: number; y: number } | null = null;
  const steps = scrollSteps(() => {
    const speed = speedNow();
    return speed ? [{ element, axis: "y", speed }] : [];
  });
  const speedNow = () => {
    if (!pointer) return 0;
    const box = element.getBoundingClientRect();
    if (pointer.x < box.left || pointer.x > box.right) return 0;
    const down = edgeScrollSpeed(box.bottom - pointer.y, box.height);
    if (down > 0) return element.scrollTop + element.clientHeight < element.scrollHeight ? down : 0;
    const up = edgeScrollSpeed(pointer.y - box.top, box.height);
    return up > 0 && element.scrollTop > 0 ? -up : 0;
  };
  const follow = (input: { clientX: number; clientY: number }) => {
    pointer = { x: input.clientX, y: input.clientY };
    steps.follow();
  };
  const stop = () => { pointer = null; steps.stop(); };
  const unmonitor = monitorForElements({
    onDragStart: ({ location }) => follow(location.current.input),
    onDrag: ({ location }) => follow(location.current.input),
    onDrop: stop,
  });
  return () => { stop(); unmonitor(); };
}
