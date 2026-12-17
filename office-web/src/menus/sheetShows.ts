// Whether each sheet of a workbook open in the spreadsheet engine shows its
// gridlines, its row and column headings and its formulas in place of what they
// come to, for View › Show's ticks, as the
// original ticks them: what the file says of each sheet's view as it opens
// (the engine answers no question of it), then what each toggle answers.
// Kept by the sheet's name, for the one workbook a page edits.
import type { MessageKey } from "../i18n";
import { entriesOf, partOf } from "../zip";
import type { Line } from "./types";

export type Shows = { gridlines: boolean; headings: boolean; formulas: boolean };

let kept = new Map<string, Shows>();

/** A value of an attribute of a tag, or undefined. */
const attribute = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
const off = (value: string | undefined) => value === "0" || value === "false";

/** Reads what each sheet's view shows from the workbook the page opens, as the file has it. */
export async function readSheetShows(bytes: Uint8Array): Promise<void> {
  const entries = entriesOf(bytes) ?? [];
  const part = async (name: string) => {
    const entry = entries.find((one) => one.name === name);
    return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  };
  const [book, links] = await Promise.all([part("xl/workbook.xml"), part("xl/_rels/workbook.xml.rels")]);
  const targets = new Map([...links.matchAll(/<Relationship\b[^>]*>/gu)].map(([tag]) => [attribute(tag, "Id"), attribute(tag, "Target")]));
  const shows = new Map<string, Shows>();
  for (const [tag] of book.matchAll(/<sheet\b[^>]*>/gu)) {
    const target = targets.get(attribute(tag, "r:id"));
    const name = attribute(tag, "name");
    if (!target || name === undefined) continue;
    // A sheet's views come before its cells: the head of its part is enough.
    const view = /<sheetView\b[^>]*>/u.exec((await part(target.startsWith("/") ? target.slice(1) : `xl/${target}`)).slice(0, 8192))?.[0] ?? "";
    shows.set(name.replace(/&amp;/gu, "&").replace(/&lt;/gu, "<").replace(/&gt;/gu, ">").replace(/&quot;/gu, "\"").replace(/&apos;/gu, "'"),
      { gridlines: !off(attribute(view, "showGridLines")), headings: !off(attribute(view, "showRowColHeaders")), formulas: ["1", "true"].includes(attribute(view, "showFormulas") ?? "") });
  }
  kept = shows;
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
