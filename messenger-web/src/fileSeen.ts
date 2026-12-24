// When the reader last opened a file of a list, as its line says it.
import type { Filed } from "./readFiles";
import type { Words } from "./words";

export function seenWords(t: Words, language: string, one: Filed): string {
  if (!one.viewed) return "";
  const at = new Date(one.viewed * 1000);
  if (at.toDateString() === new Date().toDateString()) return t("viewedToday");
  return t("viewedOn", { day: new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at) });
}
