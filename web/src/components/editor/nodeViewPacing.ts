import { flushSync } from "react-dom";
import { yieldToOtherWork } from "@/lib/afterPress";

/**
 * Node views told of a change many at once — a turn into, a colour or their
 * undo over a long page — draw it on the screen at once and elsewhere a few
 * milliseconds at a time, those near the screen first. Told all at once,
 * each of a page's 30,000 lines drew again in one task and the page was laid
 * out anew with them all: a turn into headings held the tab 13 s at CPU ×1,
 * its undo 11 s (2026-12-14). The work then goes with what the screen shows,
 * and a press made meanwhile answers between the pieces.
 *
 * A view out of sight that is still to draw shows what it showed before;
 * its text is the engine's and already the new one. Scrolled to, it draws
 * in the next piece.
 */

/** More views than this told at once draw a piece at a time. */
const PACED_FROM = 600;
/**
 * How long a piece draws before it gives the main thread back. Each frame
 * of such a page lays out, paints and hit-tests all of it whatever changed
 * (some 0.27 s at CPU ×1 for 30,000 lines): pieces as long as a frame keep
 * that to a frame or two a second, and a press waits at most about one piece
 * and one frame; other work — a message from the server applied and drawn, a
 * save's reply, a timer, a render the page set off — runs whole between two
 * pieces (yieldToOtherWork): drawn ahead of it, a block another tab added
 * showed up to 8 s late (2026-12-17).
 * Pieces of a few milliseconds took 85 s to draw what drew in 13 s at once
 * (2026-12-14).
 */
const PIECE_MS = 200;
/**
 * Views drawn together within a piece, its time read after each such step.
 * Each step draws from the page's root, going past every group of the list
 * on the way (NativeEditorContent.tsx): steps of 16 views spent most of
 * their time there.
 */
const STEP = 200;

type Waiting = { tell: () => void; element: Element | null };

/**
 * What is on the screen and a screen's height either side of it: the boxes
 * found there (`near`), and those so tall that only some of what they hold is
 * there (`through`) — a toggle opened on 30,000 lines is one line of the page.
 */
type Reach = { root: HTMLElement; near: Set<Element>; through: Set<Element> };

type Pace = {
  root: HTMLElement;
  waiting: Map<() => void, Waiting>;
  near: Reach | null;
  // Whether views near the screen may be among those waiting: looked for once after the screen moves or views come.
  nearWaiting: boolean;
  drawing: boolean;
  scrolled: boolean;
  stopScroll: (() => void) | null;
};

const paces = new WeakMap<HTMLElement, Pace>();

/** A box taller than this many screens is looked into for what of it is near. */
const TALL = 3;
/** Boxes up to this many side by side are each read; more are searched by halves. */
const FEW = 32;

/**
 * The boxes of `root` on the screen and a screen's height either side of it,
 * found by halves among its lines, and among the lines inside one of them as
 * tall as several screens (a long toggle's, a long list's): a few boxes read.
 * Each line of such a toggle counted as near with the toggle drew all 30,000
 * of its lines in one task when the page turned read-only.
 */
function nearLines(root: HTMLElement): Reach {
  const reach: Reach = { root, near: new Set(), through: new Set() };
  const height = window.innerHeight || 800;
  const top = -height, bottom = 2 * height;
  const take = (line: Element, box: DOMRect, depth: number) => {
    if (box.bottom < top || box.top > bottom) return;
    // A box drawn as its children (display: contents) has none of its own.
    const tall = box.height > TALL * height || !box.width && !box.height;
    if (tall && line.childElementCount && depth < 64) {
      reach.through.add(line);
      look(line, depth + 1);
    } else reach.near.add(line);
  };
  const look = (parent: Element, depth: number) => {
    const lines = parent.children, count = lines.length;
    if (count <= FEW) {
      for (let at = 0; at < count; at += 1) take(lines[at], lines[at].getBoundingClientRect(), depth);
      return;
    }
    // The first line whose foot is below the top of the reach.
    let low = 0, high = count;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (lines[middle].getBoundingClientRect().bottom < top) low = middle + 1; else high = middle;
    }
    for (let at = low; at < count; at += 1) {
      const box = lines[at].getBoundingClientRect();
      if (box.top > bottom) break;
      take(lines[at], box, depth);
    }
  };
  look(root, 0);
  return reach;
}

/**
 * Whether an element is near the screen: inside a near box, or a tall box
 * itself, whose own parts — a toggle's title — stand there. Inside a tall box
 * but in none of its near lines, it is far; outside the editor, it is drawn
 * at once.
 */
function isNear(reach: Reach, element: Element | null) {
  if (!element || element === reach.root || reach.through.has(element)) return true;
  for (let at: Element | null = element; at; at = at.parentElement) {
    if (at === reach.root) return false;
    if (reach.near.has(at)) return true;
    if (reach.through.has(at)) return false;
  }
  return true;
}

function follow(pace: Pace) {
  if (pace.stopScroll) return;
  const scrolled = () => { pace.scrolled = true; };
  window.addEventListener("scroll", scrolled, { capture: true, passive: true });
  window.addEventListener("resize", scrolled);
  pace.stopScroll = () => {
    window.removeEventListener("scroll", scrolled, { capture: true });
    window.removeEventListener("resize", scrolled);
  };
}

function done(pace: Pace) {
  pace.stopScroll?.();
  pace.stopScroll = null;
  pace.near = null;
  pace.drawing = false;
}

/** The waiting views in the order they draw: those near the screen first. */
function* inTurn(pace: Pace) {
  if (pace.scrolled || !pace.near) {
    pace.scrolled = false;
    pace.near = nearLines(pace.root);
    pace.nearWaiting = true;
  }
  const near = pace.near;
  if (pace.nearWaiting) {
    for (const [key, waiting] of pace.waiting) if (isNear(near, waiting.element)) yield key;
    pace.nearWaiting = false;
  }
  for (const key of pace.waiting.keys()) yield key;
}

async function draw(pace: Pace) {
  pace.drawing = true;
  while (pace.waiting.size) {
    await yieldToOtherWork();
    if (!pace.root.isConnected) {
      // A page gone: what waited is told, for views that still draw elsewhere.
      const all = [...pace.waiting.values()];
      pace.waiting.clear();
      for (const waiting of all) waiting.tell();
      break;
    }
    const start = performance.now();
    const order = inTurn(pace);
    while (performance.now() - start < PIECE_MS) {
      const step: Waiting[] = [];
      for (let next = order.next(); !next.done; next = order.next()) {
        const waiting = pace.waiting.get(next.value);
        if (!waiting) continue;
        pace.waiting.delete(next.value);
        step.push(waiting);
        if (step.length >= STEP) break;
      }
      if (!step.length) break;
      flushSync(() => { for (const waiting of step) waiting.tell(); });
    }
  }
  done(pace);
}

/**
 * Tells node views of `root` of a change: all at once when they are few,
 * else those whose element is near the screen at once and the rest a piece
 * at a time (a view with no element drawn is told at once). Views still
 * waiting from an earlier change are told with these as their turn comes.
 */
export function tellNodeViews(root: HTMLElement | null | undefined, views: ReadonlyArray<{ tell: () => void; element: Element | null }>) {
  const pace = root ? paces.get(root) : undefined;
  if (!root || (views.length <= PACED_FROM && !pace?.waiting.size)) {
    for (const view of views) view.tell();
    return;
  }
  let paced = pace;
  if (!paced) paces.set(root, paced = { root, waiting: new Map(), near: null, nearWaiting: false, drawing: false, scrolled: false, stopScroll: null });
  if (!paced.near || paced.scrolled) {
    paced.scrolled = false;
    paced.near = nearLines(root);
    paced.nearWaiting = true;
  }
  const now: Array<() => void> = [];
  for (const view of views) {
    paced.waiting.delete(view.tell);
    if (isNear(paced.near, view.element)) now.push(view.tell);
    else paced.waiting.set(view.tell, { tell: view.tell, element: view.element });
  }
  if (paced.waiting.size && !paced.drawing) {
    follow(paced);
    void draw(paced);
  } else if (!paced.waiting.size && !paced.drawing) done(paced);
  for (const tell of now) tell();
}
