import { focusMovedSince, giveBackAsked } from "@/lib/focusMovedByPerson";
import { focusAsByKeys } from "@/lib/lastPress";
import { shownBlockElement } from "@/lib/shownBlockCopy";
import { chooseCellByKey } from "./tableCellReveal";

// A new source's rows are drawn a few frames after it is made; past these none are to come (a board, a chart).
const FRAMES = 30;

// The first row's title, or in a table with no rows yet its first line, whose "+ 새 페이지" makes that row.
const FIRST_ROW = '[data-table-cell][data-title="true"], [data-table-empty-row] [data-table-new-row]:not(:disabled)';

/**
 * Goes on to the first row of the database `blockId` just named and made by
 * Enter in its start window: its rows are what the name's writer turns to,
 * and Enter pressed once more opens the first one's title to write in. With
 * the caret at the page title's start, where a press leaves it, that Enter
 * split the title, its words going down into the page's text. A key or a
 * press meanwhile that puts the focus elsewhere keeps it there; a database
 * drawn with no such line (a board, a chart) leaves the focus on the page.
 */
export function goOnToFirstRow(blockId: string) {
  const asked = giveBackAsked();
  let looks = FRAMES;
  const look = () => {
    if (focusMovedSince(asked)) return;
    const first = shownBlockElement(blockId)?.querySelector<HTMLElement>(FIRST_ROW);
    if (first?.matches("[data-table-cell]")) chooseCellByKey(first);
    else if (first) focusAsByKeys(first, { preventScroll: true });
    else if ((looks -= 1) > 0) window.requestAnimationFrame(look);
  };
  // At once where the rows stand behind the window already: the next key may be on its way.
  look();
}
