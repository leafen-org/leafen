// The rows of a long list drawn as they come, not all at once: with the list,
// the rows a window holds; a frame after, the next slice, and so on, each
// slice drawn so a press meanwhile goes first. A row once drawn stays drawn
// where the list keeps it, so a list read again, sorted or changed draws only
// its new rows, a few at once and many a slice a frame; what the keyboard or
// the pick is on is always drawn, with the rows before it.
import { startTransition, useEffect, useLayoutEffect, useRef, useState } from "react";

/** New rows a frame draws after the first. */
const SLICE = 20;
/** New rows any drawing takes at once: an item made, moved in or put back shows with the press that brought it. */
const FEW = 4;

/** The rows a window holds at the list's density, and two more. */
function screenful(): number {
  const row = parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--row")) || 48;
  return Math.ceil((window.innerHeight || 900) / row) + 2;
}

/** The items to draw now, in the list's order: those drawn before, the needed, and as many new as this frame takes. */
export function useDrawnRows<T extends { id: string }>(items: T[], needed: (item: T) => boolean): T[] {
  const drawn = useRef(new Set<string>());
  const [screen] = useState(screenful);
  // Each slice granted lets the drawing after it take one more slice of new rows.
  const [granted, setGranted] = useState(0);
  const spent = useRef(-1);
  let kept = 0;
  for (const item of items) if (drawn.current.has(item.id)) kept += 1;
  // A screen is filled at once: a list just come, or one whose rows all changed.
  const allowed = Math.max(FEW, screen - kept, granted !== spent.current ? SLICE : 0);
  // What is needed is drawn with every row before it, so it stays where it is as the rest comes.
  let last = -1;
  items.forEach((item, index) => void (needed(item) && (last = index)));
  const shown: T[] = [];
  let fresh = 0;
  items.forEach((item, index) => {
    if (index <= last || drawn.current.has(item.id)) shown.push(item);
    else if (fresh < allowed) (shown.push(item), (fresh += 1));
  });
  const waiting = items.length - shown.length;
  useLayoutEffect(() => {
    drawn.current = new Set(shown.map((item) => item.id));
    spent.current = granted;
  });
  useEffect(() => {
    if (!waiting) return;
    // After the frame this drawing makes: the next slice, which a press may come before.
    let later = 0;
    const frame = window.requestAnimationFrame(() => {
      later = window.setTimeout(() => startTransition(() => setGranted((times) => times + 1)));
    });
    return () => {
      window.cancelAnimationFrame(frame);
      window.clearTimeout(later);
    };
  }, [waiting, granted]);
  return shown;
}
