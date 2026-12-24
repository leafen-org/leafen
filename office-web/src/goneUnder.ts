// What of a home has gone up under its head as the page is scrolled: the list's
// head, which stays there, casts a shadow then and brings the button to start a
// file; and the periods whose names have gone under it in turn, the last of
// which it is titled by. Read by an observer as they cross, never on every
// scroll, however far one scroll goes.
import { useEffect, useState, type RefObject } from "react";

/** The last of `parts`, in their order, whose middle is above a line `below` the top of the home that scrolls them; -1 for none. */
function watchUnder(parts: HTMLElement[], below: number, told: (last: number) => void): () => void {
  const root = parts[0]?.closest<HTMLElement>(".home");
  if (!root) return () => undefined;
  const under = new Set<Element>();
  const watcher = new IntersectionObserver((seen) => {
    for (const { target, boundingClientRect: { top, height }, rootBounds } of seen) {
      if (rootBounds && top + height / 2 < rootBounds.top) under.add(target);
      else under.delete(target);
    }
    told(parts.reduce((last, part, at) => (under.has(part) ? at : last), -1));
  }, { root, rootMargin: `-${below}px 0px 1000000px 0px`, threshold: [0, 0.5, 1] });
  for (const part of parts) watcher.observe(part);
  return () => watcher.disconnect();
}

/** Whether the list has gone under the home's head, `top` being where it starts, while `on`. */
export function useGoneUnder(top: RefObject<HTMLElement | null>, head: RefObject<HTMLElement | null>, on: boolean): boolean {
  const [gone, setGone] = useState(false);
  useEffect(() => {
    if (!on || !top.current) return setGone(false);
    return watchUnder([top.current], head.current?.offsetHeight ?? 0, (last) => setGone(last === 0));
  }, [top, head, on]);
  return gone;
}

/** Which of the periods named in the list — `of` tells them apart — went under the list's own head last; -1 while none has. */
export function useLastUnder(list: RefObject<HTMLElement | null>, head: RefObject<HTMLElement | null>, listHead: RefObject<HTMLElement | null>, of: string): number {
  const [last, setLast] = useState(-1);
  useEffect(() => {
    setLast(-1);
    const named = [...(list.current?.querySelectorAll<HTMLElement>(".period") ?? [])];
    return watchUnder(named, (head.current?.offsetHeight ?? 0) + (listHead.current?.offsetHeight ?? 0), setLast);
  }, [list, head, listHead, of]);
  return last;
}
