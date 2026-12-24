import { i18next } from "@/i18n";

// The menu rows that take a block, a page or a database away, by the row's
// key in the catalogs. Whichever its name is, someone looking for it types
// the word they know: "삭제", "지우기" or "delete" found 삭제 on a line and
// nothing on a database or a page, whose row is 휴지통으로 옮기기.
const DELETE_ROWS = ["blockHandle:menu.delete", "blockHandle:database.moveToTrash", "rowMenu:actions.moveToTrash"] as const;

// A Korean screen's other everyday word for it.
const KOREAN_WORD = "지우기";

/**
 * The words the row shown as `label` is found by besides its name where it
 * deletes: the screen language's word for it, English's, and Korean's other
 * one on a Korean screen; none for any other row. No screen shows them.
 */
export function menuDeleteWords(label: string): readonly string[] {
  if (!label || !DELETE_ROWS.some((key) => i18next.t(key, { defaultValue: "" }) === label)) return [];
  const korean = (i18next.resolvedLanguage ?? i18next.language ?? "").toLowerCase().startsWith("ko");
  const words = [i18next.t("blockHandle:menu.delete", { defaultValue: "" }), "Delete", korean ? KOREAN_WORD : ""];
  return [...new Set(words)].filter((word) => word && word !== label);
}
