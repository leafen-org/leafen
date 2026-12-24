import { motionSafeScrollBehavior } from "./motion";
import { scrollingAncestor } from "./useWindowedRows";

// A page stands still once it hasn't moved for this many frames; it is looked at this long at most.
const STILL_FRAMES = 4;
const MOST_MS = 3_000;
const TAKEN = ["wheel", "touchmove", "pointerdown", "keydown"] as const;

/**
 * Brings a line of a long list drawn a part at a time (useWindowedRows.ts) to
 * the middle of what scrolls it, and sees that it comes to stand there: the
 * list writes its own place as it finishes going to a line, and as the lines
 * drawn on the way turn out higher than they were taken for, and a smooth
 * scroll under way ends where it is then — in Safari with the first such
 * write, its line at the window's foot. So once the page stands still the line
 * is put in the middle at once where it isn't. `line` is the line as it is
 * drawn now, or null, and `draw` has the list draw it. Whoever scrolls, presses
 * or types meanwhile has the page to themselves. Returns what stops it.
 */
export function bringToMiddle(line: () => HTMLElement | null, draw: () => void): () => void {
  const until = performance.now() + MOST_MS;
  let frame = 0, still = 0, last = Number.NaN, began = false;
  const scrolled = (element: HTMLElement) => scrollingAncestor(element)?.scrollTop ?? window.scrollY;
  const to = (element: HTMLElement, behavior: ScrollBehavior) => element.scrollIntoView({ block: "center", inline: "nearest", behavior });
  const stop = () => {
    window.cancelAnimationFrame(frame);
    for (const type of TAKEN) window.removeEventListener(type, stop, true);
  };
  const look = () => {
    frame = window.requestAnimationFrame(look);
    if (performance.now() > until) return stop();
    const element = line();
    if (!element) {
      still += 1;
      if (still % STILL_FRAMES === 0) draw();
      return;
    }
    if (!began) {
      began = true;
      to(element, motionSafeScrollBehavior());
    }
    const at = scrolled(element);
    still = at === last ? still + 1 : 0;
    last = at;
    if (still < STILL_FRAMES) return;
    to(element, "auto");
    if (Math.abs(scrolled(element) - at) < 1) stop();
    else still = 0;
  };
  for (const type of TAKEN) window.addEventListener(type, stop, { capture: true, passive: true });
  if (!line()) draw();
  frame = window.requestAnimationFrame(look);
  return stop;
}

/**
 * Brings words drawn already to the middle of what scrolls them: their own
 * element, or, where that is too tall to say where in it they are, the words
 * themselves. Returns what stops it.
 */
export function bringRangeToMiddle(range: Range): () => void {
  const { startContainer } = range;
  const element = startContainer instanceof HTMLElement ? startContainer : startContainer.parentElement;
  if (!element) return () => undefined;
  const scroller = scrollingAncestor(element), height = scroller?.clientHeight ?? window.innerHeight;
  if (element.getBoundingClientRect().height <= height / 2) return bringToMiddle(() => element.isConnected ? element : null, () => undefined);
  const words = range.getBoundingClientRect(), top = scroller?.getBoundingClientRect().top ?? 0;
  (scroller ?? window).scrollBy({ top: words.top + words.height / 2 - top - height / 2, behavior: motionSafeScrollBehavior() });
  return () => undefined;
}
