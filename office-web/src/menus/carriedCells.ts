// Cells copied in one workbook and pasted in another opened in another tab. The computer's clipboard has them as they
// show, and the engine's own copy, with their formulas, formats and rules, is in the tab they were copied in alone. So a
// copy leaves the cells for the other tabs as a small workbook of theirs, made by the engine and kept in this browser
// (shared-web copiedCells.ts): their first sheet the cells at the place they were copied from, so that what a formula
// refers to beside them stands where it did, and their second what they came to, which another workbook couldn't work
// out. A paste opens it beside the workbook, copies the cells out of it and closes it, the person's workbook in front
// again within the frame, and pastes them as any copy of the engine's own: with one undo, and by Paste special's lines too.
import { carriedCells, keepCarriedCells } from "@leafen/shared-web/copiedCells";
import { drawn, type Call, type Control } from "../engineCalls";

/** What the engine's copy answers with. */
export type CopiedCells = { range?: string; text?: string; html?: string; record?: string };
type Carried = {
  /** Which copy it is: the mark in the clipboard's HTML, and its words' print, where a clipboard has no HTML. */
  mark: string; words: string;
  /** The cells in the small workbook. */
  range: string;
  /** The small workbook, base64. */
  book: string;
};

/** Most cells carried with the copy itself; more are carried once it shows, and past the second not at all: their words are pasted. */
const atOnce = 20_000;
const most = 300_000;

/** The mark the engine puts in a copy's HTML, which copy it is. */
export const markIn = (html: string | undefined): string => /<table[^>]*\sdata-gridcraft-copy="([^"]*)"/u.exec(html ?? "")?.[1] ?? "";

/** A copy's words known again, however a program leaves their line ends: their length and a hash. */
export function printOf(text: string): string {
  let hash = 0x811c9dc5;
  let length = 0;
  const words = text.replace(/[\r\n]+$/u, "");
  for (let at = 0; at < words.length; at += 1) {
    const code = words.charCodeAt(at);
    if (code === 13) continue;
    hash = Math.imul(hash ^ code, 0x01000193) >>> 0;
    length += 1;
  }
  return `${length}.${hash.toString(16)}`;
}

const lettersOf = (column: number): string => (column > 0 ? lettersOf(Math.floor((column - 1) / 26)) + String.fromCharCode(65 + ((column - 1) % 26)) : "");
const columnOf = (letters: string): number => [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0);
type Area = { left: number; top: number; right: number; bottom: number; whole: boolean };

/** One range as the engine writes it: "B2", "A1:G7", "A:C", "3:5"; null for several. */
export function areaOf(range: string): Area | null {
  const found = /^\$?([A-Z]*)\$?(\d*)(?::\$?([A-Z]*)\$?(\d*))?$/u.exec(range);
  if (!found || !(found[1] || found[2])) return null;
  const [, left, top, right = left, bottom = top] = found;
  return { left: left ? columnOf(left) : 1, top: top ? Number(top) : 1, right: right ? columnOf(right) : 16_384, bottom: bottom ? Number(bottom) : 1_048_576, whole: !left || !top };
}
const cellAt = (column: number, row: number) => `${lettersOf(column)}${row}`;

type Book = { selection?: string; activeSheet?: number; sheets?: { usedRange?: string }[] };

type Answer = { value?: unknown; failed?: true };
/** Sends commands to be done in one frame, each answered or failed on its own. */
const inOneFrame = (engine: Control, calls: Call[]): Promise<Answer[]> =>
  Promise.all(calls.map(([command, parameters]) => engine.execute(command, parameters ?? {}).then((value): Answer => ({ value }), (): Answer => ({ failed: true }))));
const failed = (answers: Answer[]) => answers.some((answer) => answer.failed);

/** The person's workbook in front again: the first the engine opened. */
const back: Call = ["window.activate", { index: 0 }];
/**
 * Closes the workbooks opened beside the person's, by where the engine said it put them, the last first: only one that
 * is there is brought in front to be closed, since what is closed is what is in front.
 */
const closing = (opened: Answer[]): Call[] => opened.map(({ value }) => (value as { index?: number } | undefined)?.index ?? 0).filter((index) => index > 0)
  .sort((one, other) => other - one).flatMap((index): Call[] => [["window.activate", { index }], ["file.close", { document: true, force: true }]]).concat([back]);

/** Makes the small workbook of what the engine has copied, put at `at`; its bytes, base64, or nothing where it can't. */
async function bookOf(engine: Control, at: string): Promise<string | undefined> {
  const answers = await inOneFrame(engine, [
    ["file.new"],
    ["edit.paste", { at }],
    ["edit.pasteSpecial", { what: "columnWidths", at }],
    ["home.insertSheet", { name: "2" }],
    ["edit.pasteSpecial", { what: "valuesAndNumberFormats", at }],
    ["sheet.activate", { sheet: 0 }],
    ["file.saveBytes", { format: "xlsx" }],
    back,
  ]);
  await inOneFrame(engine, closing(answers.slice(0, 1)));
  return failed(answers) ? undefined : (answers.at(-2)?.value as { base64?: string } | undefined)?.base64;
}

/**
 * Copies the cells chosen, as `edit.copy` does with `parameters`, and has them kept for the other tabs, `keep` told of the
 * copy first. `engine` is the one under what a protected sheet refuses (pageEngine.ts): these commands go in one frame.
 */
export async function copyCells(engine: Control, parameters: object, user: string, keep: (copied: CopiedCells) => void): Promise<CopiedCells> {
  const { selection = "", sheets, activeSheet = 0 } = ((await engine.execute("document.inspect", {}).catch(() => null)) ?? {}) as Book;
  const area = areaOf(selection);
  const used = areaOf(sheets?.[activeSheet]?.usedRange ?? "A1");
  const count = area && used ? Math.max(0, Math.min(area.bottom, used.bottom) - area.top + 1) * Math.max(0, Math.min(area.right, used.right) - area.left + 1) : 0;
  const soon = area !== null && count <= atOnce;
  const at = area ? cellAt(area.left, area.top) : "";
  const copying = engine.execute("edit.copy", parameters) as Promise<CopiedCells>;
  const made = soon ? bookOf(engine, at) : null;
  const copied = (await copying) ?? {};
  keep(copied);
  const block = areaOf(copied.range ?? "");
  if (!copied.text || !block || (block.right - block.left + 1) * (block.bottom - block.top + 1) > most) return copied;
  // Rows a filter hides aren't copied: what was put at the place chosen is as large as what was.
  const corner = area ?? block;
  const range = area?.whole ? selection : `${cellAt(corner.left, corner.top)}:${cellAt(corner.left + block.right - block.left, corner.top + block.bottom - block.top)}`;
  const { html, text } = copied;
  const carry = (book: string | undefined) =>
    keepCarriedCells(book ? JSON.stringify({ mark: markIn(html), words: printOf(text), range, book } satisfies Carried) : undefined, user);
  if (made) void made.then(carry);
  else void drawn().then(() => bookOf(engine, cellAt(corner.left, corner.top))).then(carry);
  return copied;
}

/** The cells carried, if they are of the copy the clipboard has: by the mark in its HTML, or, with none, by its words. */
export function carriedOf(html: string | undefined, text: string | undefined): Carried | null {
  const kept = carriedCells();
  if (!kept) return null;
  const mark = markIn(html);
  // Told by the mark before all of it is read: it stands first.
  if (mark ? !kept.startsWith(`{"mark":${JSON.stringify(mark)},`) : !text) return null;
  try {
    const carried = JSON.parse(kept) as Carried;
    return (mark || carried.words === printOf(text ?? "")) && carried.book ? carried : null;
  } catch {
    return null;
  }
}

/** The cells carried last, whatever the clipboard holds: where the browser doesn't let the page read it. */
export function carriedLast(): Carried | null {
  try {
    const carried = JSON.parse(carriedCells() ?? "null") as Carried | null;
    return carried?.book ? carried : null;
  } catch {
    return null;
  }
}

/** What Paste special takes of the copied cells, as the engine's command has it; none for a plain paste. */
export type Special = { what: string; transpose?: boolean };

/** Puts the cells carried where the person is, all of them or what Paste special takes; it rejects as the engine does. */
export async function pasteCarried(engine: Control, { range, book }: Carried, special?: Special): Promise<unknown> {
  // What the cells came to is on the second sheet: worked out again without what they read, they come to something else.
  const values = /^values/u.test(special?.what ?? "");
  const answers = await inOneFrame(engine, [
    // A new workbook nothing was put in yet gives way to one opened: with another beside it, it stays.
    ["file.new"],
    ["file.open", { name: "copied.xlsx", base64: book }],
    ["edit.copy", { range, ...(values ? { sheet: 1 } : {}) }],
    back,
  ]);
  const taken = !failed(answers);
  const pasted = taken ? engine.execute(special ? "edit.pasteSpecial" : "edit.paste", special ?? {}) : Promise.reject(new Error("The copied cells couldn't be read."));
  void inOneFrame(engine, closing(answers.slice(0, 2)));
  return pasted;
}

/** A copy's words as rows of cells, as programs put a table on the clipboard: tabs between cells, a cell with a tab, a quote or a line end of its own in quotes. */
function rowsIn(text: string): string[][] {
  const rows: string[][] = [[]];
  const cells = /(?:^|(\t|\r?\n))(?:"((?:[^"]|"")*)"(?=\t|\r?\n|$)|([^\t\r\n]*))/gu;
  for (const [, before, quoted, plain = ""] of text.replace(/\r?\n$/u, "").matchAll(cells)) {
    if (before && before !== "\t") rows.push([]);
    rows[rows.length - 1].push(quoted === undefined ? plain : quoted.replaceAll('""', '"'));
  }
  return rows;
}

/** A copy's words with its rows and columns turned. */
export function turned(text: string): string {
  const rows = rowsIn(text);
  const written = (cell: string) => (/[\t\r\n"]/u.test(cell) ? `"${cell.replaceAll('"', '""')}"` : cell);
  return Array.from({ length: Math.max(...rows.map((row) => row.length)) }, (_, column) => rows.map((row) => written(row[column] ?? "")).join("\t")).join("\n");
}
