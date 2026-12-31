import { useCallback, useLayoutEffect, useRef, type RefObject } from "react";

/** Where someone stood as what is drawn was about to change: at the part, and with the keyboard in it. */
export type MovePlace = { at: boolean; typing: boolean };

/**
 * Keeps the part of the settings that moves a workspace before the person who
 * is at it as its move begins, goes on and ends. Its rows — everyone paired,
 * each on a line — give way to a line or two then, and the window, its scroll
 * where it was, showed what stands below: the one who had just pressed the
 * button saw other settings, and neither that the move went on nor what came
 * of it. `look` tells where they stand, asked before what is drawn changes;
 * `keep` is told it with the change. They are at it when most of what shows
 * of it is in sight; someone reading another part isn't moved. The keyboard,
 * on a button that went with the rows, stays in the part.
 */
export function useMoveKeptInSight(part: RefObject<HTMLElement | null>, drawn: string) {
  const kept = useRef<MovePlace | null>(null), before = useRef(drawn);
  const look = useCallback((): MovePlace => {
    const section = part.current;
    return { at: section !== null && mostlyInSight(section), typing: section?.contains(document.activeElement) === true };
  }, [part]);
  const keep = useCallback((place: MovePlace) => { kept.current = place; }, []);
  useLayoutEffect(() => {
    const place = kept.current, section = part.current, changed = before.current !== drawn;
    kept.current = null;
    before.current = drawn;
    if (!changed || !place || !section) return;
    if (place.typing && !section.contains(document.activeElement)) section.focus({ preventScroll: true });
    if (place.at) section.scrollIntoView({ block: "nearest" });
  });
  return { look, keep };
}

/** Whether at least half of an element, or of the box it scrolls in, is it in sight. */
function mostlyInSight(element: HTMLElement): boolean {
  let top = 0, bottom = window.innerHeight;
  for (let box = element.parentElement; box; box = box.parentElement) {
    if (!/auto|scroll|hidden/u.test(getComputedStyle(box).overflowY)) continue;
    const sides = box.getBoundingClientRect();
    top = Math.max(top, sides.top);
    bottom = Math.min(bottom, sides.bottom);
  }
  const { top: first, bottom: last, height } = element.getBoundingClientRect();
  return Math.min(last, bottom) - Math.max(first, top) >= Math.min(height, bottom - top) / 2;
}
