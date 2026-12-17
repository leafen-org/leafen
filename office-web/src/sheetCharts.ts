// The charts of a workbook as Insert › Chart › From spreadsheet offers them:
// each chart its sheets draw, in their order, with its kind, its title and the
// values its series take from the cells — read from the cells themselves,
// which the file keeps as they last came to, and from the copy the chart keeps
// of them only where the cells say nothing.
import { cellValues } from "./cellValues";
import { entriesOf, partOf } from "./zip";

export type ChartKind = "column" | "columnStacked" | "bar" | "barStacked" | "line" | "area" | "pie" | "doughnut" | "scatter";
export type SheetChart = {
  title: string; kind: ChartKind; categories: string[]; series: { name: string; values: (number | null)[] }[];
  /** The workbook's theme's accents, which its charts draw their series in, RRGGBB. */
  colours: string[];
};
/** Office's own theme's accents, for a workbook that has no theme. */
const officeAccents = ["4472C4", "ED7D31", "A5A5A5", "FFC000", "5B9BD5", "70AD47"]; // check-colors: data

const plain = (xml: string) =>
  xml.replace(/<[^>]*>/gu, "").replace(/&lt;/gu, "<").replace(/&gt;/gu, ">").replace(/&quot;/gu, '"').replace(/&apos;/gu, "'").replace(/&#(\d+);/gu, (_, code: string) => String.fromCodePoint(Number(code))).replace(/&amp;/gu, "&");
const said = (tag: string, name: string) => new RegExp(`\\s(?:\\w+:)?${name}="([^"]*)"`, "u").exec(tag)?.[1];
const inner = (xml: string, tag: string) => new RegExp(`<(?:\\w+:)?${tag}\\b[^>]*?(?:/>|>([\\s\\S]*?)</(?:\\w+:)?${tag}>)`, "u").exec(xml)?.[1] ?? "";
const every = (xml: string, tag: string) => [...xml.matchAll(new RegExp(`<(?:\\w+:)?${tag}\\b[^>]*?(?:/>|>([\\s\\S]*?)</(?:\\w+:)?${tag}>)`, "gu"))].map(([, body]) => body ?? "");
const columnAt = (letters: string) => [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1;
/** Where a part's relationship points, from the folder the part is in. */
const resolved = (from: string, target: string) => {
  if (target.startsWith("/")) return target.slice(1);
  const path = from.split("/").slice(0, -1);
  for (const step of target.split("/")) step === ".." ? path.pop() : step !== "." && path.push(step);
  return path.join("/");
};
const relsOf = (part: string) => part.replace(/([^/]+)$/u, "_rels/$1.rels");

/** The words or numbers a reference's cells hold, in reading order: 'Sheet 1'!$A$2:$A$5. */
function cellsOf(reference: string, sheets: Map<string, Map<string, string>>): string[] | null {
  const match = /^(?:'((?:[^']|'')+)'|([^!]+))!\$?([A-Z]+)\$?(\d+)(?::\$?([A-Z]+)\$?(\d+))?$/u.exec(reference.trim());
  const cells = match && sheets.get((match[1] ?? match[2]).replace(/''/gu, "'"));
  if (!match || !cells) return null;
  const [top, left] = [Number(match[4]) - 1, columnAt(match[3])];
  const [bottom, right] = match[5] ? [Number(match[6]) - 1, columnAt(match[5])] : [top, left];
  const found: string[] = [];
  for (let row = top; row <= bottom; row += 1) for (let column = left; column <= right; column += 1) found.push(cells.get(`${row},${column}`) ?? "");
  return found;
}

/** What a series' part (tx, cat, val) says: from its cells, else from the copy the chart keeps. */
function valuesOf(xml: string, sheets: Map<string, Map<string, string>>): string[] {
  const reference = plain(inner(xml, "f"));
  const fromCells = reference ? cellsOf(reference, sheets) : null;
  if (fromCells && fromCells.some(Boolean)) return fromCells;
  const points = every(xml, "pt").length ? [...xml.matchAll(/<(?:\w+:)?pt\b[^>]*idx="(\d+)"[^>]*>([\s\S]*?)<\/(?:\w+:)?pt>/gu)] : [];
  const kept: string[] = [];
  for (const [, at, body] of points) kept[Number(at)] = plain(inner(body, "v"));
  const single = /<(?:\w+:)?v>([\s\S]*?)<\/(?:\w+:)?v>/u.exec(xml);
  return kept.length ? Array.from(kept, (one) => one ?? "") : single && !points.length ? [plain(single[1])] : [];
}
const number = (words: string) => (words.trim() === "" || Number.isNaN(Number(words)) ? null : Number(words));

const kinds: [tag: string, kind: (plot: string) => ChartKind][] = [
  ["barChart", (plot) => kindOfBars(plot)], ["bar3DChart", (plot) => kindOfBars(plot)], ["lineChart", () => "line"], ["line3DChart", () => "line"],
  ["areaChart", () => "area"], ["area3DChart", () => "area"], ["pieChart", () => "pie"], ["pie3DChart", () => "pie"], ["ofPieChart", () => "pie"],
  ["doughnutChart", () => "doughnut"], ["scatterChart", () => "scatter"],
];
function kindOfBars(plot: string): ChartKind {
  const across = said(/<(?:\w+:)?barDir\b[^>]*>/u.exec(plot)?.[0] ?? "", "val") === "bar";
  const stacked = /stacked/iu.test(said(/<(?:\w+:)?grouping\b[^>]*>/u.exec(plot)?.[0] ?? "", "val") ?? "");
  return across ? (stacked ? "barStacked" : "bar") : stacked ? "columnStacked" : "column";
}

/** One chart part, as the menus put it in a document. */
function chartOf(xml: string, sheets: Map<string, Map<string, string>>, colours: string[]): SheetChart | null {
  const plotArea = inner(xml, "plotArea");
  const found = kinds.map(([tag, kind]) => [inner(plotArea, tag), kind] as const).find(([plot]) => plot);
  if (!found) return null;
  const [plot, kindOf] = found;
  const series = every(plot, "ser").map((one) => {
    const name = valuesOf(inner(one, "tx"), sheets).join(" ");
    const values = valuesOf(inner(one, "val") || inner(one, "yVal"), sheets).map(number);
    return { name, values, categories: valuesOf(inner(one, "cat") || inner(one, "xVal"), sheets) };
  });
  if (!series.length) return null;
  const longest = Math.max(...series.map(({ values }) => values.length));
  const categories = series[0].categories.length ? series[0].categories : Array.from({ length: longest }, (_, at) => String(at + 1));
  const title = inner(xml, "title");
  const written = title ? (plain(every(title, "t").join("")) || valuesOf(inner(title, "tx"), sheets).join(" ")) : "";
  const deleted = said(/<(?:\w+:)?autoTitleDeleted\b[^>]*>/u.exec(xml)?.[0] ?? "", "val") === "1";
  // A chart with no title of its own is called by its series, as the original's are.
  const named = written || (deleted ? "" : series.map(({ name }) => name).filter(Boolean).join(", "));
  return { title: named, kind: kindOf(plot), categories, series: series.map(({ name, values }, at) => ({ name: name || `Series ${at + 1}`, values })), colours };
}

/** The workbook's charts, sheet by sheet and in the order each sheet's drawing has them. */
export async function chartsOf(bytes: Uint8Array): Promise<SheetChart[]> {
  const entries = new Map((entriesOf(bytes) ?? []).map((entry) => [entry.name, entry]));
  const part = async (path: string) => {
    const entry = entries.get(path);
    return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : "";
  };
  const targets = async (path: string) =>
    new Map([...(await part(relsOf(path))).matchAll(/<(?:\w+:)?Relationship\s[^>]*>/gu)].map(([tag]) => [said(tag, "Id"), resolved(path, said(tag, "Target") ?? "")]));
  const sheets = await cellValues(bytes);
  const theme = await part("xl/theme/theme1.xml");
  const accents = [1, 2, 3, 4, 5, 6].map((n) => /val="([0-9A-Fa-f]{6})"/u.exec(inner(theme, `accent${n}`))?.[1]);
  const colours = accents.every(Boolean) ? (accents as string[]) : officeAccents;
  const book = await targets("xl/workbook.xml");
  const charts: SheetChart[] = [];
  for (const [tag] of (await part("xl/workbook.xml")).matchAll(/<(?:\w+:)?sheet\s[^>]*>/gu)) {
    const sheet = book.get(/\s(?:\w+:)?id="([^"]*)"/u.exec(tag)?.[1]);
    if (!sheet) continue;
    const ofSheet = await targets(sheet);
    const drawingId = /<(?:\w+:)?drawing\s[^>]*?(?:\w+:)?id="([^"]*)"/u.exec(await part(sheet))?.[1];
    const drawing = ofSheet.get(drawingId);
    if (!drawing) continue;
    const ofDrawing = await targets(drawing);
    for (const [, id] of (await part(drawing)).matchAll(/<(?:\w+:)?chart\s[^>]*?(?:\w+:)?id="([^"]*)"/gu)) {
      const chart = ofDrawing.get(id);
      const read = chart ? chartOf(await part(chart), sheets, colours) : null;
      if (read) charts.push(read);
    }
  }
  return charts;
}
