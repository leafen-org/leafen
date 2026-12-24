import { useCallback } from "react";
import { useTranslation } from "react-i18next";
import type { DatabaseRowMoveDestination } from "@/lib/databaseRowPageService";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { useOptionalProductToast } from "@/lib/productToast";
import type { ProductStatusSink } from "@/lib/productStatus";
import type { Page, Session } from "@/types";
import { confirmAction } from "./ConfirmActionDialog";
import { rowMoveConfirm, rowMoveLosses } from "./database/rowMoveQuestion";
import type { AskRowMove, RowPagesMoved } from "./database/rowPagesMove";
import { takeNoticedBack, turningStep } from "./editor/pageChangeSteps";
import { goToAction, movedNotice, type MovedPlace } from "./movedNotice";
import { showRowsAsPages } from "./pagesIntoDatabase";
import { useProductPages } from "./product/productPagesContext";

/** A database's page the pages' move popover moves, by its row's own move (rowPagesMove.ts), alone or with the others chosen beside it. */
export type MoveToDialogRow = {
  page: Page;
  /** The other rows' pages, chosen together with it. */
  also?: readonly Page[];
  move: (target: DatabaseRowMoveDestination, ask: AskRowMove, again?: boolean) => Promise<RowPagesMoved>; // `again`: after its "실행 취소"
  /** Puts them back where they were from where they went, for the toast's "실행 취소". */
  undo?: (target: DatabaseRowMoveDestination) => Promise<unknown>;
  /** Shows them gone from where they are drawn, from the press until the returned release; released as refused, they are back. */
  leave?: (target: DatabaseRowMoveDestination, again?: boolean) => (refused?: boolean) => void;
};

/**
 * Moves a database's page, or several chosen together, from the move popover.
 * They leave where they are drawn at the press (`row.leave`), the notice says
 * where they went, with "실행 취소" when the row knows its way back, and the
 * server hears behind it (a press answers on the next frame — asked first
 * what the place can't hold, several rows left 0.4–0.6 s after the press on a
 * NAS). A server that would lose a value for good refuses, and only then is
 * the person asked, the rows in their place meanwhile (moveRowPagesAsking).
 * `shown` is where they go as known at the press, `going` the place they are
 * sent to once known (a database page's source, read; a new page, once the
 * server made it), null when they can't go. Not agreed to or refused, they
 * are back where they were and the notice goes; false. Where some were
 * refused, those are back, the notice counts the others, and why is said.
 */
export function useRowPagesMoved({ session, row, pagesById, onStatus }: {
  session: Session; row: MoveToDialogRow | undefined; pagesById: Readonly<Record<string, Page>>; onStatus?: ProductStatusSink;
}) {
  const { t } = useTranslation(["moveToDialog", "rowMenu"]);
  const setData = useProductPages()?.setData, toast = useOptionalProductToast();
  return useCallback(async (shown: DatabaseRowMoveDestination, place: MovedPlace,
    going: Promise<DatabaseRowMoveDestination | null> = Promise.resolve(shown)) => {
    if (!row) return false;
    const { page, undo } = row, pages = [page, ...row.also ?? []];
    const note = turningStep(page, session.user.id);
    const failed = (error: unknown) => onStatus?.(moveRefusalWords(error, t("moveToDialog:toast.moveFailed")), "error");
    let target = shown;
    // Out as pages they are in the sidebar at once too, where the server puts them.
    const leave = (again = false) => {
      const left = row.leave?.(target, again) ?? (() => undefined), listed = target.kind === "page"
        ? showRowsAsPages({ pages, parentId: target.id, teamspaceId: target.teamspaceId, pagesById, setData }) : () => undefined;
      return (refused?: boolean) => { listed(refused); left(refused); };
    };
    let said = "";
    const unsay = () => toast?.dismissMessage(said);
    const say = (count: number) => {
      if (!toast) return onStatus?.(t("moveToDialog:toast.moved"), "default");
      said = movedNotice(t, page, place.label, count);
      toast.notify(said, "default", [
        ...goToAction(t, place, page.id),
        ...(undo ? [{ label: t("moveToDialog:toast.undo"), icon: "none" as const,
          onClick: () => takeNoticedBack("move", page.id, () => undo(target)).then(() => undefined, failed) }] : []),
      ]);
    };
    const release = leave();
    say(pages.length);
    const ask: AskRowMove = async (dropped) => {
      const lost = rowMoveLosses(dropped);
      if (!lost.length) return true;
      unsay();
      const yes = await confirmAction(rowMoveConfirm(place.label, lost));
      if (yes) say(pages.length);
      return yes;
    };
    try {
      const sent = await going;
      if (!sent) {
        release(true);
        unsay();
        return false;
      }
      target = sent;
      const moved = row.move(sent, ask);
      // ⌘Z shows them back, and ⌘⇧Z gone again, at its key; the server hears each behind the one before it.
      if (undo) note(moved.then(({ count }) => count > 0), (forward) => {
        if (!forward) return undo(sent).then(() => true, (error: unknown) => { failed(error); return false; });
        const again = leave(true);
        return row.move(sent, ask, true).then(({ count }) => { again(count === 0); return count > 0; }, (error: unknown) => { again(true); failed(error); return false; });
      }, "move", { shown: true });
      const { count, refused } = await moved;
      release(count === 0);
      if (count < pages.length) unsay();
      if (count && count < pages.length) say(count);
      if (refused) failed(refused);
      return count > 0;
    } catch (error) {
      release(true);
      unsay();
      throw error;
    }
  }, [onStatus, pagesById, row, session, setData, t, toast]);
}
