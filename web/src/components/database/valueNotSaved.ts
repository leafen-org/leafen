import { i18next } from "@/i18n";
import { appToastStack } from "@/lib/productToast";
import { sayWithWrittenWords } from "@/lib/writtenWordsCopy";
import type { DbProperty } from "@/lib/types";

// The values a person types rather than picks.
const TYPED_VALUES: ReadonlySet<DbProperty["type"]> = new Set(["title", "rich_text", "number", "url", "email", "phone"]);

/**
 * Says that a value written in a cell wasn't saved, its row or property gone
 * or no longer theirs to change since: what was typed is said by its words and
 * offered to copy, a value picked or cleared said alone.
 */
export function sayValueNotSaved(value?: unknown, type?: DbProperty["type"]): void {
  const words = type && TYPED_VALUES.has(type) && (typeof value === "string" || typeof value === "number") ? String(value).trim() : "";
  if (words) sayWithWrittenWords(i18next.t("syncStatusBadge:pageClosedText", { line: words.slice(0, 40) }), new Map([["value", words]]));
  // A value cleared, its row gone: nothing of theirs is lost.
  else if (value !== null && value !== "") appToastStack()?.notify(i18next.t("databaseView:toast.couldntSaveChanges"), "error");
}
