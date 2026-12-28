import type { useOptionalProductToast } from "@/lib/productToast";
import { i18next } from "@/i18n";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { cutLeftWords } from "@/lib/cutPastes";
import { pasteRowsInDatabase } from "../database/rowsPasted";
import { readSelectionPaste } from "./blockClipboard";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { copiedPagesAlone, pastesCut, putPastedCutsBack } from "./serverPastedBlocks";

/**
 * Whether what holds the focus on a database's own page takes a paste itself,
 * and not the page: a field, a cell, a window over the page. A row's box
 * keeps the focus its press gave it, and a title cell holds it for its row.
 */
export function pasteTakenOnDatabasePage(root: Element | null) {
  const active = document.activeElement;
  if (!(active instanceof HTMLElement) || active === document.body || active.matches("[data-table-row-select], [data-table-select-all]") || rowHoldsCellFocus(active)) return false;
  const over = active.closest("[role=dialog], [role=alertdialog], [role=menu]");
  return active.isContentEditable || Boolean(active.closest("input, textarea, select, [data-table-cell]")) || Boolean(over && !over.contains(root));
}

/**
 * A paste on a database's own page, which holds the database alone: rows
 * copied from the database come as copies of them in its view, all or none,
 * whether some are chosen there or not. Anything else has no place on the
 * page and changes nothing, said why; what was cut goes back where it was cut
 * from, which is all a paste of cut things alone says. Handed on as another
 * page's paste is, the first row alone went in as a row, and each block after
 * it was refused on its own.
 */
export function pasteOnDatabasePage(adapter: NativeEditorGraphAdapter, root: Element | null, data: DataTransfer, toast: ReturnType<typeof useOptionalProductToast>) {
  const pasted = readSelectionPaste(data), blocks = pasted && "blocks" in pasted ? pasted.blocks : [];
  const rowIds = copiedPagesAlone(blocks), database = root?.querySelector("[data-block-id]")?.getAttribute("data-block-id");
  if (rowIds && database && pasteRowsInDatabase(database, rowIds)) return;
  const refuse = () => toast?.notify(String(i18next.t("editor:pasteOnDatabasePage")), "error");
  const allCut = blocks.length > 0 && blocks.every((block) => pastesCut([block]));
  if (!allCut) refuse();
  void putPastedCutsBack(adapter.session, blocks).then((left) => {
    if (left) toast?.notify(cutLeftWords(left), left === "back" ? undefined : "error");
    else if (allCut) refuse();
  }, () => undefined);
}
