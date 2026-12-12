import { pointerAt } from "./pointerHover";

// What a comment or a feed card shows under the pointer — its buttons — goes
// while the reaction picker opened from inside it is open, and stays away once
// the picker closes with the pointer still on it, by Escape or by a press
// beside the picker, so they don't flash up over the reaction just picked. A
// comment's come back with the pointer's next move on it; a feed card's only
// once the pointer has left the card and come in again. The browser's own :hover comes back at once there, so the host
// says so by `data-hover-rest` meanwhile, which its styles read.

type Until = "move" | "leave";
type Found = { host: Element; until: Until };

const hosts = new Map<string, Until>();
const resting = new WeakMap<Element, (event: PointerEvent) => void>();

/** Says the elements of this class rest their hover look after a layer opened
 *  from inside them closes, until the pointer moves on them again ("move") or
 *  leaves them ("leave"). */
export function hoverRestsAfterLayer(className: string, until: Until) {
  for (const name of className.split(/\s+/u)) if (name) hosts.set(name, until);
}

function within(element: Element, point: { x: number; y: number }) {
  const box = element.getBoundingClientRect();
  return point.x >= box.left && point.x < box.right && point.y >= box.top && point.y < box.bottom;
}

/** Whether `element` itself rests (hoverRestsAfterLayer), and until when. */
function hostAt(element: Element): Found | null {
  for (const name of element.classList) {
    const until = hosts.get(name);
    if (until) return { host: element, until };
  }
  return null;
}

/** The nearest element around `element` that rests: itself or the nearest above it. */
function hostAbove(element: Element | null | undefined): Found | null {
  for (let at: Element | null = element ?? null; at; at = at.parentElement) {
    const found = hostAt(at);
    if (found) return found;
  }
  return null;
}

/**
 * The element whose look rests for `opener`: the nearest around it — or,
 * where it holds that element inside it rather than standing in one, the
 * first it holds. A comment in an open card beside its block is such: its
 * thread's list, inside the comment, holds the comment's buttons (and its
 * replies, each resting on its own), so a picker that names the comment
 * rests that list's buttons.
 */
function hostFor(opener: Element): Found | null {
  const own = hostAt(opener);
  if (own) return own;
  const held = hosts.size ? opener.querySelector([...hosts.keys()].map((name) => `.${CSS.escape(name)}`).join(", ")) : null;
  return (held && hostAt(held)) ?? hostAbove(opener);
}

/** The host found rests where the pointer is still on it, until its next move on it or its leaving. */
function rest(found: Found | null) {
  const at = pointerAt();
  if (!found || !at || !within(found.host, at)) return;
  const host = found.host, kind = found.until;
  const previous = resting.get(host);
  if (previous) window.removeEventListener("pointermove", previous, true);
  host.setAttribute("data-hover-rest", "");
  // A move to the same point is the page moving under a still pointer, not the pointer's.
  const wake = (event: PointerEvent) => {
    if (event.clientX === at.x && event.clientY === at.y) return;
    if (kind === "leave" && host.isConnected && within(host, { x: event.clientX, y: event.clientY })) return;
    host.removeAttribute("data-hover-rest");
    resting.delete(host);
    window.removeEventListener("pointermove", wake, true);
  };
  resting.set(host, wake);
  window.addEventListener("pointermove", wake, { capture: true, passive: true });
}

/** A layer opened from `opener` — its button, or the comment it was for —
 *  closed: the host that holds its look (hostFor) rests, where the pointer is
 *  still on it. */
export function restHoverAround(opener: Element | null | undefined) {
  if (typeof window === "undefined" || !opener?.isConnected) return;
  rest(hostFor(opener));
}

/**
 * A comment's "⋯" menu closed by Escape: the comment under the pointer — the
 * one it was opened from, or another its menu lay over — keeps its buttons
 * away until the pointer moves, so a key's close doesn't light what it
 * happened to rest over. Its menu still drawn, the host is the first
 * one under the pointer beneath it.
 */
export function restHoverUnderPointer() {
  const at = pointerAt();
  if (typeof document === "undefined" || !at) return;
  for (const element of document.elementsFromPoint(at.x, at.y)) {
    const found = hostAbove(element);
    if (found) return rest(found);
  }
}
