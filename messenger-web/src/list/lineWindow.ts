// Which lines of a list's table are drawn: those in sight and a few beyond,
// so a long list opens and moves as a short one does. Lines are one height
// but where a field wraps its words: then each line drawn is measured as it
// stands, one not drawn yet counts as the least a line is, and where a line
// above those in sight turns out taller or shorter the place scrolled to
// moves with it, so what is in sight stays put. The table draws again only
// when what is in sight comes near the ends of what is drawn, not at each
// step of a scroll.
import { useLayoutEffect, useRef, useState, type RefObject } from "react";

// Lines drawn beyond those in sight, each way, and how near their ends
// what is in sight may come before more are drawn.
const MORE = 12;
const NEAR = 4;

type Span = { first: number; last: number };

/** The first line whose place holds y: the last start at or before it. */
function lineAt(starts: number[], y: number) {
  let low = 0;
  let high = starts.length - 2;
  while (low < high) {
    const middle = (low + high + 1) >> 1;
    if (starts[middle] <= y) low = middle;
    else high = middle - 1;
  }
  return Math.max(0, low);
}

/** keys name the table's lines in their order, each a drawn line's
 * data-line; line is a line's height, the least where measured. */
export function useLineWindow(box: RefObject<HTMLElement | null>, keys: string[], line: number, measured: boolean) {
  const sizes = useRef(new Map<string, number>());
  const [, redraw] = useState(0);
  const seen = useRef({ top: 0, height: 800 });
  const drawn = useRef<Span>({ first: 0, last: 0 });
  // Where each line starts from the first's top, and where the last ends.
  const starts = new Array<number>(keys.length + 1);
  starts[0] = 0;
  for (let at = 0; at < keys.length; at++) starts[at + 1] = starts[at] + (measured ? (sizes.current.get(keys[at]) ?? line) : line);
  const now = useRef({ starts, keys });
  now.current = { starts, keys };

  const pick = (): Span => {
    const { starts, keys } = now.current;
    const count = keys.length;
    const from = lineAt(starts, seen.current.top);
    const to = Math.min(count, lineAt(starts, seen.current.top + seen.current.height) + 1);
    const { first, last } = drawn.current;
    const enough = last <= count && last > first && (first === 0 || from - first >= NEAR) && (last === count || last - to >= NEAR) && from >= first && to <= last;
    return enough ? { first, last } : { first: Math.max(0, from - MORE), last: Math.min(count, to + MORE) };
  };
  const span = pick();
  drawn.current = span;

  // Scrolled or resized: drawn again only when more lines are wanted.
  useLayoutEffect(() => {
    const page = box.current;
    if (!page) return;
    const look = () => {
      seen.current = { top: page.scrollTop, height: page.clientHeight };
      const next = pick();
      if (next.first !== drawn.current.first || next.last !== drawn.current.last) redraw((turn) => turn + 1);
    };
    look();
    page.addEventListener("scroll", look, { passive: true });
    const sized = new ResizeObserver(look);
    sized.observe(page);
    return () => {
      page.removeEventListener("scroll", look);
      sized.disconnect();
    };
    // A table drawn anew (after a word it had none) is followed anew.
  }, [box.current]);

  // Each line drawn measured, before it is seen, and again as it grows or
  // shrinks (a message read into a cell, a field made wider).
  useLayoutEffect(() => {
    const page = box.current;
    if (!measured || !page) return;
    const measure = () => {
      const { starts, keys } = now.current;
      const lines = page.querySelectorAll<HTMLElement>(":scope > [data-line]");
      let moved = 0;
      let changed = false;
      lines.forEach((element, offset) => {
        const at = drawn.current.first + offset;
        const key = element.dataset.line ?? "";
        if (keys[at] !== key) return;
        // To the fraction, as the lines stand, so nothing in sight moves by a rounding.
        const size = element.getBoundingClientRect().height;
        const was = sizes.current.get(key) ?? line;
        if (size === was || size === 0) return;
        sizes.current.set(key, size);
        changed = true;
        if (starts[at] + was <= page.scrollTop) moved += size - was;
      });
      if (moved !== 0) page.scrollTop += moved;
      if (changed) redraw((turn) => turn + 1);
    };
    measure();
    const sized = new ResizeObserver(measure);
    page.querySelectorAll(":scope > [data-line]").forEach((element) => sized.observe(element));
    return () => sized.disconnect();
  });

  return {
    first: span.first,
    last: span.last,
    // The room the lines out of sight take, above and below those drawn.
    above: starts[span.first],
    below: starts[keys.length] - starts[span.last],
    startOf: (at: number) => starts[at] ?? 0,
    sizeOf: (at: number) => (starts[at + 1] ?? 0) - (starts[at] ?? 0),
  };
}
