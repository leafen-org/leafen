// Data › Split text to columns: the text of the cells chosen in a column parted at a separator, the first part left where
// it was and the others put in the columns after it, each read as typed there. What the cells it covers had is counted,
// to be told, as nothing asks before it is covered. All of it is one undo.
import { together, type Call } from "../engineCalls";
import { cellsIn, named, type Area, type Cell, type Cells, type Engine, type Range } from "./sheetCells";
import { letters } from "./smartChips";
import { wordsRead } from "./wordsRead";

/** Where a quote opened at `at` ends, a doubled one being a quote in it; -1 for one that never does, which is a letter as any. */
function closed(text: string, at: number): number {
  for (let n = at + 1; n < text.length; n += 1) {
    if (text[n] !== '"') continue;
    if (text[n + 1] !== '"') return n;
    n += 1;
  }
  return -1;
}

/** The parts of a text, without the spaces round them; one in quotes is whole, separators and all. */
export function partsOf(text: string, separator: string): string[] {
  const parts: string[] = [];
  let part = "";
  for (let at = 0; at < text.length; ) {
    const end = text[at] === '"' && !part.trim() ? closed(text, at) : -1;
    if (text.startsWith(separator, at)) {
      parts.push(part.trim());
      part = "";
      at += separator.length;
    } else if (end >= 0) {
      part = text.slice(at + 1, end).replaceAll('""', '"');
      at = end + 1;
    } else {
      part += text[at];
      at += 1;
    }
  }
  return [...parts, part.trim()];
}

/** What would be reckoned as it is typed, not kept: "=…", and after a sign anything but one number ("+82-10-1234", "-b"). */
const reckoned = /^(=|[+-](?!\s*\p{Sc}?[\d.,\s]*(e[+-]?\d+)?\s*[%\p{Sc}]?$))/iu;
/** A part as it is typed to be what it says: one that would be reckoned stays its words, and one that begins with the mark for words keeps it. */
const typed = (part: string) => (part.startsWith("'") || reckoned.test(part) ? `'${part}` : part);

/** The separator found by itself: a tab where any of the cells has one, else a comma; none where they have neither. */
const foundIn = (texts: Cell[]): string | null => ["\t", ","].find((one) => texts.some((text) => typeof text === "string" && text.includes(one))) ?? null;

const lastColumn = 16_384;
/** The most runs of rows, each with as many parts, that take the look of the cells they came from: a list more ragged keeps to its words. */
const mostRuns = 400;

export type Split =
  /** Parted: how far it reaches, and how many cells that had something else it covers. */
  | { to: Range; covered: number }
  /** Nothing to part, or more columns than a sheet has. */
  | "whole" | "past";

/** Parts the first column of cells read before (`cells`) at a separator, or the one found in them (null). */
export async function splitText(engine: Engine, cells: Cells, separator: string | null): Promise<Split> {
  const texts = cells.shown.map(([cell]) => cell);
  const at = separator ?? foundIn(texts);
  const parted = texts.map((text) => (at && typeof text === "string" && text.includes(at) ? partsOf(text, at) : []));
  const most = parted.reduce((n, parts) => Math.max(n, parts.length), 0);
  if (most < 2) return "whole";
  const { from: [column, top], to: [, last] } = cells.range;
  if (column + most - 1 > lastColumn) return "past";
  const had = await cellsIn(engine, cells.sheet, { from: [column + 1, top], to: [column + most - 1, last] });
  const covered = parted.reduce((n, parts, row) => n + parts.slice(1).filter((part, k) => (had[row]?.[k] ?? null) !== null && String(had[row][k]) !== part).length, 0);
  // Each part looks as the cell it came from: that cell filled to the right first, over as many columns, then the words.
  const runs: { from: number; to: number; columns: number }[] = [];
  parted.forEach(({ length }, row) => {
    const run = runs.at(-1);
    if (length < 2) return;
    if (run?.to === row - 1 && run.columns === length) run.to = row;
    else runs.push({ from: row, to: row, columns: length });
  });
  const sheet = `'${cells.sheet.replace(/'/gu, "''")}'!`;
  const looks = runs.length > mostRuns ? [] : runs.map((run): Call => ["edit.fillRight", { range: `${sheet}${named({ from: [column, top + run.from], to: [column + run.columns - 1, top + run.to] })}` }]);
  const areas: Area[] = [{ range: `${letters(column)}${top}`, values: parted.map((parts) => (parts.length < 2 ? [] : parts.map(typed))), parse: true }];
  await together({ execute: engine }, [...looks, ["range.setValues", { sheet: cells.sheet, areas, parse: true, ...(await wordsRead({ execute: engine })) }]]);
  return { to: { from: [column, top], to: [column + most - 1, last] }, covered };
}
