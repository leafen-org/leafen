import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { usePageLockedForMe } from "@/lib/pageLockedForMe";

/**
 * Whether the page of a row opened over its view (a side or center peek)
 * takes changes though the view's rows don't, its page being locked. A
 * locked page stops its databases' table — cells, new rows, views and the
 * "+" of properties — but not their rows' own pages: opened over it, a row's
 * page takes edits by its own access and lock alone, its "…" menu is its
 * whole one and a locked one's "잠금" opens "잠금 해제" and "모든 사용자에 대해 잠금 해제".
 * Its database's properties and page layout follow the database's own lock
 * there, as "속성 추가", 목차 and 레이아웃 사용자 지정 did (the server's
 * page_lock_database_structure.go). Anywhere else — a page in the trash, a
 * preview, one only read — the view's own read-only holds.
 */
export function useRowPageUnderPageLock({ holderPageId, readOnlyHere, held, snapshot, service }: {
  /** The page whose body holds the database. */
  holderPageId: string;
  /** What the view was given as read only, before its own reasons are added. */
  readOnlyHere: boolean;
  /** A reason the rows' pages stay read only too: a preview, the trash, no one signed in. */
  held: boolean;
  snapshot: DatabaseRowPageSnapshot | null;
  service: unknown;
}) {
  const holderLocked = usePageLockedForMe(holderPageId);
  return holderLocked && readOnlyHere && !held && editsRowPage(snapshot) && Boolean(service);
}

/**
 * Whether the page of a row opened over a view its reader only reads takes
 * their edits all the same: the row is shared with them to edit on its own
 * (editableForMe, as its cells in the view read it, rowValuesReadOnly), one
 * they made there among them. The database's properties stay its editors'
 * there, as on the row's own address (databaseWritable).
 */
export function rowPageSharedToEdit({ readOnlyHere, held, row, snapshot, service }: {
  readOnlyHere: boolean;
  held: boolean;
  row: { id: string; editableForMe?: boolean } | undefined;
  snapshot: DatabaseRowPageSnapshot | null;
  service: unknown;
}) {
  return readOnlyHere && !held && row?.editableForMe === true && row.id === snapshot?.row.id && editsRowPage(snapshot) && Boolean(service);
}

function editsRowPage(snapshot: DatabaseRowPageSnapshot | null) {
  return snapshot?.accessRole === "edit" || snapshot?.accessRole === "full_access";
}
