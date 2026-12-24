// A thread opens with its last reply at the foot of its pane, the box after it,
// or whole where it fits; read to its end it stays at its end as a reply comes
// or the box grows: the box stays in sight. One read higher up, or one that
// doesn't fill its pane yet, stays where it is.
import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// Whether a list that grew by so much was at its end before, filling its pane.
const wasAtEnd = (list: HTMLElement, grown: number) =>
  list.scrollHeight - grown > list.clientHeight + 1 && list.scrollHeight - grown - list.scrollTop - list.clientHeight < 2;

// What a thread's pane ends with after its last reply: its box, or what stands
// in the box's place.
const FOOT = ":scope > :is(.m-composer, .m-archived-bar, .m-join-card)";
// How long what comes late into an opened thread — a picture, a card — is made room for.
const SETTLES_MS = 3000;

/** Opens a thread at its last reply, once its replies are read (whole); left
 * there as its pictures and cards come, till the reader does something in it. */
export function useOpensAtEnd(body: RefObject<HTMLDivElement | null>, whole: boolean, place: string) {
  useLayoutEffect(() => {
    const list = body.current;
    if (!whole || !list) return;
    const settle = () => {
      const last = list.querySelector(FOOT)?.previousElementSibling ?? list.lastElementChild;
      const under = (last?.getBoundingClientRect().bottom ?? 0) - list.getBoundingClientRect().bottom;
      if (under > 0) list.scrollTop += under;
    };
    settle();
    const grows = new ResizeObserver(settle);
    for (const row of list.children) if (!row.matches(".m-composer")) grows.observe(row);
    const left = () => {
      window.clearTimeout(late);
      grows.disconnect();
      for (const kind of DOES) list.removeEventListener(kind, left);
    };
    const late = window.setTimeout(left, SETTLES_MS);
    for (const kind of DOES) list.addEventListener(kind, left, { passive: true });
    return left;
  }, [whole, place]);
}
const DOES = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/** Keeps the thread's list at its end while it was there (on: its box is in
 * the list); answers what to call as the list is scrolled. place: the
 * thread, replies: how many it shows. */
export function useKeptAtEnd(body: RefObject<HTMLDivElement | null>, on: boolean, place: string, replies: number): () => void {
  const end = useRef(false);
  const look = () => {
    const list = body.current;
    end.current = Boolean(list && wasAtEnd(list, 0));
  };
  useLayoutEffect(() => {
    const list = body.current;
    if (on && end.current && list) list.scrollTop = list.scrollHeight;
  }, [replies]);
  useEffect(() => {
    end.current = false;
    const list = body.current;
    const box = list?.querySelector<HTMLElement>(":scope > .m-composer");
    if (!on || !list || !box) return;
    // The box's growth is measured against its height before, so a scroll
    // not yet told doesn't make it seem away from the end.
    let tall = box.offsetHeight;
    const grows = new ResizeObserver(() => {
      const grown = box.offsetHeight - tall;
      tall = box.offsetHeight;
      if (grown > 0 && wasAtEnd(list, grown)) list.scrollTop = list.scrollHeight;
    });
    grows.observe(box);
    return () => grows.disconnect();
  }, [on, place]);
  return look;
}
