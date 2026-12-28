import { useEffect, useState, type RefObject } from "react";
import { followOutlinePage, outlineScope } from "./outlineFollow";

/** A table or a database's view drawn across the page, past its text (usePageWideSimpleTable, usePageWideTable). */
const WIDE = '[data-page-wide="true"]';
/** The marks' box goes on this far under the last of them (FloatingPageOutline.module.css .indicators). */
const ROOM_UNDER_MARKS = 24;

/**
 * Whether a block drawn wider than the page's text stands beside the floating
 * outline's marks, from the first to the last, where the marks would lie over
 * its cells: a table whose top is 10px under the last mark leaves the outline
 * in sight, one at it doesn't. A block within the text's width never does.
 *
 * Only the blocks drawn wide are read as the page scrolls, none in a page
 * without one: each is known by the mark it is drawn wide by.
 */
export function useOutlineOverWideBlock(place: RefObject<HTMLElement | null>, marks: RefObject<HTMLElement | null>, shown: boolean) {
  const [over, setOver] = useState(false);
  useEffect(() => {
    const scope = outlineScope(place);
    if (!shown || !scope) return;
    const wide = new Set(scope.querySelectorAll<HTMLElement>(WIDE));
    const read = () => {
      const box = marks.current?.getBoundingClientRect();
      setOver(Boolean(box?.height) && [...wide].some((view) => {
        if (!view.isConnected) { wide.delete(view); return false; }
        const block = (view.closest("[data-block-id]") ?? view).getBoundingClientRect();
        return block.height > 0 && block.top <= box!.bottom - ROOM_UNDER_MARKS && block.bottom >= box!.top;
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
      for (const view of views) if (view.matches(WIDE)) wide.add(view); else wide.delete(view);
      follow();
    });
    drawn.observe(scope, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-page-wide"] });
    follow();
    return () => { drawn.disconnect(); page?.stop(); setOver(false); };
  }, [place, marks, shown]);
  return over;
}
