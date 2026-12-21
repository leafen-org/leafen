// Whether each sheet of a workbook open in the spreadsheet engine shows its
// gridlines, its row and column headings and its formulas in place of what they
// come to, for View › Show's ticks, as the
// original ticks them: what the file says of each sheet's view as it opens
// (the engine answers no question of it), then what each toggle answers.
// Kept by the sheet's name, for the one workbook a page edits.
import type { MessageKey } from "../i18n";
import { tellProtections, type Allowed } from "../protectedSheet";
import { entriesOf, partOf, partPieces, type Entry } from "../zip";
import type { Line } from "./types";

export type Shows = { gridlines: boolean; headings: boolean; formulas: boolean };

let kept = new Map<string, Shows>();

/** A value of an attribute of a tag, or undefined. */
const attribute = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
const off = (value: string | undefined) => value === "0" || value === "false";

/** The workbook's sheets, by their names, and the parts of the file they are in. */
async function sheetsOf(bytes: Uint8Array): Promise<{ name: string; entry: Entry }[]> {
  const entries = entriesOf(bytes) ?? [];
  const part = async (name: string) => {
    const entry = entries.find((one) => one.name === name);
    return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  };
  const [book, links] = await Promise.all([part("xl/workbook.xml"), part("xl/_rels/workbook.xml.rels")]);
  const targets = new Map([...links.matchAll(/<Relationship\b[^>]*>/gu)].map(([tag]) => [attribute(tag, "Id"), attribute(tag, "Target")]));
  return [...book.matchAll(/<sheet\b[^>]*>/gu)].flatMap(([tag]) => {
    const target = targets.get(attribute(tag, "r:id"));
    const name = attribute(tag, "name");
    const entry = target && entries.find((one) => one.name === (target.startsWith("/") ? target.slice(1) : `xl/${target}`));
    return entry && name !== undefined ? [{ name: unescaped(name), entry }] : [];
  });
}
const unescaped = (name: string) => name.replace(/&amp;/gu, "&").replace(/&lt;/gu, "<").replace(/&gt;/gu, ">").replace(/&quot;/gu, "\"").replace(/&apos;/gu, "'");

/** The first tag named so in a part, or "": read from its head on, a piece at a time, as far as the tag or `before` — one that comes after it. */
async function firstTag(bytes: Uint8Array, entry: Entry, name: string, before?: string): Promise<string> {
  const letters = new TextDecoder();
  const tag = new RegExp(`<${name}[\\s/>]`, "u");
  const past = before ? new RegExp(`<${before}[\\s/>]`, "u") : null;
  // A tail long enough to hold either name's beginning, of what has been read and not found in.
  const tail = Math.max(name.length, before?.length ?? 0) + 2;
  let seen = "";
  let found = "";
  await partPieces(bytes, entry, (piece) => {
    seen += letters.decode(piece, { stream: true });
    const at = tag.exec(seen)?.index ?? -1;
    if (at >= 0) {
      const end = seen.indexOf(">", at);
      if (end >= 0) return Boolean((found = seen.slice(at, end + 1)));
      seen = seen.slice(at);
      return false;
    }
    if (past?.test(seen)) return true;
    seen = seen.slice(-tail);
    return false;
  });
  return found;
}

/** Reads what each sheet's view shows from the workbook the page opens, as the file has it: a sheet's views come before its cells, and only its head is read. */
export async function readSheetShows(bytes: Uint8Array): Promise<void> {
  const shows = new Map<string, Shows>();
  for (const { name, entry } of await sheetsOf(bytes)) {
    const view = await firstTag(bytes, entry, "sheetView", "sheetData");
    shows.set(name,
      { gridlines: !off(attribute(view, "showGridLines")), headings: !off(attribute(view, "showRowColHeaders")), formulas: ["1", "true"].includes(attribute(view, "showFormulas") ?? "") });
  }
  kept = shows;
}

/**
 * What the protection of each protected sheet allows, as its file says, for those the engine says are protected:
 * the protection comes after a sheet's cells, so the part is gone through, and only a protected sheet's.
 */
export async function readSheetProtections(bytes: Uint8Array, guarded: Set<string>): Promise<void> {
  const allowed = new Map<string, Allowed>();
  for (const { name, entry } of await sheetsOf(bytes)) {
    if (!guarded.has(name)) continue;
    // What it keeps from being done is said where it isn't what stands unsaid.
    const lock = await firstTag(bytes, entry, "sheetProtection");
    if (!lock) continue;
    const objects = attribute(lock, "objects");
    allowed.set(name, { objects: objects === undefined || off(objects), links: off(attribute(lock, "insertHyperlinks")), formats: off(attribute(lock, "formatCells")) });
  }
  tellProtections(allowed);
}

/** What a sheet shows, as read and since toggled; both, for a sheet read nothing of. */
export const sheetShows = (sheet: string): Shows => kept.get(sheet) ?? { gridlines: true, headings: true, formulas: false };

/** A sheet's gridlines or headings turned on or off, as the engine answered the toggle. */
export function shown(sheet: string, which: keyof Shows, on: boolean): void {
  kept.set(sheet, { ...sheetShows(sheet), [which]: on });
}

/** View › Show's line for what a sheet shows: ticked as the sheet shows it, kept as the engine answers its toggle. */
export const showsLine = (label: MessageKey, which: keyof Shows, command: string, more: Partial<Exclude<Line, "line">> = {}): Line => ({
  label, on: (here) => here.view[which] === true,
  do: async (doing) => {
    const sheet = String(doing.here?.().view.sheet ?? "");
    const now = (await doing.run(command)) as { on?: unknown } | undefined;
    if (typeof now?.on === "boolean") shown(sheet, which, now.on);
  },
  ...more,
});
