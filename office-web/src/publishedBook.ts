// A workbook published to the web, as its address asks for it (the publish window makes it, PublishWindow.tsx):
// as a page, whole or one of its sheets alone, or as a file — the workbook itself, as an OpenDocument spreadsheet
// (ods/odsOf.ts), a sheet's values between commas or tabs, or a PDF of its pages. `output` and `single` are the
// names it is asked by; a sheet goes by its name here, as an Excel file's has no number of its own a person sees.
// What is made is made of the published bytes alone, here in the reader's browser: nothing more of the file is
// asked of the drive than the page itself asks.
import { download, downloadedAs, lastRowEnded } from "./download";
import { openInEngine } from "./engine";
import { t } from "./i18n";
import { lightRegion, ownLocale } from "./menus/sheetLocale";
import { vendor } from "./read";
import { Said } from "./refusals";
import { entriesOf, partOf } from "./zip";

export const outputs = ["html", "csv", "tsv", "pdf", "xlsx", "ods"] as const;
export type Output = (typeof outputs)[number];
export type Asked = { output: Output; sheet: string | null };

/** What a published workbook's address asks for. */
export function askedOf(search: string): Asked {
  const asked = new URLSearchParams(search);
  const output = outputs.find((one) => one === asked.get("output")) ?? "html";
  return { output, sheet: asked.get("sheet") };
}

/** The words an address asks for a range and a format by; none for the whole workbook as a page. */
export const askingFor = ({ output, sheet }: Asked): Record<string, string> => ({
  ...(sheet === null ? {} : { sheet, single: "true" }),
  ...(output === "html" ? {} : { output }),
});

/** A workbook's sheets by their names, in their order, but those hidden in it. */
export async function sheetsOf(bytes: Uint8Array): Promise<string[]> {
  const entry = entriesOf(bytes)?.find(({ name }) => name === "xl/workbook.xml");
  if (!entry) return [];
  const book = new DOMParser().parseFromString(new TextDecoder().decode(await partOf(bytes, entry)), "application/xml");
  return [...book.getElementsByTagNameNS("*", "sheet")].filter((sheet) => !/hidden/iu.test(sheet.getAttribute("state") ?? "")).map((sheet) => sheet.getAttribute("name") ?? "");
}

/** A workbook's sheets, where the one asked for is among them: one hidden in it, renamed or deleted isn't given by its name. */
export async function sheetOfBook(bytes: Uint8Array, asked: string | null): Promise<string[]> {
  const sheets = await sheetsOf(bytes);
  if (asked !== null && !sheets.includes(asked)) throw new Said(t("published.noSheet", { name: asked }));
  return sheets;
}

type Cell = { t?: string; f?: string; v?: unknown; w?: string; z?: string };
type Book = { SheetNames: string[]; Sheets: Record<string, Record<string, Cell>>; Workbook?: { WBProps?: { date1904?: boolean } } };
/** The light view's words of a number in its format, where SheetJS's can't say them (its light-number-words.js). */
type NumberWords = { sayNumbers: (XLSX: Reader, cells: Cell[], formatOf: (cell: Cell) => string, date1904?: boolean, region?: { locale: string; date: string }) => void };
type Reader = {
  read: (bytes: Uint8Array, options: object) => Book;
  utils: { sheet_to_csv: (sheet: unknown, options: object) => string };
};
type Engine = Awaited<ReturnType<typeof openInEngine>>;

/** The workbook open in its editor's engine, out of sight, for what is asked of it. */
async function inEngine<T>(base: string, bytes: Uint8Array, name: string, language: string, asked: (engine: Engine) => Promise<T>): Promise<T> {
  const canvas = document.createElement("canvas");
  const room = Object.assign(document.createElement("div"), { className: "published-engine" });
  room.append(canvas);
  document.body.append(room);
  const nothing = () => undefined;
  try {
    // An engine takes bytes of its own page alone.
    return await asked(await openInEngine(base, "xlsx", canvas, name, new Uint8Array(bytes), { locale: language, theme: "light", author: "" },
      { save: nothing, dirty: nothing, typing: nothing, another: nothing, opened: nothing }));
  } finally {
    room.remove();
  }
}

/** The cells of a sheet with a formula its file keeps without its value, as a program that leaves values to be worked out saves it. */
const unworked = (sheet: Record<string, Cell> | undefined) => Object.entries(sheet ?? {}).filter(([at, cell]) => !at.startsWith("!") && Boolean(cell.f) && cell.t === "z");

/** A sheet's values as it shows them, a line each row: its hidden rows and columns left out, as the page and the PDF leave them.
 * A formula kept without its value is worked out by the editor's engine first, so the value shows as it does on the page. */
async function valuesOf(base: string, bytes: Uint8Array, sheet: string, between: string, name: string, language: string): Promise<Uint8Array> {
  const held = window as unknown as { XLSX?: Reader };
  if (!held.XLSX) {
    await new Promise<void>((resolve, reject) => {
      const script = Object.assign(document.createElement("script"), { src: vendor(base, "xlsx-0.20.3/xlsx.full.min.js"), onload: () => resolve(), onerror: () => reject(new Error("the sheet's reader didn't come")) });
      document.head.append(script);
    });
  }
  const options = { type: "array", cellNF: true, cellStyles: true };
  const book = held.XLSX!.read(bytes, options);
  const missing = unworked(book.Sheets[sheet]);
  if (missing.length > 0) {
    const { base64 } = (await inEngine(base, bytes, name, language, ({ control }) => control.execute("file.saveBytes", { format: "xlsx" }))) as { base64?: string };
    const worked = base64 ? held.XLSX!.read(Uint8Array.from(atob(base64), (letter) => letter.charCodeAt(0)), options).Sheets[sheet] : undefined;
    // The engine's value alone, shown in the cell's own number format as its file has it.
    for (const [at, cell] of missing) {
      const value = worked?.[at];
      if (value?.v === undefined || value.t === "z") continue;
      Object.assign(cell, { t: value.t, v: value.v });
      delete cell.w;
    }
  }
  // A number in a format SheetJS can't say it in ("₩#,##0", "dd.mm.yyyy") is written as the page shows it, not bare.
  const words = (await import(/* @vite-ignore */ new URL(`${base}light-number-words.js`, window.location.origin).href)) as NumberWords;
  const cells = Object.entries(book.Sheets[sheet] ?? {}).filter(([at]) => !at.startsWith("!")).map(([, cell]) => cell);
  // Of a workbook that has a locale of its own, every number as the page shows it, as the editor's download writes a
  // sheet's values and File › Import reads them there (menus/wordsRead.ts): the short date's own formats in the region's.
  const region = ownLocale() ? lightRegion() : undefined;
  const short: Record<string, string> = region ? { "m/d/yy": region.date, "m/d/yy h:mm": `${region.date} h:mm`, General: "" } : {};
  words.sayNumbers(held.XLSX!, cells, (cell) => short[cell.z ?? ""] ?? cell.z ?? "", book.Workbook?.WBProps?.date1904, region);
  // Each row on a line of its own, as the editor's download writes them, the last with no line break after it.
  return lastRowEnded(new TextEncoder().encode(held.XLSX!.utils.sheet_to_csv(book.Sheets[sheet], { FS: between, RS: "\r\n", blankrows: true, skipHidden: true })));
}

/** The workbook's pages, or one sheet's, as its editor prints them. */
async function pagesOf(base: string, bytes: Uint8Array, name: string, sheets: string[], sheet: string | null, language: string): Promise<Uint8Array> {
  return inEngine(base, bytes, name, language, async ({ control, pdf }) => {
    if (sheet === null || sheets.length < 2) return await pdf("all");
    const told = (await control.execute("document.inspect", {})) as { sheets?: { name: string }[] };
    await control.execute("sheet.activate", { sheet: (told.sheets ?? []).findIndex((one) => one.name === sheet) });
    return await pdf("active");
  });
}

/** The published workbook as an OpenDocument spreadsheet, and the line saying what that leaves out. */
async function openDocumentOf(bytes: Uint8Array): Promise<{ made: Uint8Array; left: string }> {
  const [{ odsOf }, { leftSaid }] = await Promise.all([import("./ods/odsOf"), import("./ods/odsSaid")]);
  const made = await odsOf(bytes);
  if (!made) throw new Said(t("ods.notMade"));
  return { made: made.bytes, left: leftSaid(made.left) };
}

/** Makes the file an address asks for and gives it to the reader; answers its name, and what the file leaves out of the workbook where it says so. */
export async function giveBook(base: string, bytes: Uint8Array, name: string, { output, sheet }: Asked, language: string): Promise<{ name: string; again: () => void; left: string }> {
  const sheets = await sheetOfBook(bytes, sheet);
  // Values are a sheet's alone: the first's, where the address names none.
  const one = sheet ?? sheets[0] ?? "";
  const ods = output === "ods" ? await openDocumentOf(bytes) : null;
  const made = output === "xlsx" ? bytes
    : ods ? ods.made
    : output === "pdf" ? await pagesOf(base, bytes, name, sheets, sheet, language)
    : await valuesOf(base, bytes, one, output === "tsv" ? "\t" : ",", name, language);
  const whole = output === "xlsx" || output === "ods" || (output === "pdf" && sheet === null);
  // Named as the editor's File › Download names them: "budget.xlsx - Sheet1.csv".
  const called = whole ? downloadedAs(name, output) : downloadedAs(name, output, one);
  const types: Record<string, string> = { csv: "text/csv", tsv: "text/tab-separated-values", pdf: "application/pdf", ods: "application/vnd.oasis.opendocument.spreadsheet" };
  const again = () => download(new Blob([made as BlobPart], { type: types[output] ?? "" }), called);
  again();
  return { name: called, again, left: ods?.left ?? "" };
}
