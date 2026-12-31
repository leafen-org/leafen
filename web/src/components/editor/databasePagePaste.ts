import type { useOptionalProductToast } from "@/lib/productToast";
import { i18next } from "@/i18n";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { cutLeftWords } from "@/lib/cutPastes";
import { pasteRowsInDatabase } from "../database/rowsPasted";
import { linesFit } from "@/lib/nativeTableRowsPasted";
import { addressWords } from "./addressWords";
import { readSelectionPaste } from "./blockClipboard";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import type { PastedBlock } from "./markdownPaste";
import { admitPasteLines, pasteRefusal } from "./pasteSizeLimit";
import { rowsFromPaste } from "./rowsFromPaste";
import { pastesCut, putPastedCutsBack } from "./serverPastedBlocks";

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
 * A paste on a database's own page, which holds the database alone, gives its
 * rows: rows, cards and pages copied or cut, and a page's lines
 * (rowsFromPaste.ts), below those chosen in its view. A database, a picture's
 * file alone, or a view that shows no rows to put them among takes nothing
 * and says why; what was cut goes back where it was cut from, which is all a
 * paste of cut things alone says.
 */
export function pasteOnDatabasePage(adapter: NativeEditorGraphAdapter, root: Element | null, data: DataTransfer, toast: ReturnType<typeof useOptionalProductToast>) {
  // One too large is refused whole, as on a page (pasteSizeLimit.ts).
  try { admitPasteLines(data); }
  catch (error) {
    if (!(error instanceof RangeError)) throw error;
    const { message, action } = pasteRefusal(error);
    toast?.notify(message, "error", action);
    return;
  }
  const pasted = readSelectionPaste(data), url = pasted && "url" in pasted ? addressWords(pasted.url) : "";
  const blocks: readonly PastedBlock[] = pasted && "blocks" in pasted ? pasted.blocks : pasted ? [{ type: "paragraph", content: { rich: [{ text: url, link: pasted.url }] }, plainText: url }] : [];
  const pages = adapter.moveContext?.pages, rows = rowsFromPaste(blocks, (id) => pages?.find((page) => page.id === id)?.kind === "database"), database = root?.querySelector("[data-block-id]")?.getAttribute("data-block-id");
  if (rows && !linesFit(rows)) { toast?.notify(String(i18next.t("editor:pasteRefused")), "error"); return; }
  if (rows && database && pasteRowsInDatabase(database, rows)) {
    // A page cut inside a line stays a link to it there, and is put back.
    void putPastedCutsBack(adapter.session, blocks.flatMap((block) => block.children ?? [])).catch(() => undefined);
    return;
  }
  const refuse = () => toast?.notify(String(i18next.t("editor:pasteOnDatabasePage")), "error");
  const allCut = blocks.length > 0 && blocks.every((block) => pastesCut([block]));
  if (!allCut) refuse();
  void putPastedCutsBack(adapter.session, blocks).then((left) => {
    if (left) toast?.notify(cutLeftWords(left), left === "back" ? undefined : "error");
    else if (allCut) refuse();
  }, () => undefined);
}
