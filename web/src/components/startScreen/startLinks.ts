import { useLayoutEffect, useState, type RefObject } from "react";

/** A way at the end of the start screen's foot line (StartBar.tsx), or a row of its "⋯" where the line has no room for it. */
export type StartLink = {
  key: string;
  label: string;
  /** What is counted there, said after it: how many agents are connected, how many newer versions wait. */
  count?: string;
  /** Something newer waits there, in words: a dot says so, or the count in its colour where there is one. */
  waits?: string;
  disabled?: boolean;
  run(): void;
  attributes?: Record<`data-${string}`, string | number | boolean | undefined>;
};

/** How many of the widths, from the first on, fit in `room`, `more` standing after them where not all do. */
export function fitting(widths: readonly number[], gap: number, more: number, room: number): number {
  const all = widths.reduce((sum, width) => sum + width, 0) + gap * Math.max(0, widths.length - 1);
  if (all <= room) return widths.length;
  let taken = more, fits = 0;
  for (const width of widths) {
    taken += width + gap;
    if (taken > room) break;
    fits += 1;
  }
  return fits;
}

/**
 * How many of the links drawn in `line` (data-start-link) stand in it, the
 * rest folding from the last on into its "⋯" (data-start-more): worked out
 * from their own widths before they are first seen, and again as the line,
 * their words or their number change. Those that don't fit stay drawn, out of
 * sight, so they are measured without being shown.
 */
export function useFittingLinks(line: RefObject<HTMLElement | null>, links: readonly StartLink[]): number {
  const [fits, setFits] = useState(links.length);
  const keys = links.map(({ key }) => key).join(" ");
  useLayoutEffect(() => {
    const element = line.current;
    if (!element) return undefined;
    const drawn = [...element.querySelectorAll<HTMLElement>("[data-start-link]")];
    const more = element.querySelector<HTMLElement>("[data-start-more]");
    const measure = () => setFits(fitting(drawn.map((link) => link.offsetWidth), parseFloat(getComputedStyle(element).columnGap) || 0,
      more?.offsetWidth ?? 0, element.clientWidth));
    measure();
    const watch = new ResizeObserver(measure);
    for (const each of [element, ...drawn]) watch.observe(each);
    return () => watch.disconnect();
  }, [keys, line]);
  return Math.min(fits, links.length);
}
