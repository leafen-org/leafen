import { useLayoutEffect, useMemo, useRef } from "react";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { useProductPages } from "@/components/product/productPagesContext";
import { afterOwnWrites } from "@/lib/ownWritesInFlight";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsShown, rowsDrawn, withRowsArchived, withRowsAsDrawn } from "@/lib/rowsShownAtPress";
import type { Page } from "@/types";

type ListedState = Pick<DatabaseRowPageSnapshot["row"], "archivedAt" | "archivedBy" | "locked" | "lockedBy">;

function listedState(page: Pick<Page, "archivedAt" | "archivedBy" | "isLocked" | "lockedBy"> | undefined): ListedState | null {
  return page ? { archivedAt: page.archivedAt ?? "", archivedBy: page.archivedBy ?? "", locked: page.isLocked === true, lockedBy: page.lockedBy } : null;
}

/**
 * A database's page the workspace's page list holds — a wiki's page — takes
 * its archive and its lock as the list shows them, each time the list's
 * change: a page menu's change of either (its own "⋯", the sidebar's, the
 * library's bar, a notice's "보관 취소") shows in the list at the press, before
 * the server has it (usePageMenuActions.ts), and goes to the server as the
 * row's (wikiPageRowState.ts). Read only from the row, its band came once
 * the server's word had the row read again, and its lock not at all till it
 * was opened again. Taken before the drawing is painted, they come with the
 * list's change; archived, it leaves the open page's views at once too
 * (holdRowsShown), as a row archived from its own menu does. Once the change
 * has landed (the list's write held, ownWritesInFlight.ts) the row is read
 * again (`reread`) — its revision the next write of its own goes on, the
 * server's time and name — and the views with it. The row's own read stands
 * till the list changes again: as the page opens, or another opens in its
 * place, nothing is taken; a change the server refuses, taken back in the
 * list, goes back here.
 */
export function useRowPageAsListed(rowId: string | undefined, shown: DatabaseRowPageSnapshot | null,
  show: (snapshot: DatabaseRowPageSnapshot) => void, reread: () => unknown) {
  const pages = useProductPages()?.pages;
  const store = useOpenPageGraphStore();
  const listed = useMemo(() => rowId ? listedState(pages?.find(({ id }) => id === rowId)) : null, [pages, rowId]);
  const followed = useRef({ rowId, listed });
  // Only the list's change is taken; the row page drawn with it is the one of the same drawing.
  const drawn = useRef({ shown, show, reread });
  drawn.current = { shown, show, reread };
  const held = useRef({ changes: 0, release: (_refused?: boolean) => {} });
  useLayoutEffect(() => {
    const before = followed.current, { shown, show } = drawn.current;
    followed.current = { rowId, listed };
    if (!rowId || before.rowId !== rowId || !before.listed || !listed || shown?.row.id !== rowId) return;
    const archive = before.listed.archivedAt !== listed.archivedAt || before.listed.archivedBy !== listed.archivedBy;
    const lock = before.listed.locked !== listed.locked;
    if (!archive && !lock) return;
    show({ ...shown, row: {
      ...shown.row,
      ...(archive ? { archivedAt: listed.archivedAt, archivedBy: listed.archivedBy } : {}),
      ...(lock ? { locked: listed.locked, lockedBy: listed.lockedBy } : {}),
    } });
    const changes = held.current.changes + 1;
    if (archive) {
      // A later change of it shows over this one.
      held.current.release();
      held.current.release = holdRowsShown(store, withRowsArchived(new Set([rowId]), Boolean(listed.archivedAt), listed.archivedBy),
        withRowsAsDrawn(rowsDrawn(store, [rowId])));
    }
    held.current.changes = changes;
    void afterOwnWrites().then(async () => {
      // A later change is read once it has landed in turn.
      if (held.current.changes !== changes) return;
      await Promise.resolve(drawn.current.reread()).catch(() => undefined);
      if (held.current.changes === changes) held.current.release();
    });
  }, [listed, rowId, store]);
}
