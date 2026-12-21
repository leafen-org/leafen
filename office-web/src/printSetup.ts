// A sheet's print settings as the spreadsheet engine keeps them with it
// (pageLayout.pageSetup), and what the Print settings screen
// (PrintSettings.tsx) reads of them and writes: lengths in inches there,
// centimetres here; a header and a footer of three parts each, in which the
// page number, the names and the date stand as Excel's own fields.

export type Setup = {
  orientation: string;
  paper: string;
  /** Left, right, top, bottom, and the header's and the footer's, in inches. */
  margins: number[];
  scale: number;
  /** How many pages wide and tall it is fitted to, 0 for as many as it takes; null for a scale of its own. */
  fit_to: [number, number] | null;
  gridlines: boolean;
  center_h: boolean;
  center_v: boolean;
  page_order: string;
  header: string;
  footer: string;
  title_rows: [number, number] | null;
  title_cols: [number, number] | null;
  /** The rows and columns, from 0, the person has a page start at. */
  row_breaks: number[];
  col_breaks: number[];
};

/** The sheets printed: the one shown, all of them, or the cells chosen. */
export type Printed = "active" | "all" | "range";

/** The papers offered, in the original's order, as the engine names them, with their sides in centimetres. */
export const papers: { paper: string; name: string; wide: number; tall: number }[] = [
  { paper: "Letter", name: "Letter", wide: 21.6, tall: 27.9 }, { paper: "Tabloid", name: "Tabloid", wide: 27.9, tall: 43.2 },
  { paper: "Legal", name: "Legal", wide: 21.6, tall: 35.6 }, { paper: "Statement", name: "Statement", wide: 14, tall: 21.6 },
  { paper: "Executive", name: "Executive", wide: 18.4, tall: 26.7 }, { paper: "A3", name: "A3", wide: 29.7, tall: 42 },
  { paper: "A4", name: "A4", wide: 21, tall: 29.7 }, { paper: "A5", name: "A5", wide: 14.8, tall: 21 },
  { paper: "B4 (ISO)", name: "B4", wide: 25, tall: 35.3 }, { paper: "B5 (ISO)", name: "B5", wide: 17.6, tall: 25 },
];

export type Scaling = "normal" | "width" | "height" | "page" | "custom";
export const scalingOf = ({ fit_to: fit, scale }: Setup): Scaling =>
  fit ? (fit[0] && fit[1] ? "page" : fit[1] ? "height" : "width") : Math.round(scale) === 100 ? "normal" : "custom";
/** What the engine is told for a way of scaling; a custom one keeps the scale the pages have. */
export const scaled = (way: Scaling, percent: number): object =>
  way === "width" ? { fitWidth: 1, fitHeight: 0 } : way === "height" ? { fitWidth: 0, fitHeight: 1 } : way === "page" ? { fitWidth: 1, fitHeight: 1 }
    : { fitToPage: false, scale: way === "normal" ? 100 : percent };

/** Whether the pages end where the person has them end: a sheet fitted to pages takes no heed of it. */
export const broken = ({ fit_to: fit, row_breaks: rows, col_breaks: columns }: Setup): boolean => !fit && rows.length + columns.length > 0;
/** What the engine is told for pages that end at `rows` and `columns`, printed at `scale` percent. */
export const breaking = ({ rows, columns, scale }: { rows: number[]; columns: number[]; scale: number }): object =>
  ({ rowBreaks: rows.map((at) => at + 1), colBreaks: columns.map((at) => at + 1), fitToPage: false, scale });
export const unbroken = { rowBreaks: [], colBreaks: [] };

/** Excel's own three sets of margins, in inches: left, right, top, bottom. */
const sets = { normal: [0.7, 0.7, 0.75, 0.75], narrow: [0.25, 0.25, 0.75, 0.75], wide: [1, 1, 1, 1] };
export type Margins = keyof typeof sets | "custom";
export const marginsOf = ({ margins }: Setup): Margins =>
  (Object.keys(sets) as (keyof typeof sets)[]).find((name) => sets[name].every((inches, at) => Math.abs(inches - margins[at]) < 0.005)) ?? "custom";
export const sideNames = ["left", "right", "top", "bottom"] as const;
export type Side = (typeof sideNames)[number];
export const marginSet = (name: keyof typeof sets): object => ({ margins: Object.fromEntries(sideNames.map((side, at) => [side, sets[name][at]])) });

const perInch = 2.54;
export const centimetres = (inches: number): string => `${Math.round(inches * perInch * 1000) / 1000}cm`;
/** A length as it is written, "2.54cm" or a number alone, in inches; null for none. */
export function inchesOf(written: string): number | null {
  const number = Number(/^\s*(\d*[.,]?\d+)\s*(?:cm)?\s*$/iu.exec(written)?.[1].replace(",", ".") ?? NaN);
  return Number.isFinite(number) && number <= 50 ? number / perInch : null;
}

/** A header's or a footer's three parts, as Excel writes them: "&L…&C…&R…", the middle where none is named. */
export function partsOf(written: string): [string, string, string] {
  const parts: [string, string, string] = ["", "", ""];
  let at = 1;
  for (let here = 0; here < written.length; here += 1) {
    const next = written[here] === "&" ? written[here + 1] : undefined;
    if (next && "LCR".includes(next)) at = "LCR".indexOf(next);
    else parts[at] += next === undefined ? written[here] : `&${next}`;
    if (next !== undefined) here += 1;
  }
  return parts;
}
export const joined = (parts: readonly string[]): string => parts.map((part, at) => (part ? `&${"LCR"[at]}${part}` : "")).join("");

/** What the screen's checks put there: where each stands, and Excel's field for it. */
export const fields = {
  page: { in: "footer", part: 2, code: "&P" }, title: { in: "header", part: 0, code: "&F" }, sheet: { in: "header", part: 2, code: "&A" },
  date: { in: "footer", part: 0, code: "&D" }, time: { in: "footer", part: 0, code: "&T" },
} as const;
export type Field = keyof typeof fields;
export const hasField = (setup: Setup, field: Field): boolean => setup[fields[field].in].includes(fields[field].code);
/** The header or the footer with a field put in its part, after what is there, or taken out wherever it is. */
export function withField(setup: Setup, field: Field, on: boolean): object {
  const { in: where, part, code } = fields[field];
  const parts = partsOf(setup[where]);
  if (on) parts[part] = [parts[part].trim(), code].filter(Boolean).join(" ");
  else parts.forEach((words, at) => (parts[at] = words.split(code).map((piece) => piece.trim()).filter(Boolean).join(" ")));
  return { [where]: joined(parts) };
}

/**
 * A header or a footer with the date and the time of now written in it, as the person's computer says them; the
 * engine writes its own, which are another time zone's. The file keeps the fields.
 */
export const dated = (words: string, now = new Date()): string => words.replace(/&(.)/gu, (whole, code: string) =>
  code === "D" ? now.toLocaleDateString(document.documentElement.lang) : code === "T" ? now.toLocaleTimeString(document.documentElement.lang, { timeStyle: "short" }) : whole);

const named: [string, string][] = [["&P", "&[Page]"], ["&N", "&[Pages]"], ["&D", "&[Date]"], ["&T", "&[Time]"], ["&F", "&[File]"], ["&A", "&[Tab]"]];
/** A part as the person reads and writes it: its fields by Excel's names for them, "&&" the one it stands for. */
export const written = (part: string): string => part.replace(/&(.)/gu, (whole, code: string) => (code === "&" ? "&" : named.find(([field]) => field === whole)?.[1] ?? whole));
export const asFields = (text: string): string =>
  text.split(/(&\[(?:Page|Pages|Date|Time|File|Tab)\])/u).map((piece) => named.find(([, name]) => name === piece)?.[0] ?? piece.replace(/&/gu, "&&")).join("");

/** The rows and the columns that stay in view, [rows, columns] as a sheet says them, "1:2" and "A:A" as the engine takes the titles of each page; null for none. */
export function frozenOf(freeze: unknown): { rows: string | null; columns: string | null } {
  const [rows = 0, columns = 0] = Array.isArray(freeze) ? (freeze as number[]) : [];
  const lettersOf = (column: number): string => (column < 1 ? "" : lettersOf(Math.floor((column - 1) / 26)) + String.fromCharCode(65 + ((column - 1) % 26)));
  return { rows: rows > 0 ? `1:${rows}` : null, columns: columns > 0 ? `A:${lettersOf(columns)}` : null };
}
