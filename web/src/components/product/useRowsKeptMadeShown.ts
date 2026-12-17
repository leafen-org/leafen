import { useEffect, type Dispatch, type SetStateAction } from "react";
import type { ContentGraph, GraphOperation } from "@/contentGraph";
import { keptRowChange, rowsWithKeptChanges, type KeptRowChange } from "@/lib/keptRowChanges";
import type { NativeGraphMutationOutbox } from "@/lib/nativePageMutationBrowser";
import { onRowMadeHere } from "@/lib/rowMadeHere";
import { withRowsKeptMade } from "./pendingGraphOverlay";
import type { KeptGraphWrites } from "./snapshotKeptWrites";

// How long after the outbox's last word of a change its kept changes are read.
const CHANGES_SETTLE_MS = 250;

/**
 * Rows made for an open page's databases elsewhere while the server is out
 * of reach wait to be sent; they show in the page's tables at once, as they
 * will once sent (2026-11-09: they showed only after the server was reached
 * again). Elsewhere is elsewhere in this tab (a sidebar section's "+", told
 * with the view that places it, rowMadeHere.ts) or another tab of this
 * device, whose kept change the shared outbox says it took (2026-12-09: a
 * row another tab kept offline showed here only once the server was reached).
 * Rows already here stay as the page has them, and one a later kept change
 * deletes stays gone (withRowsKeptMade). A row shown so takes the values kept
 * for it too, its title written there among them (keptRowChanges.ts): those
 * are no graph writes (2026-12-09: another tab's row showed here untitled).
 * The kept changes are read one read
 * at a time, a change heard meanwhile read once after; the outbox's word of
 * another tab's change is read a moment after the last of a burst (a paste
 * keeps its parts one by one). This tab's own changes are shown by what made
 * them, and its lane tells of one of the page kept to wait: read at each of
 * them, each read reading every change kept, a page typed in while older
 * changes waited for the server read them all again at every Enter.
 */
export function useRowsKeptMadeShown(
  outbox: NativeGraphMutationOutbox | undefined,
  pageId: string | null,
  setGraph: Dispatch<SetStateAction<ContentGraph>>,
) {
  useEffect(() => {
    if (!outbox || !pageId) return undefined;
    let live = true;
    // The rows shown here because changes kept elsewhere made them, made again from each read of those changes.
    const madeHere = new Set<string>();
    const overlay = (operations: readonly GraphOperation[], values: readonly KeptRowChange[] = []) => {
      if (!live) return;
      setGraph((current) => {
        const before = new Set(current.rows.map(({ id }) => id));
        const next = withRowsKeptMade(current, operations, madeHere);
        for (const { id } of next.rows) if (!before.has(id)) madeHere.add(id);
        const own = values.filter(({ rowId }) => madeHere.has(rowId));
        return own.length ? { ...next, rows: rowsWithKeptChanges(next.rows, own) } : next;
      });
    };
    const overlayWrites = (writes: KeptGraphWrites) => overlay(writes.flatMap(({ operations }) => operations),
      writes.flatMap(({ rowValues }) => keptRowChange(rowValues) ?? []));
    let reading = false;
    let again = false;
    const readKept = () => {
      if (reading) {
        again = true;
        return;
      }
      reading = true;
      void (outbox.pendingGraphWrites(pageId) as Promise<KeptGraphWrites>).then(overlayWrites, () => undefined).finally(() => {
        reading = false;
        if (again && live) {
          again = false;
          readKept();
        }
      });
    };
    const stopMadeHere = onRowMadeHere(pageId, overlay);
    const stopLane = outbox.subscribeGraphLane((event) => {
      if (event.kind === "kept" && event.pageId === pageId) readKept();
    });
    let settling: ReturnType<typeof setTimeout> | undefined;
    const stopChanges = outbox.subscribeChangesElsewhere(() => {
      clearTimeout(settling);
      settling = setTimeout(readKept, CHANGES_SETTLE_MS);
    });
    return () => {
      live = false;
      clearTimeout(settling);
      stopMadeHere();
      stopLane();
      stopChanges();
    };
  }, [outbox, pageId, setGraph]);
}
