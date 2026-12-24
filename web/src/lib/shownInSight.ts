/**
 * A list that comes up under its field, brought into sight in a window that
 * scrolls on a low screen: above the buttons at its foot, as far as the
 * window's scroll-padding says. The ref of the list.
 */
export function shownInSight(list: HTMLElement | null) {
  list?.scrollIntoView({ block: "nearest" });
}
