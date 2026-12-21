import { titleWithClosedMentions } from "@/lib/closedMentions";
import { createContext } from "react";
import type { PageHistoryRelationRowIcon } from "@/pageHistoryWire.generated";

/**
 * The rows a version's relations point at, as the server read them for this
 * reader: by name, and how each one's icon draws — its own, or a page's,
 * empty while its body holds nothing — as the table's chips draw them.
 */
export type HistoryRelationRows = {
  titles: Readonly<Record<string, string>>;
  icons: Readonly<Record<string, PageHistoryRelationRowIcon>>;
};

/** A read that names them: a version's, or a database's at a time. */
export type HistoryRelationRowsRead = {
  relationRowTitles?: Record<string, string>;
  relationRowIcons?: Record<string, PageHistoryRelationRowIcon>;
};

const noRelationRows: HistoryRelationRows = { titles: {}, icons: {} };

export const PageHistoryRelationRows = createContext<HistoryRelationRows>(noRelationRows);

// One object for one read's names, so what reads them draws again only when they change.
const rowsRead = new WeakMap<object, HistoryRelationRows>();

/** A read's relation rows; none for no read. */
export function pageHistoryRelationRows(read?: HistoryRelationRowsRead | null): HistoryRelationRows {
  const titles = read?.relationRowTitles;
  if (!titles) return noRelationRows;
  let rows = rowsRead.get(titles);
  if (!rows) {
    const named = Object.fromEntries(Object.entries(titles).map(([id, title]) => [id, titleWithClosedMentions(title)]));
    rowsRead.set(titles, rows = { titles: named, icons: read.relationRowIcons ?? {} });
  }
  return rows;
}
