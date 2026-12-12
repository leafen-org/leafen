import { i18next } from "@/i18n";
import { copyText } from "@/lib/copyText";
import { appToastStack } from "@/lib/productToast";

/**
 * A phone's tap on a table cell of a value nobody writes (cellPressChoosesRow), which chooses no row there: an
 * ID's copies the ID it shows and says so, as a card's ID does (CardValuePress); a tap on when or by whom the row
 * was made or last edited does nothing. A finger's slide over any of them only scrolls the table.
 */
export function phoneKeptValueTap(cell: HTMLElement, type: string) {
  if (type !== "unique_id") return;
  const text = cell.innerText.trim();
  if (!text) return;
  void copyText(text).then((copied) => { if (copied) appToastStack()?.notify(i18next.t("propertyCell:valueCopied")); });
}
