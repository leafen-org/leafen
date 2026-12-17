import { useMemo } from "react";
import type { GraphRow } from "@/contentGraph";
import { splitArchivedDatabaseRows } from "@/lib/databaseRowArchive";
import { useRowsAfterTyping } from "@/lib/rowTypedIn";
import { useFreshRowsLeaving } from "./freshRows";

/**
 * The rows a database's views draw, those not archived and those archived
 * (splitArchivedDatabaseRows), without the fresh rows let go of as their page
 * closed untouched (useFreshRowsLeaving): such a row leaves an open table,
 * board or list from the press that closes its page, as a row a view
 * section's "+" made leaves its database as its peek closes, and comes
 * back if it stays after all. A row typed in is placed again as its typing
 * ends (rowTypedIn.ts).
 */
export function useShownDatabaseRows(read: readonly GraphRow[]) {
  const leaving = useFreshRowsLeaving(), rows = useRowsAfterTyping(read);
  return useMemo(() => splitArchivedDatabaseRows(leaving.size ? rows.filter(({ id }) => !leaving.has(id)) : rows), [leaving, rows]);
}
