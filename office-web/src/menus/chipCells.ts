// The chips among the cells picked in a sheet, for what is done to all of
// them at once — Format › Smart chips' looks of people chips (smartChips.ts)
// and Data › Data extraction (ExtractPanel.tsx): every cell picked, a whole
// column or row as far as the sheet holds anything, however many. A chip is
// a link whose words are its name, and the engine tells a cell's link only
// of that cell: the cells with words are found first, from the sheet's
// values read a block at a time, and only they are asked of, a frame's worth
// together. None is left out without a word: the engine turns a command away
// while too many wait for an answer — and other screens ask it meanwhile —,
// and what it turned away is asked again.
import { drawn, perFrame, type Call } from "../engineCalls";
import { rangeOf, type Engine, type Range } from "./sheetCells";
import { letters } from "./smartChips";

/** A cell with a link: where it is, the link and the words shown. */
export type Linked = { cell: string; column: number; row: number; target: string; text: string };
export type Picked = {
  sheet: string;
  /** The first range picked, as picked: whole columns and rows as wide as the sheet. */
  chosen: Range;
  /** The cells with links among those picked, row by row. */
  links: Linked[];
};
type Asking = {
  /** Asked between frames: where it no longer holds — other cells picked meanwhile — the asking stops, and answers null. */
  still?: () => boolean;
  /** Where commands are sent the last time, to say why one is still refused: without it, one still refused is thrown. */
  told?: Engine;
};

/** How many of a sheet's values are read at once. */
const block = 20_000;
/** How many times what the engine turned away is asked again, quietly. */
const tries = 3;

/** Commands sent in order, a frame's worth at a time, those the engine turned away sent again; their answers, in that order. */
export async function answered(engine: Engine, calls: Call[], { still = () => true, told }: Asking = {}): Promise<unknown[] | null> {
  const answers: unknown[] = new Array(calls.length).fill(null);
  let left = calls.map((_, n) => n);
  let why: unknown = null;
  for (let round = 0; left.length && round <= tries; round++) {
    // The last time, where there is one, through what says why.
    const ask = round === tries && told ? told : engine;
    const turned: number[] = [];
    for (let from = 0; from < left.length; from += perFrame) {
      await Promise.all(left.slice(from, from + perFrame).map(async (n) => {
        const [command, parameters = {}] = calls[n];
        answers[n] = await ask(command, parameters).catch((error: unknown) => ((why = error), turned.push(n), null));
      }));
      if (!still()) return null;
    }
    left = turned.sort((one, other) => one - other);
    if (left.length) await drawn();
  }
  if (left.length && !told) throw why;
  return answers;
}

type Book = { sheets?: { name: string; usedRange?: string | null }[]; activeSheet?: number; selection?: string };
type Read = { hyperlink?: { target?: string } | null; text?: string } | null;

const overlap = (one: Range, other: Range): Range | null => {
  const from: [number, number] = [Math.max(one.from[0], other.from[0]), Math.max(one.from[1], other.from[1])];
  const to: [number, number] = [Math.min(one.to[0], other.to[0]), Math.min(one.to[1], other.to[1])];
  return from[0] > to[0] || from[1] > to[1] ? null : { from, to };
};
const a1 = (column: number, row: number) => `${letters(column)}${row}`;

/** The links in the cells picked in the sheet shown: of all its ranges, or of the first alone. */
export async function linksPicked(engine: Engine, { first = false, ...asking }: Asking & { first?: boolean } = {}): Promise<Picked | null> {
  const [book] = ((await answered(engine, [["document.inspect"]], asking)) ?? []) as [Book | undefined];
  if (!book) return null;
  const { name: sheet = "", usedRange = null } = book.sheets?.[book.activeSheet ?? 0] ?? {};
  const ranges = String(book.selection ?? "A1").split(",").map(rangeOf);
  const chosen = ranges[0];
  const used = usedRange ? rangeOf(usedRange) : null;
  const areas = (first ? [chosen] : ranges).flatMap((range) => (used ? overlap(range, used) ?? [] : []));
  // The cells holding words, the only ones a chip can be in; a cell in two ranges picked is one.
  const worded = new Map<string, [number, number]>();
  for (const { from, to } of areas) {
    const rows = Math.max(1, Math.floor(block / (to[0] - from[0] + 1)));
    for (let top = from[1]; top <= to[1]; top += rows) {
      const bottom = Math.min(to[1], top + rows - 1);
      const read = await answered(engine, [["sheet.read", { sheet, range: `${a1(from[0], top)}:${a1(to[0], bottom)}` }]], asking);
      if (!read) return null;
      const { values = [] } = (read[0] ?? {}) as { values?: unknown[][] };
      values.forEach((row, r) => row.forEach((value, c) => {
        if (typeof value === "string" && value) worded.set(a1(from[0] + c, top + r), [from[0] + c, top + r]);
      }));
    }
  }
  const cells = [...worded].sort(([, [c1, r1]], [, [c2, r2]]) => r1 - r2 || c1 - c2);
  const read = (await answered(engine, cells.map(([cell]): Call => ["cell.get", { sheet, cell }]), asking)) as Read[] | null;
  if (!read) return null;
  const links = cells.flatMap(([cell, [column, row]], n): Linked[] => {
    const target = read[n]?.hyperlink?.target;
    return target ? [{ cell, column, row, target, text: read[n]?.text ?? "" }] : [];
  });
  return { sheet, chosen, links };
}

/** The links the cells have now, in their order: what was found is checked again before it is written over. */
export async function linksNow(engine: Engine, sheet: string, cells: string[], asking: Asking = {}): Promise<(string | undefined)[] | null> {
  const read = (await answered(engine, cells.map((cell): Call => ["cell.get", { sheet, cell }]), asking)) as Read[] | null;
  return read && read.map((one) => one?.hyperlink?.target ?? undefined);
}

/** What each of a list's things is, each asked once however often it is listed, a few asked together. */
export async function eachOnce<T>(keys: string[], ask: (key: string) => Promise<T>, atOnce = 6): Promise<Map<string, T>> {
  const wanted = [...new Set(keys)];
  const answers = new Map<string, T>();
  let next = 0;
  const one = async () => {
    for (let key = wanted[next++]; key !== undefined; key = wanted[next++]) answers.set(key, await ask(key));
  };
  await Promise.all(Array.from({ length: Math.min(atOnce, wanted.length) }, one));
  return answers;
}
