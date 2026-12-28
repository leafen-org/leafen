// Whether the pointer is on its way to a list opened beside a menu's row: it
// goes there aslant, over the rows below its own, and those are passed over
// meanwhile rather than taken. The way is what lies between where the pointer
// set out and the list's two near corners, whichever side the list opened on.
type Place = { x: number; y: number };
type Seen = Place & { at: number };

/** Whether `to`, set out for from `from`, is nearer `list` and between the lines to its near corners. */
export function headsFor(list: Element, from: Place, to: Place): boolean {
  const box = list.getBoundingClientRect();
  const right = box.left >= from.x;
  const across = right ? box.left - from.x : from.x - box.right;
  const gone = right ? to.x - from.x : from.x - to.x;
  if (across <= 0 || gone <= 0) return false;
  const top = Math.atan2(from.y - box.top, across), bottom = Math.atan2(from.y - box.bottom, across);
  const heading = Math.atan2(from.y - to.y, gone);
  return heading < top && heading > bottom;
}

// Places seen no longer ago than this are of one movement; after one longer ago the pointer had come to rest.
const MOVING_MS = 100;
// From rest a longer step than this is a jump, which heads nowhere: what it lands on is what was meant.
const JUMP = 48;
// How long the pointer comes no nearer the list before it has stopped on its way.
const RESTS_MS = 150;

const seen: Seen[] = [];
let tracking = false;

/** Keeps where the pointer has just been, for watchWayTo. */
export function trackPointerWay() {
  if (tracking || typeof window === "undefined") return;
  tracking = true;
  window.addEventListener("pointermove", (event) => {
    if (event.pointerType === "touch") return;
    while (seen.length > 1 && event.timeStamp - seen[0]!.at > MOVING_MS) seen.shift();
    seen.push({ x: event.clientX, y: event.clientY, at: event.timeStamp });
  }, { capture: true, passive: true });
}

// Where the movement that brought the pointer to `to` set out: the earliest place of it still kept, or, just
// setting out, where it rested. None after a jump.
function setOut(to: Place): Place | null {
  const before = seen.filter((one) => one.x !== to.x || one.y !== to.y);
  const last = before.at(-1);
  if (!last) return null;
  const now = performance.now(), moving = before.find((one) => now - one.at <= MOVING_MS);
  return moving ?? (Math.hypot(to.x - last.x, to.y - last.y) <= JUMP ? last : null);
}

/**
 * The pointer, just come to `at`, watched on its way to `list`: null where it
 * isn't going there. `ends` is told, once, what it is over as it turns off
 * the way or stops on it; the returned function ends the watch untold (it
 * reached the list, or the list is gone).
 */
export function watchWayTo(list: Element, at: { clientX: number; clientY: number }, ends: (over: Element | null) => void): (() => void) | null {
  const to = { x: at.clientX, y: at.clientY }, from = setOut(to);
  if (!from || !headsFor(list, from, to)) return null;
  let over = document.elementFromPoint(to.x, to.y), nearest = Math.abs(to.x - from.x), timer = 0;
  const stop = () => {
    window.clearTimeout(timer);
    window.removeEventListener("pointermove", moved, true);
  };
  const end = () => (stop(), ends(over));
  const rests = () => {
    window.clearTimeout(timer);
    timer = window.setTimeout(end, RESTS_MS);
  };
  const moved = (event: PointerEvent) => {
    over = event.target instanceof Element ? event.target : null;
    // In the list it is the list's to tell; the row it hangs from hears the pointer come back.
    if (over && list.contains(over)) return;
    const next = { x: event.clientX, y: event.clientY };
    if (!headsFor(list, from, next)) return end();
    const gone = Math.abs(next.x - from.x);
    if (gone > nearest) (nearest = gone), rests();
  };
  window.addEventListener("pointermove", moved, true);
  rests();
  return stop;
}
