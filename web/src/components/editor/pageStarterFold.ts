import { type RefObject, useLayoutEffect, useState } from "react";

/** "⋯" at the row's end and the gap before it. */
const MORE_ROOM = 32 + 8;
/** The gap between two pills. */
const PILL_GAP = 8;

/**
 * How many of the starter's pills before "⋯" fold into its menu. Notion's
 * row stays one line in the text column: the pills that don't fit there
 * beside "⋯" go, in their order, to the top of its menu, and the first one
 * always stays (seen 2026-12-06 in Chrome, 1440, 743 and 600 wide with the
 * sidebar and without, in two tabs). A row that wrapped instead grew a line
 * up over the page in a narrow window. Folded pills are drawn out of the
 * flow, unseen, so their width still reads as the row widens again.
 */
export function useStarterPillsFolded(row: RefObject<HTMLElement | null>, active: boolean, pills: number): number {
  const [folded, setFolded] = useState(0);
  useLayoutEffect(() => {
    const element = row.current;
    if (!active || !element) {
      setFolded(0);
      return;
    }
    const pillsOf = () => [...element.querySelectorAll<HTMLElement>("[data-page-starter-pill]")];
    const fit = () => {
      const room = element.clientWidth - MORE_ROOM;
      let used = 0, shown = 0;
      for (const pill of pillsOf()) {
        const next = used + (shown ? PILL_GAP : 0) + pill.offsetWidth;
        if (shown > 0 && next > room) break;
        used = next;
        shown += 1;
      }
      setFolded(pillsOf().length - shown);
    };
    fit();
    // A pill's words change its width too ("만드는 중…").
    const observer = new ResizeObserver(fit);
    for (const watched of [element, ...pillsOf()]) observer.observe(watched);
    return () => observer.disconnect();
  }, [row, active, pills]);
  return folded;
}
