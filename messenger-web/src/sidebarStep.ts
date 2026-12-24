// ⌥↑ ⌥↓: the conversation before or after the row the reader is at, in the list
// beside it as it stands — sections, stars and what the reader sorts or hides
// as they show it. Where a page of the sidebar's own is open (Unreads,
// Threads…), it is the page's row they go on from.

// The conversations' rows and the pages' in the sidebar, or the direct messages' list.
const ROWS = '.m-sidebar-list [role="treeitem"][data-leads], .m-dms-list [role="listitem"]';
const PLACE = '[aria-level="2"], [role="listitem"]';

/** Opens it, or the nearest with something unread that way; false where no list stands beside. */
export function stepBeside(by: number, unreadOnly = false): boolean {
  const rows = [...document.querySelectorAll<HTMLElement>(ROWS)].filter((row) => row.getClientRects().length > 0);
  if (!rows.length) return false;
  const now = rows.findIndex((row) => row.getAttribute("aria-current") === "true");
  const fits = (row: HTMLElement) => row.matches(PLACE) && (!unreadOnly || row.classList.contains("m-unread"));
  for (let at = now < 0 && by < 0 ? rows.length - 1 : now + by; at >= 0 && at < rows.length; at += by) {
    if (!fits(rows[at]!)) continue;
    rows[at]!.click();
    rows[at]!.scrollIntoView({ block: "nearest" });
    break;
  }
  return true;
}
