// A workbook's locale kept with its file (File › Settings › Locale). An Excel file has no place for one, so the drive
// keeps it beside the file (sheetLocale.ts LOCALE_PROPERTY), which a copy takes with it (keptBeside.ts), and with each of
// its versions, so that one restored has the locale it had. A workbook made or put in here has one from the start
// (shared-web workbookLocale.ts). One that has none is never given one by itself: its amounts and days are shown to each
// person in theirs, and its formulas read and write words as they did, till someone who may edit it chooses one.
//
// The locale is the workbook's to its engine too: chosen, everything typed and imported in it is read there and its
// formulas are worked out anew there, one step to undo. So the engine says which it is (`own`), and each save takes it
// along with the content it goes with (wopi.ts), never one without the other.
import { keptLocale, ownLocale, setWorkbookLocale } from "./menus/sheetLocale";
import type { Kind } from "./engine";
import { engineOf } from "./kinds";
import type { DriveFacts } from "./wopi";

/** The locale of the workbook open in an editor's engine: given anew, one step to undo, and what it is now ("" for none). */
export type EngineLocale = { give: (tag: string) => Promise<void>; own: () => Promise<string> };
let open: EngineLocale | null = null;

/** The workbook this page edits, whose locale File › Settings gives; null once it is let go. */
export function editingLocaleOf(engine: EngineLocale | null): void {
  open = engine;
}

/** Has the workbook opening take the locale the drive keeps with its file, or none. Another kind of file leaves the workbook's locale as it was. */
export function takeFileLocale(facts: DriveFacts): void {
  if (engineOf(facts.mimeType, facts.name ?? "") === "xlsx") setWorkbookLocale(keptLocale(facts.appProperties));
}

/** File › Settings' locale: the workbook has it at once, and the drive keeps it from its next save, which this is a change for. */
export async function giveFileLocale(tag: string): Promise<void> {
  await open?.give(tag);
  await followEngineLocale();
}

/** What the page writes amounts and days in follows the workbook's locale as its engine has it: chosen, undone or done again. */
export async function followEngineLocale(): Promise<void> {
  const own = await open?.own().catch(() => undefined);
  if (own !== undefined && own !== ownLocale()) setWorkbookLocale(own);
}

/** The content of a workbook says the locale it was worked out in (wopi.ts `Content`), "none" for none: it is the one opened, whatever was said of the file a moment before. */
export function takeContentLocale(locale: string | undefined): void {
  if (locale !== undefined) setWorkbookLocale(locale === "none" ? "" : locale);
}

/** What goes with the content of a file of this kind saved, copied or kept here: a workbook's own locale as its engine has it now, "none" for none; nothing of another kind's. */
export async function localeSaved(kind: Kind | null): Promise<string | undefined> {
  if (kind !== "xlsx") return undefined;
  await followEngineLocale();
  return ownLocale() || "none";
}
