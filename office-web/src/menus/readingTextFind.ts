// ⌘F in a document or a deck only read, as the original viewer's box finds:
// every match of what is sought, painted where it is drawn — all of them
// tinted and the one shown darker, by the browser's highlights, which change
// nothing of what is read — and the one shown brought into view; closing the
// box leaves it chosen. A document read is drawn whole. A deck draws a slide
// only as it comes near, so its matches are counted from the slides' own
// words in the file, and painted as their slides are drawn.
import { slideWords } from "../deckFile";
import type { Found } from "./FindBox";

const shown = () => document.querySelector<HTMLElement>(".office-stage > main.light:not([hidden])");
const slideOf = (index: number) => shown()?.querySelector<HTMLElement>(`[data-slide-index="${index}"]`) ?? null;
type Highlights = { set: (name: string, ranges: unknown) => void; delete: (name: string) => void };
const highlights = (): Highlights | null => (globalThis.CSS as unknown as { highlights?: Highlights } | undefined)?.highlights ?? null;
const Painted = (globalThis as unknown as { Highlight?: new (...ranges: Range[]) => unknown }).Highlight;

/** The places of `sought` in `words`, case aside, as the original finds by default. */
function placesIn(words: string, sought: string): number[] {
  const [lower, want] = [words.toLowerCase(), sought.toLowerCase()];
  const places: number[] = [];
  for (let from = lower.indexOf(want); want && from >= 0; from = lower.indexOf(want, from + want.length)) places.push(from);
  return places;
}

/** The ranges of `sought` in the words drawn under `root`, across the pieces they are drawn in. */
function rangesIn(root: Element, sought: string): Range[] {
  const nodes: Text[] = [];
  const starts: number[] = [];
  let words = "";
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    starts.push(words.length);
    nodes.push(node as Text);
    words += node.nodeValue ?? "";
  }
  // The piece an offset of the words falls in.
  const pieceAt = (offset: number) => {
    let [low, high] = [0, starts.length - 1];
    while (low < high) {
      const middle = (low + high + 1) >> 1;
      if (starts[middle] <= offset) low = middle;
      else high = middle - 1;
    }
    return low;
  };
  return placesIn(words, sought).map((from) => {
    const range = document.createRange();
    const [first, last] = [pieceAt(from), pieceAt(from + sought.length - 1)];
    range.setStart(nodes[first], from - starts[first]);
    range.setEnd(nodes[last], from + sought.length - starts[last]);
    return range;
  });
}

/** What the box found and shows; null once it is closed. */
let marks: { sought: string; now: Range | null; deck: boolean } | null = null;
/**
 * The matches of what is drawn, by the piece of the page they are in — the document read, or a slide of a deck —:
 * found as the piece is first painted and kept till it is drawn anew, so that a scroll paints them again without
 * reading the words again.
 */
let held = new WeakMap<Element, Range[]>();
let watched: MutationObserver | null = null;

/** Paints the matches drawn — in a deck, those of the slides drawn —, the one shown darker. */
function paint(): void {
  const painted = highlights();
  if (!painted || !Painted) return;
  const read = shown();
  if (!marks || !read) {
    painted.delete("leafen-found");
    painted.delete("leafen-found-now");
    return;
  }
  const { sought, now } = marks;
  const roots = marks.deck ? [...read.querySelectorAll("[data-slide-index]")] : [read];
  const ranges = roots.flatMap((root) => held.get(root) ?? (held.set(root, rangesIn(root, sought)), held.get(root)!));
  painted.set("leafen-found", new Painted(...ranges.filter((range) => !now || range.compareBoundaryPoints(Range.START_TO_START, now) !== 0)));
  if (now) painted.set("leafen-found-now", new Painted(now));
  else painted.delete("leafen-found-now");
}

let painting = 0;
/** Paints again once what is drawn has changed — a deck drawing more of itself as it is scrolled —, the pieces changed read again. */
const drawn = (changes: MutationRecord[]) => {
  for (const { target } of changes) {
    const at = target instanceof Element ? target : target.parentElement;
    const piece = marks?.deck ? at?.closest("[data-slide-index]") : shown();
    if (piece) held.delete(piece);
  }
  window.cancelAnimationFrame(painting);
  painting = window.requestAnimationFrame(paint);
};
/** Watches what is read for what is drawn anew while the box is open. */
function watch(read: HTMLElement | null): void {
  watched?.disconnect();
  held = new WeakMap();
  watched = read ? new MutationObserver(drawn) : null;
  watched?.observe(read!, { childList: true, subtree: true, characterData: true });
}

const frame = () => new Promise((next) => window.requestAnimationFrame(next));

/** ⌘F's search in the document or the deck read: how many matches, and how the one at an index is shown. */
export async function findInText(text: string, deck: Uint8Array | null): Promise<Found> {
  const read = shown();
  watch(read);
  if (!deck) {
    const ranges = read && text ? rangesIn(read, text) : [];
    if (read) held.set(read, ranges);
    marks = { sought: text, now: null, deck: false };
    paint();
    return {
      count: ranges.length, first: ranges.length ? 0 : -1,
      go: async (at) => {
        if (!marks) return;
        marks.now = ranges[at] ?? null;
        paint();
        marks.now?.startContainer.parentElement?.scrollIntoView({ block: "center", inline: "nearest" });
      },
    };
  }
  const words = text ? await slideWords(deck).catch(() => []) : [];
  // Each match as its slide and which of the slide's it is.
  const found = words.flatMap((slide, index) => placesIn(slide, text).map((_, nth) => [index, nth] as const));
  marks = { sought: text, now: null, deck: true };
  paint();
  return {
    count: found.length, first: found.length ? 0 : -1,
    go: async (at) => {
      if (!marks) return;
      const [index, nth] = found[at];
      // Only the deck scrolls to the slide: the stage round it hides what overflows it, and would move with a slide brought into view.
      const [deck, shownSlide] = [shown(), slideOf(index)];
      if (deck && shownSlide) deck.scrollTo({ top: shownSlide.offsetTop - (deck.clientHeight - shownSlide.offsetHeight) / 2 });
      // Drawn as it comes into view: the match is painted once it is.
      for (const until = performance.now() + 3_000; !slideOf(index)?.querySelector(":scope > div > *") && performance.now() < until; ) await frame();
      const slide = slideOf(index);
      marks.now = slide ? (rangesIn(slide, text)[nth] ?? null) : null;
      paint();
    },
  };
}

/** The box is closed: the match shown is chosen, as the original's, and nothing stays painted. */
export function stopTextFinding(): void {
  const now = marks?.now;
  watch(null);
  marks = null;
  paint();
  if (!now) return;
  const chosen = window.getSelection();
  chosen?.removeAllRanges();
  chosen?.addRange(now);
}
