import { useLayoutEffect, useRef } from "react";

/**
 * A view switched to — another tab, or one just made — shows its table from
 * its first column, whatever the view before it was scrolled sideways to.
 * The views of a database share one table box where they are alike
 * (TableGrid), which kept the place the last one was scrolled to; it is put
 * back at its start in the frame the view switches, before it is drawn. Its
 * own page's bar follows it there (OwnPageViewBar).
 */
export function useViewSwitchOpensAtStart(panelId: string) {
  const shown = useRef(panelId);
  useLayoutEffect(() => {
    if (shown.current === panelId) return;
    shown.current = panelId;
    // Only a box its scrolling marked as scrolled (TableGrid's data-scrolled), so no layout is read in the press.
    for (const box of document.getElementById(panelId)?.querySelectorAll<HTMLElement>('[data-table-scroll][data-scrolled="true"]') ?? []) {
      box.scrollLeft = 0;
    }
  }, [panelId]);
}
