import type { TFunction } from "i18next";
import { confirmAction } from "../ConfirmActionDialog";

/**
 * Rows that take sub-items to the trash with them ask first, saying how many
 * go along — every one under them, however deep, that goes as the server
 * takes them, summed over the rows chosen — so none folded out of sight goes
 * unseen; rows without any go at the press. The question takes the focus,
 * its action first, and gives it back to `opener` when kept. A view counts
 * them from its rows (useDatabaseRowActions); a page opened at its own
 * address (useStandaloneRowMenu), a sidebar view's row
 * (useSidebarViewRowActions) and "내 작업"'s tasks (useMyTasksTrash) ask the
 * server (rowTrashAlong.ts), and rows whose number it didn't give (`along`
 * null) ask without it.
 */
export function askRowsTrash(t: TFunction, rows: number, along: number | null, opener?: HTMLElement | null): Promise<boolean> {
  if (along !== null && along <= 0) return Promise.resolve(true);
  const many = rows > 1;
  return confirmAction({ message: t(many ? "rowMenu:trashRows.titleMany" : "rowMenu:trashRows.titleOne"),
    detail: along === null ? t("rowMenu:trashRows.detailUncounted")
      : t(many ? "rowMenu:trashRows.detailMany" : "rowMenu:trashRows.detailOne", { count: along }),
    confirmLabel: t("common:actions.delete"), danger: true, headline: true, opener });
}
