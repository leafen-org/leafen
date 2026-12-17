import styles from "./pageColumn.module.css";

/** A page's width and how much narrower a scrollbar would leave it if none stands (usePageColumn's measures). */
export type PageRoom = { width: number; scrollbarRoom: number };

// What each page's column of blocks was last told.
const told = new WeakMap<Element, PageRoom>();
// The blocks that read it, under whichever page.
const readers = new Set<HTMLElement>();

/**
 * Whether a block stands straight under its page, not inside another block
 * (a synced block's own blocks keep to their column).
 */
function underPage(block: HTMLElement) {
  return block.isConnected && block.parentElement?.closest("[data-block-id]") === null;
}

function tell(block: HTMLElement, room: PageRoom | undefined) {
  if (!room) {
    block.style.removeProperty("--page-width");
    block.style.removeProperty("--page-scrollbar-room");
    return;
  }
  block.style.setProperty("--page-width", `${room.width}px`);
  block.style.setProperty("--page-scrollbar-room", `${room.scrollbarRoom}px`);
}

/**
 * The page's width as the blocks straight under it whose box may reach past
 * its column read it — a picture's, a video's, a PDF's and an embed's
 * (pageColumn.module.css, [data-page-room]): told to each of them, not to
 * the column. Whatever the column hands down, every line under it works out
 * its styles again as it changes — some 4 s for a page of 30,000 lines at
 * CPU ×2, as a side peek opening narrowed the page and the sidebar going
 * widened it. A page's column tells it as its width changes (usePageColumn),
 * none once it goes.
 */
export function tellPageRoom(column: Element, room: PageRoom | null) {
  if (room) told.set(column, room);
  else told.delete(column);
  for (const block of readers) if (column.contains(block)) tell(block, room && underPage(block) ? room : undefined);
}

/**
 * A block that reads the page's width from now on, told what its page's
 * column was last told; it stops reading as it goes or turns into a block
 * that doesn't.
 */
export function readsPageRoom(block: HTMLElement) {
  readers.add(block);
  block.setAttribute("data-page-room", "");
  const column = block.closest(`.${styles.column}`);
  tell(block, column && underPage(block) ? told.get(column) : undefined);
  return () => {
    readers.delete(block);
    block.removeAttribute("data-page-room");
    tell(block, undefined);
  };
}
