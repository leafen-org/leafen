import { useEffect, type RefObject } from "react";

/**
 * Keeps the section shown in sight in the list of them, which scrolls
 * sideways on a phone: as another is chosen, and once the sections the
 * person's access adds have come in (`list` names those there).
 */
export function useSelectedInSight(listRef: RefObject<HTMLElement | null>, section: string, list: string) {
  useEffect(() => {
    const nav = listRef.current;
    if (!nav) return;
    const revealSelection = () => nav.querySelector("[aria-current='page']")?.scrollIntoView({ block: "nearest", inline: "nearest" });
    // The observer's first notice, once the frame drawing the section has
    // laid it out and before it paints, brings the item in sight: brought
    // there as the draw ended, it made the browser work out the new section's
    // styles and layout there and then. Crossing the phone
    // boundary changes the scroll axis without selecting another section:
    // later notices keep the current item reachable in that new layout too.
    const observer = new ResizeObserver(revealSelection);
    observer.observe(nav);
    return () => observer.disconnect();
  }, [listRef, section, list]);
}
