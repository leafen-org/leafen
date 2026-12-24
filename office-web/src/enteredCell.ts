// A workbook's cell as it was entered, and entered again as it was (enteredCells.ts keeps those not in the drive yet).
// The engine's `input` of a cell — what cell.set reads — says neither whether what was typed is words or a number (the
// text 007 has the input 007, which read again is 7) nor the number format typing gave the cell (a day's input is its
// serial number, an hour's a part of a day, an amount's or a share's a bare number): the value and the format go with it.
import type { EngineControl } from "./engine";
import { together, type Call } from "./engineCalls";

// `region`: the one `input` was typed in, read there as it is entered again; without it `input` is the engine's own,
// canonical. A formula that doesn't parse is entered again as it was kept, showing #ERROR! (the engine's `invalid:
// "keep"`), as the editor entered it. `value`: a number or words entered, no formula's. `text`: what a number shows.
export type Cell = { sheet: string; cell: string; input: string; region?: string; value?: number | string; format?: string; text?: string };

const asText = (input: unknown) => (input === null || input === undefined ? "" : String(input));

/** What the engine has in a cell; null where it can't be told. */
export async function heldBy(control: EngineControl, sheet: string, cell: string): Promise<Cell | null> {
  const now = (await control.request("cell.get", { cell, sheet }).catch(() => null)) as
    { input?: unknown; value?: unknown; formula?: string | null; text?: string; style?: { num_fmt?: string } } | null;
  if (!now) return null;
  const entered = { sheet, cell, input: asText(now.input), format: now.style?.num_fmt };
  if (now.formula) return entered;
  if (typeof now.value === "number") return { ...entered, value: now.value, text: now.text };
  return typeof now.value === "string" ? { ...entered, value: now.value } : entered;
}

/** Whether the engine has something else `now` in a cell than was entered, and whether it shows it in another number format. */
export const holdsOther = (kept: Cell, now: Cell): boolean => now.input !== kept.input || (kept.value !== undefined && typeof kept.value !== typeof now.value);
export const showsOther = (kept: Cell, now: Cell): boolean => kept.format !== undefined && kept.format !== now.format;

// A record of the cells kept before the value and the format went along (Leafen 0.10.2 and before) has neither. Its input
// is what the engine had, a number's written its one way: no zeros before or after, fifteen digits, a power of ten from
// there. What a number's never is — 007, 1/2/2020, sixteen digits — was words, and is entered as words again.
const numbers = /^-?(0|[1-9]\d{0,14})(\.\d*[1-9])?$|^-?[1-9](\.\d*[1-9])?E[+-]\d{2,}$/u;
const others = /^$|^=|^(TRUE|FALSE)$|^#/u;
const valueOf = ({ input, region, value, format }: Cell): Cell["value"] =>
  value !== undefined || format !== undefined || region !== undefined || others.test(input) ? value : numbers.test(input) ? Number(input) : input;

/** Enters a kept cell again where the engine has `now` in it: one undo, whatever it takes. */
export async function enterAgain(control: EngineControl, kept: Cell, now: Cell): Promise<void> {
  const { sheet, cell, input, region, format, text } = kept;
  const value = valueOf(kept);
  const engine = control.one();
  // As it is, not typed: a cell that shows shares takes a 3 typed for 3%.
  const number: Call = ["range.setValues", { sheet, range: cell, values: [[value]], parse: false }];
  // Words that would be read as something else go in behind an apostrophe, as they are typed, but where the cell's format is text, which takes all as it is.
  const typed = typeof value === "string" && now.format !== "@" ? `'${input}` : input;
  const calls: Call[] = [typeof value === "number" ? number : ["cell.set", { sheet, cell, input: typed, invalid: "keep", ...(typeof region === "string" ? { region } : {}) }]];
  if (showsOther(kept, now)) calls.push(["home.numberFormat", { sheet, range: cell, code: format }]);
  try {
    await together(engine, calls);
  } catch {
    // A protected sheet's cell takes no format but the one typing gives it: there the number is typed as it showed.
    if (typeof value !== "number" || !text) return;
    const shown = (await control.execute("app.region").catch(() => null)) as { region?: string } | null;
    await engine.execute("cell.set", { sheet, cell, input: text, region: shown?.region }).catch(() => undefined);
    if ((await heldBy(control, sheet, cell))?.value !== value) await together(engine, [number]).catch(() => undefined);
  }
}
