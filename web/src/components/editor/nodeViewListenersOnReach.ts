import { createRoot } from "react-dom/client";

// React listens for every kind of event on each element it draws a portal
// into: about 146 listeners on each node view's element, two views a block,
// though nearly every view on a long page never has an event come its way.
// A 30,000-line paste held 8.7 million of them once its views were drawn,
// some 2.5 of the tab's 4.5 GB, and the tab grew by them a part of the views
// at a time while the paste was saved; the page opened again held as many
// (2026-12-08). A node view's element now waits, taken as listened to, until
// an event first comes its way: React's own listeners go on it then, before
// the event reaches it, as React would have put them there when it drew the
// view. An event reaches an element only through its document's capture
// phase, where one listener for each kind React listens for wakes every
// waiting element on the event's way.

type Names = { listening: string; container: string; kinds: readonly string[] };

// React's names for "listened to" and "a root's element", and the kinds of
// event it listens for, read once from a root made on an element of our own;
// null when they can't be read, and every view is listened to as it is drawn.
let names: Names | null | undefined;

function readNames(): Names | null {
  if (names !== undefined) return names;
  names = null;
  if (typeof document === "undefined") return names;
  try {
    const probe = document.createElement("div");
    const kinds = new Set<string>();
    const before = new Set(Object.keys(probe));
    Object.defineProperty(probe, "addEventListener", { value: (kind: string) => { kinds.add(kind); } });
    createRoot(probe);
    const own = probe as unknown as Record<string, unknown>;
    const added = Object.keys(probe).filter((key) => !before.has(key));
    const listening = added.find((key) => own[key] === true);
    const container = added.find((key) => key !== listening && typeof own[key] === "object" && own[key] !== null);
    if (listening && container && kinds.size) names = { listening, container, kinds: [...kinds] };
  } catch {
    names = null;
  }
  return names;
}

const waiting = new WeakSet<Element>();
const heard = new WeakSet<Document>();

function wake(event: Event) {
  for (const place of event.composedPath()) if (place instanceof Element && waiting.has(place)) listenNow(place);
}

function listenNow(element: Element) {
  const read = names;
  waiting.delete(element);
  if (!read) return;
  const own = element as unknown as Record<string, unknown>;
  delete own[read.listening];
  // A root made on it puts React's listeners on it, bound to it as a portal's are; the root itself is left unused.
  createRoot(element);
  delete own[read.container];
}

/**
 * Leaves React's listeners off a node view's element until an event first
 * comes its way; call before its portal is first drawn.
 */
export function listenOnceReached(element: HTMLElement) {
  const read = readNames();
  const own = element as unknown as Record<string, unknown>;
  if (!read || waiting.has(element) || own[read.listening]) return;
  const page = element.ownerDocument;
  if (!heard.has(page)) {
    heard.add(page);
    // Passive: it never holds a scroll or a touch back.
    for (const kind of read.kinds) page.addEventListener(kind, wake, { capture: true, passive: true });
  }
  own[read.listening] = true;
  waiting.add(element);
}
