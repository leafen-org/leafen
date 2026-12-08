import { useTranslation } from "react-i18next";
import { blockMoveRefusal } from "@/components/editor/turnedLinesBack";
import { isOpenPage, placeMovedNotice } from "@/components/movedNotice";
import { useProductPages } from "@/components/product/productPagesContext";
import { usePageNames } from "@/lib/pageNames";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Page, Session } from "@/types";
import { moveDatabaseBlocks, type DatabaseBlockOnPage } from "./sidebarDatabaseBlock";

/**
 * Databases a page's body holds moved onto a page from a list's row of them
 * — a sidebar row's "옮기기", the library's — and the notice their move
 * gives, as a page's (placeMovedNotice): its "실행 취소" puts each back where
 * it stood (moveDatabaseBlocks) and does `onUndo` at its press, the library
 * choosing their rows again. The window closes at the press; the move
 * follows and, refused, says so.
 */
export function useDatabasesMove(session: Session) {
  const productPages = useProductPages();
  const toast = useOptionalProductToast();
  const pageNames = usePageNames();
  const { t } = useTranslation(["moveToDialog", "blockMoveToDialog"]);
  const failed = (error: unknown) => productPages?.onStatus?.(blockMoveRefusal(error), "error");
  return (databases: readonly (DatabaseBlockOnPage & { title: string })[], destination: Page, onUndo?: () => void) => {
    if (databases.length === 0) return;
    const open = databases.some((database) => isOpenPage(database.pageId));
    void moveDatabaseBlocks(session, databases, destination.id).then((back) => {
      void productPages?.refreshPages?.();
      const title = databases.length === 1 ? databases[0].title || pageNames.title({ title: "", kind: "database" }) : "";
      const notice = placeMovedNotice(t, {
        title, count: databases.length, open, moved: databases[0].containerId,
        place: { label: pageNames.title(destination), pageId: destination.id },
        undo: () => {
          onUndo?.();
          return back().then(() => { void productPages?.refreshPages?.(); }, failed);
        },
      });
      toast?.notify(notice.message, "default", notice.actions);
    }, failed);
  };
}
