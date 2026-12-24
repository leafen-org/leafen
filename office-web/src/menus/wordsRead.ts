// The words a menu or a window puts in a workbook's cells — a file's rows, what takes a word's place, the parts of a
// split text, a rule's value — are read as if typed there in a workbook that has a locale of its own (sheetFileLocale.ts),
// so that 1/2/2020 is the same day however it comes in; and a sheet's values downloaded are written as its cells show, so
// that a file put in again has the days it had. In one that has none, words are read, and values written, the engine's
// own way, en-US, as they were before workbooks had one.
import type { Control } from "../engineCalls";

/**
 * What the engine's copy and paste are told of the region: a workbook's words on the clipboard are its cells as they show
 * in the region it is drawn in, its own or the person's, and words pasted in it are read as if typed there, a formula
 * that doesn't parse kept as typed.
 */
export async function regionShown(control: Pick<Control, "execute">): Promise<{ region?: string; invalid?: "keep" }> {
  const shown = (await control.execute("app.region", {}).catch(() => undefined)) as { region?: unknown } | null | undefined;
  return typeof shown?.region === "string" ? { region: shown.region, invalid: "keep" } : {};
}

/** What a command that puts words in cells, or writes them out as values, is told of the region they are in. */
export async function wordsRead(control: Pick<Control, "execute">): Promise<{ region?: string }> {
  const shown = (await control.execute("app.region", {}).catch(() => undefined)) as { region?: unknown; own?: unknown } | null | undefined;
  return shown?.own && typeof shown.region === "string" ? { region: shown.region } : {};
}
