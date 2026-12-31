import type { ContentGraph, GraphRow } from "@/contentGraph";
import { leftEmptyOn, propertiesLeftEmpty } from "@/lib/computedLeftEmpty";
import { itemsReplacedFrom, itemsSplicedFrom, spliceItems } from "@/lib/rowsReplaced";

/** An ISO time some milliseconds on. */
export const later = (time: string, milliseconds: number) => new Date(Date.parse(time) + milliseconds).toISOString();

/**
 * When a row made here was made, as the server keeps it (internal/app/database_row_made_order.go): its createdAt is its
 * place among the rows made, each of those made at once a millisecond after the one before it, and its madeAt when they
 * all were. Of one time alone, they went by their IDs in a view showing the newest first until the server's read came.
 */
export function rowMadeTimes(now: string, index = 0): Pick<GraphRow, "createdAt" | "madeAt" | "updatedAt"> {
  return index === 0 ? { createdAt: now, updatedAt: now } : { createdAt: later(now, index), madeAt: now, updatedAt: now };
}

/**
 * A row made on this page enters the graph before the server's reread gives
 * it the time it was made and who made it; it takes them now, so a view that
 * orders or shows rows by them (a new view's newest first, "생성 일시",
 * "생성자") places it at once. A row the graph already had, or one that came
 * with its time, is left as it is; the server keeps its own on the next read.
 * So it takes the formulas and rollups that are empty for its maker, too.
 */
export function stampRowsMadeHere(before: ContentGraph, after: ContentGraph, userId: string, now = new Date().toISOString()): ContentGraph {
  if (after.rows === before.rows) return after;
  // Rows changed in place keep their IDs (lib/rowsReplaced.ts): none was made, and a letter typed in a
  // cell of a large database doesn't go over every row for it.
  const replaced = itemsReplacedFrom(after.rows);
  if (replaced?.from === before.rows && replaced.at.every((index) => after.rows[index].id === before.rows[index].id)) return after;
  const known = new Set(before.rows.map((row) => row.id));
  const stamped: number[] = [], empty = propertiesLeftEmpty(after.properties);
  const rows = after.rows.map((row, index) => {
    if (known.has(row.id) || row.createdAt) return row;
    const times = rowMadeTimes(now, stamped.push(index) - 1);
    return leftEmptyOn({ ...row, ...times, createdBy: row.createdBy || userId, lastEditedBy: row.lastEditedBy || userId }, empty);
  });
  if (!stamped.length) return after;
  // Rows put in as a splice of the rows shown stay one, stamped (lib/rowsReplaced.ts):
  // what the views work out of their rows is then worked out for them alone.
  const spliced = itemsSplicedFrom(after.rows);
  const put = spliced && new Set(spliced.added);
  if (spliced && stamped.every((index) => put!.has(index))) {
    return { ...after, rows: spliceItems(spliced.from, spliced.removed, spliced.added.map((index) => [index, rows[index]] as const)) };
  }
  return { ...after, rows };
}
