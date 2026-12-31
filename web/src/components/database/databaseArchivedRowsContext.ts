import { createContext, useContext } from "react";
import { DatabaseReadersMakePagesContext, DatabaseRowsAddableContext } from "./databaseNewRowControl";

// A view shows its database's archived rows in place of the others while
// "보관된 페이지 보기" is on for it: its settings item turns to "보관된 페이지 보기에서
// 나가기", and nothing new is made in it.
export type DatabaseArchivedRowsSurface = {
  viewing: boolean;
  enter(): void;
  exit(): void;
};

export const DatabaseArchivedRowsContext = createContext<DatabaseArchivedRowsSurface | null>(null);

/** Whether the view shows its archived rows, where no new page is made. */
export function useViewingArchivedRows() {
  return useContext(DatabaseArchivedRowsContext)?.viewing === true;
}

/**
 * Whether a view offers a new row at all — every layout's "+ 새 …" line, a
 * column's, group's or lane's "+", a row's "+", a calendar day's "+", a
 * timeline's drawn bar and its no-results box alike: not while it shows its
 * archived rows, nor where its page says its rows take none. Whether the
 * reader may edit at all is the view's own.
 */
export function useViewOffersNewRows() {
  const addable = useContext(DatabaseRowsAddableContext);
  const archived = useViewingArchivedRows();
  return addable && !archived;
}

/**
 * Whether a view makes a new row for whoever has it open: one that offers
 * them (useViewOffersNewRows) and takes their edits, or is read only to them
 * while its database lets its readers make pages (DatabaseReadersMakePagesContext).
 */
export function useViewTakesNewRows(readOnly: boolean) {
  const offers = useViewOffersNewRows(), makes = useContext(DatabaseReadersMakePagesContext);
  return offers && (!readOnly || makes);
}
