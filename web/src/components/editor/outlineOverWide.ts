import { useEffect, useState, type RefObject } from "react";
import { watchPageSize } from "../page/pageSizeWatch";
import { followOutlinePage, outlineScope } from "./outlineFollow";

/**
 * What a page draws past its text's column: a table or a database's view
 * across the page (usePageWideSimpleTable, usePageWideTable) and a framed
 * block sized past it (framePastColumn). Which of them reach the marks is
 * read from where they stand, not from what they are.
 */
const WIDE = '[data-page-wide="true"], [data-past-column]';
/** The marks' box goes on this far under the last of them (FloatingPageOutline.module.css .indicators). */
const ROOM_UNDER_MARKS = 24;

/**
 * Whether a block drawn wider than the page's text stands where the floating
 * outline's marks do, over their box's width (from 56px inside the scroll
 * area) and between the first and the last: a table whose top is 10px under
 * the last mark leaves the outline in sight, one at it doesn't, and neither
 * does a picture wider than the text that ends short of the marks' box.
 *
 * Only the blocks drawn wide are read as the page scrolls or one changes its
 * size, none in a page without one: each is known by the mark it is drawn
 * wide by.
 */
export function useOutlineOverWideBlock(place: RefObject<HTMLElement | null>, marks: RefObject<HTMLElement | null>, shown: boolean) {
  const [over, setOver] = useState(false);
  useEffect(() => {
    const scope = outlineScope(place);
    if (!shown || !scope) return;
    const wide = new Map<HTMLElement, () => void>();
    const add = (view: HTMLElement) => { if (!wide.has(view)) wide.set(view, watchPageSize(view, () => page?.update())); };
    const drop = (view: HTMLElement) => { wide.get(view)?.(); wide.delete(view); };
    const read = () => {
      const box = marks.current?.getBoundingClientRect();
      setOver(Boolean(box?.height) && [...wide.keys()].some((view) => {
        if (!view.isConnected) { drop(view); return false; }
        const block = (view.closest("[data-block-id]") ?? view).getBoundingClientRect();
        if (!block.height || block.top > box!.bottom - ROOM_UNDER_MARKS || block.bottom < box!.top) return false;
        const { left, right } = view.getBoundingClientRect();
        return right > box!.left && left < box!.right;
      }));
    };
    let page: ReturnType<typeof followOutlinePage> | undefined;
    const follow = () => {
      if (page) page.update();
      else if (wide.size) page = followOutlinePage(scope, read);
    };
    // One is marked where it stands, or put in the page already marked, as a
    // block drawn before it is put there. A line moved over or under one moves
    // it with no scroll and the page as tall as it was, so any block put in
    // the page has them read again.
    const drawn = new MutationObserver((changes) => {
      const views = changes.flatMap(({ type, target, addedNodes }) => type === "attributes" ? [target as HTMLElement]
        : [...addedNodes].flatMap((node) => !(node instanceof HTMLElement) ? []
          : [...(node.matches(WIDE) ? [node] : []), ...node.querySelectorAll<HTMLElement>(WIDE)]));
      for (const view of views) if (view.matches(WIDE)) add(view); else drop(view);
      follow();
    });
    drawn.observe(scope, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-page-wide", "data-past-column"] });
    scope.querySelectorAll<HTMLElement>(WIDE).forEach(add);
    follow();
    return () => { drawn.disconnect(); page?.stop(); [...wide.keys()].forEach(drop); setOver(false); };
  }, [place, marks, shown]);
  return over;
}
