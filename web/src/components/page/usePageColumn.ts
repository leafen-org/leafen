import { useLayoutEffect, type RefObject } from "react";
import { scrollbarWidth } from "../comments/marginDiscussionLayout";
import { holdStyleWrite } from "../database/heldStyleWrites";
import { useBlockHoverReach } from "../editor/useBlockHoverReach";
import { watchPageSize } from "./pageSizeWatch";
import { glideDocStartWithPeekRoom } from "./docStartGlide";
import { takesPeekRoom } from "../shell/usePeekRoom";
import { tellPageRoom } from "./pageRoom";
import { holdsPageHead } from "@/lib/pointerHover";
import { scrollbarRoom } from "@/lib/scrollbarRoom";
import styles from "./pageColumn.module.css";

/**
 * A page document's column of blocks, a page's, a database page's or a
 * preview's: the pointer beside a block is on it (useBlockHoverReach), and
 * where the document keeps a page's column (`column`: a page, or a database
 * page opened as a full page) it is marked (pageColumn.module.css) and told how
 * wide its page is (--page-width), how much narrower a scrollbar would
 * leave it if none stands (--page-scrollbar-room) and the room it gives a
 * side peek beside it (--page-peek-room), as the page's width or its
 * scrollbar changes: its blocks keep to the page as if a scrollbar stood
 * whether one does or not, while its title
 * takes what the page has (pageColumn.module.css); the blocks that may reach
 * past the column are told the page's width themselves (pageRoom.ts). The column and its page
 * carry the mark of the room a side peek is given (takesPeekRoom). A
 * preview's blocks keep its column.
 */
export function usePageColumn(ref: RefObject<HTMLElement | null>, column = true) {
  useBlockHoverReach(ref);
  // Its head keeps its buttons away under a pointer a close left on it (pointerHover.ts).
  useLayoutEffect(() => holdsPageHead(ref.current), [ref]);
  useLayoutEffect(() => {
    const element = ref.current;
    const page = element?.parentElement;
    if (!element || !page || !column) return;
    // Measured, then written once the page's other measures are done too (pageSizeWatch).
    function measure(write: (change: () => void) => void = holdStyleWrite) {
      if (!element || !page) return;
      const width = page.clientWidth;
      const room = Math.max(0, scrollbarRoom() - scrollbarWidth(page));
      // The room the page gives a side peek beside it (AppShell), so what
      // keeps the page's own width behind it can (PageView.module.css).
      const main = page.closest<HTMLElement>("[data-app-main]");
      const given = main ? parseFloat(getComputedStyle(main).marginInlineEnd) || 0 : 0;
      // With the page's width it is the whole of what the two share, the same at every frame of the peek's motion: that width is
      // read in whole pixels, and the two rounded apart gave a column as wide as both a pixel more or less from frame to frame.
      const peekRoom = given ? Math.round(page.getBoundingClientRect().width + given) - page.offsetWidth : 0;
      const start = glide.follow(width);
      write(() => {
        element.style.setProperty("--page-width", `${width}px`);
        element.style.setProperty("--page-scrollbar-room", `${room}px`);
        element.style.setProperty("--page-peek-room", `${peekRoom}px`);
        tellPageRoom(element, { width, scrollbarRoom: room });
        start?.();
      });
    }
    // Its text goes with a side peek's room as it does beside its discussions (docStartGlide.ts).
    const glide = glideDocStartWithPeekRoom(element, () => measure((change) => change()));
    measure((change) => change());
    element.classList.add(styles.column);
    const stop = watchPageSize(page, measure);
    const columnRoom = takesPeekRoom(element), pageRoom = takesPeekRoom(page);
    return () => {
      stop();
      glide.stop();
      columnRoom();
      pageRoom();
      tellPageRoom(element, null);
      element.classList.remove(styles.column);
    };
  }, [ref, column]);
}
