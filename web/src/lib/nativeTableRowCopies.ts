import { i18next } from "@/i18n";
import type { GraphRow } from "@/contentGraph";
import { ROWS_COPIED_EVENT, copyPositions, rowOrderWithCopies, viewKeepsOwnRowOrder, viewOrderIds } from "@/components/database/viewRowOrder";
import { copiesKept, copiesOnTheirWay, copyOnItsWay, withCopiesOnTheirWay } from "@/lib/copiesOnTheirWay";
import { newId } from "@/lib/ids";
import { graphOperationsAuthorityPageId } from "@/lib/nativeGraphAuthority";
import { keptViewRows, saveViewShown, viewShown } from "@/lib/nativeRowMoveSteps";
import type { RowStepOptions, TableRowSteps } from "@/lib/nativeTableRowSteps";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { rowCopiesHere, rowCopyIds } from "@/lib/rowCopiesHere";
import { keepRowCopy } from "@/lib/rowCopyKept";
import { pageRowMadeOn, rowNotYetMade, whenRowSaved } from "@/lib/rowMadeHere";
import { rowsHolderPage, withoutRows } from "@/lib/rowsShownAtPress";
import { sendRowTrash } from "@/lib/rowTrashKept";
import { sendTypedRowValuesNow } from "@/lib/rowValuesTyped";
import { LocalizedError } from "@/lib/settingsErrors";

/** What a table's copies of its rows need of its row steps (nativeTableRowSteps.ts). */
export type TableRowCopyOptions = Pick<RowStepOptions, "graph" | "pageId" | "persist" | "rereadGraph" | "session" | "setGraph" | "setMessage"
  | "recordRows">;

/** A table's copies of its rows: ⌘D, the selection bar's and a row's or card's "복제". */
export function createTableRowCopies({ graph, pageId, persist, rereadGraph, session, setGraph, setMessage, recordRows }:
  TableRowCopyOptions): Pick<TableRowSteps, "duplicateRows"> {
  return {
    async duplicateRows(rowIds, isCurrent, inView, place) {
      // Each selected item is duplicated by the server with its sub-items
      // and page content, in the order given, once for each time it is
      // given (a row chosen on two lines of a grouped view, copiesPlace); an
      // item under another selected item comes along with it.
      const selected = new Set(rowIds);
      const byId = new Map(graph.rows.map((row) => [row.id, row]));
      const underSelected = (row: GraphRow) => {
        for (let parent = row.subitemParentId; parent; parent = byId.get(parent)?.subitemParentId ?? null) {
          if (selected.has(parent)) return true;
        }
        return false;
      };
      const roots = rowIds.flatMap((id) => byId.get(id) ?? []).filter((row) => !underSelected(row));
      if (!roots.length || !session || !pageId || !rereadGraph) return [];
      // The copies go together after the last row, or where `place` puts
      // them in the order shown: in the view's
      // own order as saved (not a person's own sort or search over it), or,
      // in a view showing the database's one order, by their positions there.
      const saved = inView && (viewShown(graph, inView.id) ?? inView);
      const keepsOrder = Boolean(saved && viewKeepsOwnRowOrder(saved.config));
      const positions = saved && !keepsOrder && roots.length > 1
        ? copyPositions(graph.rows.filter(({ dataSourceId }) => dataSourceId === roots[0]!.dataSourceId), roots.length, roots.at(-1)!.id, place) : null;
      const requests = roots.map(() => newId());
      const ordered = (copyIds: readonly string[]) => {
        // The view's own database's rows: a page holding more than one keeps the others' out of its order.
        const kept = viewOrderIds(keptViewRows(saved!.id) ?? graph.rows.filter(({ dataSourceId }) => dataSourceId === saved!.dataSourceId), saved!.config);
        const rowOrder = rowOrderWithCopies(kept, copyIds, place, roots.at(-1)!.id,
          Array.isArray(saved!.config.rowOrder) && saved!.config.rowOrder.length === 0);
        return { ...saved!, config: { ...saved!.config, rowOrder } };
      };
      // The copies show at the press, in their places and chosen, under the
      // IDs the server gives them (rowCopiesHere.ts), on their way until the
      // server has made them behind (copiesOnTheirWay.ts); a view keeping its
      // own order places them as they show (a press answers on the next frame —
      // they came 645–737 ms after it).
      let targets: ReadonlyMap<string, string>[];
      try {
        targets = await Promise.all(roots.map((row, index) => rowCopyIds(session.user.id, graph.rows, row.id, requests[index]!)));
      } catch (error) {
        throw new LocalizedError(heldRefusalReason(error) || i18next.t("rowMenu:toast.couldntDuplicatePage"), { cause: error });
      }
      const copies = roots.map((row, index) => targets[index]!.get(row.id)!);
      const now = new Date().toISOString();
      const drawn = roots.flatMap((row, index) => rowCopiesHere(graph.rows, targets[index]!, row.id, positions?.[index] || undefined, session.user.id, now));
      const answered = copiesOnTheirWay(drawn);
      // Each copy is kept in the outbox at the press, as a change of the page
      // holding its database (rowCopyKept.ts), behind what this device has
      // still to send of its item: a name typed into it just before goes now,
      // its making, made here just now, goes first (2026-11-19: at a 5 s round
      // trip a name typed right before ⌘D was not in the copy). What is done to
      // a copy next goes behind its making, and both outlive a reload
      // (copiesOnTheirWay.ts).
      const makings = roots.map((row, index) => {
        const holder = pageRowMadeOn(row.id) ?? graphOperationsAuthorityPageId(graph, pageId, [{ kind: "upsertRow", row }]) ?? pageId;
        sendTypedRowValuesNow(holder);
        const own = new Set(targets[index]!.values());
        const copy = { rowId: row.id, copyId: copies[index]!, requestId: requests[index]!, drawn: drawn.filter(({ id }) => own.has(id)),
          ...(positions?.[index] ? { position: positions[index] } : {}) };
        const ahead = (rowNotYetMade(row.id) && !pageRowMadeOn(row.id)) || copyOnItsWay(row.id) ? whenRowSaved(row.id) : null;
        // Kept as it is called (wrapped, so `keeping` settles then, not once the copy is made): what is done to the
        // copy next is kept behind it from then on.
        const keeping = ahead ? ahead.then(() => ({ made: keepRowCopy(session, copy, pageRowMadeOn(row.id) ?? holder) }))
          : Promise.resolve({ made: keepRowCopy(session, copy, holder) });
        copiesKept(own, holder, keeping.then(() => undefined, () => undefined));
        return keeping.then(({ made }) => made);
      });
      setGraph(withCopiesOnTheirWay);
      const placedView = keepsOrder ? ordered(copies) : null;
      const viewWrites = { graph, pageId, persist, setGraph };
      const placed = placedView ? saveViewShown(viewWrites, placedView).catch(() => false) : Promise.resolve(false);
      const from = roots.map(({ id }) => id);
      // The order written with the copies is of their step (stepRows).
      const orderStep = placedView ? { id: placedView.id, rowIds: copies, before: (saved!.config.rowOrder as unknown[]).map(String),
        after: (placedView.config.rowOrder as unknown[]).map(String) } : undefined;
      const drop = recordRows?.({ key: `rows/copied/${newId()}`, kind: "copied", rowIds: copies, from, ...(orderStep ? { view: orderStep } : {}) });
      window.dispatchEvent(new CustomEvent(ROWS_COPIED_EVENT, { detail: { from, copies } }));
      void (async () => {
        const made: string[] = [];
        try {
          const placedFirst = await placed;
          for (const [index, making] of makings.entries()) {
            made.push(await making);
            answered(targets[index]!.values());
          }
          // Placed after they came where placing them ahead didn't take.
          if (keepsOrder && (!placedFirst || made.some((copy, index) => copy !== copies[index]))) {
            const view = ordered(made);
            if (orderStep) Object.assign(orderStep, { rowIds: made, after: (view.config.rowOrder as unknown[]).map(String) });
            await saveViewShown(viewWrites, view);
          }
          if (isCurrent()) setMessage(i18next.t("databaseView:status.duplicated"));
        } catch {
          // The rows are copied all or none: refused, the copies leave at
          // once, their rows chosen again in their place, and their step
          // leaves ⌘Z; those made go to the trash and the view's order lets
          // them go; the failure reads as one row's does.
          window.dispatchEvent(new CustomEvent(ROWS_COPIED_EVENT, { detail: { from: copies, copies: from } }));
          answered();
          setGraph(withoutRows(new Set(drawn.map(({ id }) => id))));
          drop?.();
          setMessage(i18next.t("rowMenu:toast.couldntDuplicatePage"), "error");
          // Kept together at the press, those behind the refused one are made in their turn too.
          const madeAll = (await Promise.allSettled(makings)).flatMap((making) => making.status === "fulfilled" ? [making.value] : []);
          if (madeAll.length) await sendRowTrash(session, madeAll, true, { pageId: rowsHolderPage(graph, roots, pageId) }).catch(() => undefined);
          if (await placed) await saveViewShown(viewWrites, saved!).catch(() => false);
        } finally {
          await rereadGraph(pageId).catch(() => false);
        }
      })();
      return copies;
    },
  };
}
