// A view of the drive in two parts: what names it, narrows it or says what is
// picked stands still, and its list alone scrolls, under that. So nothing of a
// list shows over or beside a bar, however tall the view's head is and
// whatever stands in it.
import { useLayoutEffect, useRef, type ReactNode, type SyntheticEvent } from "react";

/** What stands still over the list: the view's head, and its chips, search or pick under that. */
export function ViewTop({ children }: { children: ReactNode }) {
  return <div className="view-top">{children}</div>;
}

/** What scrolls: from its top again once it is the list of another place (`of`), a folder opened from a folder. */
export function ViewList({ of, children }: { of?: string; children: ReactNode }) {
  const list = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => void list.current?.scrollTo(0, 0), [of]);
  return <div className="view-scroll" ref={list}>{children}</div>;
}

/**
 * Whether a press is on none of the view's items, so what is picked is let go: on its own ground, or anywhere on the
 * list's head — a column's name, the button with every order —, whose press orders the list anew.
 */
export const offItems = (event: SyntheticEvent): boolean =>
  event.target instanceof Element && event.currentTarget.contains(event.target) &&
  (event.target.matches(".file-view, .view-scroll") || event.target.closest(".file-head, .sort-row") !== null);
