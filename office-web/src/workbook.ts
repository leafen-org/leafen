// A workbook as it is written in its file: each sheet's cells' looks — fills,
// lines, letters, places in the cell, the formatting of part of a cell, a
// table's own look — and its rows', columns' and merged cells' sizes. What
// a conditional format, a data bar, a picture or a chart adds isn't read.
import { entriesOf, partOf } from "./zip";

export type Edge = { width: number; style: string; colour: string };
export type Look = {
  fill?: string;
  css: Partial<CSSStyleDeclaration>;
  edges: { left?: Edge; right?: Edge; top?: Edge; bottom?: Edge };
  horizontal?: string;
  vertical?: string;
  wrap?: boolean;
  indent?: number;
  turned?: number;
};
export type Run = { text: string; css: Partial<CSSStyleDeclaration> };
type Table = { top: number; left: number; bottom: number; right: number; head: number; foot: number; style: string; stripes: boolean };
type Row = { look: number; sized: boolean; height?: number; hidden: boolean; cells: Map<number, { look: number; words: number }> };
export type Sheet = {
  lines: boolean;
  /** Rows' own look and their cells': the look's place in the book's list, and the words' place in its strings. */
  rows: Map<number, Row>;
  columns: { from: number; to: number; look: number; width?: number; hidden: boolean }[];
  tables: Table[];
  /** Cells joined in one: their first and last row and column. */
  merges: { top: number; left: number; bottom: number; right: number }[];
  /** The rows' heights, in points, and the columns' widths, in digits, the file gives none of their own. */
  usual: { height: number; width: number };
  /** How many rows and columns from A1 its cells reach, empty ones with a look of their own and joined ones too. */
  used: { rows: number; columns: number };
};

/**
 * How tall, in pixels, a row the file gives no height of its own is for letters of `points`: as tall as they
 * stand in their cells (their line 1.2 high and the 2px under it), as the light view makes it (light-sheet.js).
 */
export const grownHeight = (points: number) => Math.round(((points * 4) / 3) * 1.2 + 2);

const every = (root: Document | Element, name: string) => Array.from(root.getElementsByTagNameNS("*", name));
const first = (root: Document | Element | undefined, name: string) => root?.getElementsByTagNameNS("*", name)[0];
/** How long reading a sheet's cells holds the page at a time. */
const TURN_MS = 10;

const parse = (text: string | null) => new DOMParser().parseFromString(text || "<none/>", "application/xml");
const numberOf = (element: Element | undefined, name: string, otherwise = 0) => Number(element?.getAttribute(name) ?? otherwise);
const isOn = (element: Element | undefined) => Boolean(element) && !["0", "false", "none"].includes(element!.getAttribute("val") ?? "1");

/** A column's place by its letters, A being 0. */
const columnAt = (letters: string) => [...letters].reduce((sum, letter) => sum * 26 + letter.charCodeAt(0) - 64, 0) - 1;

// The colours Excel names by number: eight, said twice, then its old palette.
const eight = ["000000", "FFFFFF", "FF0000", "00FF00", "0000FF", "FFFF00", "FF00FF", "00FFFF"];
const palette = [...eight, ...eight,
  "800000", "008000", "000080", "808000", "800080", "008080", "C0C0C0", "808080", "9999FF", "993366", "FFFFCC", "CCFFFF", "660066", "FF8080", "0066CC", "CCCCFF",
  "000080", "FF00FF", "FFFF00", "00FFFF", "800080", "800000", "008080", "0000FF", "00CCFF", "CCFFFF", "CCFFCC", "FFFF99", "99CCFF", "FF99CC", "CC99FF", "FFCC99",
  "3366FF", "33CCCC", "99CC00", "FFCC00", "FF9900", "FF6600", "666699", "969696", "003366", "339966", "003300", "333300", "993300", "993366", "333399", "333333"];

/** A colour made lighter (a tint above 0) or darker (below), as Excel does: by its lightness. */
function tinted(hex: string, tint: number): string {
  if (!/^[0-9a-f]{6}$/iu.test(hex)) hex = "000000";
  if (!tint) return `#${hex}`;
  const of = [0, 2, 4].map((at) => parseInt(hex.slice(at, at + 2), 16) / 255);
  const [most, least] = [Math.max(...of), Math.min(...of)];
  const light = (most + least) / 2;
  const next = tint < 0 ? light * (1 + tint) : light * (1 - tint) + tint;
  const spread = most - least;
  const full = spread === 0 ? 0 : spread / (1 - Math.abs(2 * light - 1));
  const wide = full * (1 - Math.abs(2 * next - 1));
  const made = of.map((one) => (spread ? next + ((one - light) / spread) * wide : next));
  return `#${made.map((one) => Math.round(Math.min(1, Math.max(0, one)) * 255).toString(16).padStart(2, "0")).join("")}`;
}

const widths: Record<string, [number, string]> = {
  hair: [1, "dotted"], thin: [1, "solid"], dotted: [1, "dotted"], dashed: [1, "dashed"], dashDot: [1, "dashed"], dashDotDot: [1, "dashed"],
  medium: [2, "solid"], mediumDashed: [2, "dashed"], mediumDashDot: [2, "dashed"], mediumDashDotDot: [2, "dashed"], slantDashDot: [2, "dashed"], thick: [3, "solid"], double: [3, "double"],
};

export class Book {
  private readonly theme: string[];
  private readonly looks: Look[] = [];
  private readonly parts: (name: string) => Promise<string | null>;
  private sheets = new Map<string, Promise<Sheet | null>>();
  private readonly paths: Map<string, string>;
  /** The sheets a person sees, in order, each with its place among all of them. */
  readonly seen: { name: string; at: number }[];
  /** The place among all the sheets of the one the file opens at. */
  readonly active: number;
  private readonly runs: Map<number, Run[]>;

  private constructor(parts: Book["parts"], theme: string[], paths: Map<string, string>, seen: Book["seen"], active: number, styles: Document, strings: string | null) {
    this.parts = parts;
    this.theme = theme;
    this.paths = paths;
    this.seen = seen;
    this.active = active;
    const letters = every(styles, "font").filter((font) => font.parentElement?.localName === "fonts").map((font) => this.letters(font));
    const fills = every(styles, "fill").filter((fill) => fill.parentElement?.localName === "fills").map((fill) => this.fill(fill));
    const borders = every(styles, "border").filter((border) => border.parentElement?.localName === "borders").map((border) => this.edges(border));
    for (const xf of every(first(styles, "cellXfs") ?? styles.createElement("none"), "xf")) {
      const placed = first(xf, "alignment");
      this.looks.push({
        fill: fills[numberOf(xf, "fillId")],
        css: letters[numberOf(xf, "fontId")] ?? {},
        edges: borders[numberOf(xf, "borderId")] ?? {},
        horizontal: placed?.getAttribute("horizontal") ?? undefined,
        vertical: placed?.getAttribute("vertical") ?? undefined,
        wrap: ["1", "true"].includes(placed?.getAttribute("wrapText") ?? ""),
        indent: numberOf(placed, "indent"),
        turned: numberOf(placed, "textRotation"),
      });
    }
    this.runs = this.formattedStrings(strings);
  }

  static async of(bytes: Uint8Array): Promise<Book | null> {
    const entries = new Map(entriesOf(bytes)?.map((entry) => [entry.name, entry]));
    const parts = async (name: string) => {
      const entry = entries.get(name);
      return entry ? new TextDecoder().decode(await partOf(bytes, entry)) : null;
    };
    const workbook = parse(await parts("xl/workbook.xml"));
    const targets = new Map(every(parse(await parts("xl/_rels/workbook.xml.rels")), "Relationship").map((one) => [one.getAttribute("Id"), one.getAttribute("Target") ?? ""]));
    const path = (target: string) => (target.startsWith("/") ? target.slice(1) : `xl/${target}`);
    const paths = new Map(every(workbook, "sheet").map((sheet) =>
      [sheet.getAttribute("name") ?? "", path(targets.get(sheet.getAttributeNS("http://schemas.openxmlformats.org/officeDocument/2006/relationships", "id") ?? sheet.getAttribute("r:id")) ?? "")]));
    if (!paths.size) return null;
    const seen = every(workbook, "sheet").flatMap((sheet, at) => (["hidden", "veryHidden"].includes(sheet.getAttribute("state") ?? "") ? [] : [{ name: sheet.getAttribute("name") ?? "", at }]));
    const scheme = first(parse(await parts("xl/theme/theme1.xml")), "clrScheme");
    const named = scheme ? Array.from(scheme.children).map((one) => one.firstElementChild?.getAttribute("lastClr") ?? one.firstElementChild?.getAttribute("val") ?? "000000") : [];
    // A file counts the theme's colours light and dark the other way round.
    const [dark = "000000", light = "FFFFFF", dark2 = "44546A", light2 = "E7E6E6", ...rest] = named;
    const theme = [light, dark, light2, dark2, ...(rest.length ? rest : ["4472C4", "ED7D31", "A5A5A5", "FFC000", "5B9BD5", "70AD47", "0563C1", "954F72"])];
    const active = numberOf(first(workbook, "workbookView"), "activeTab");
    return new Book(parts, theme, paths, seen, active, parse(await parts("xl/styles.xml")), await parts("xl/sharedStrings.xml"));
  }

  private colour(element: Element | undefined): string | undefined {
    if (!element) return undefined;
    const tint = numberOf(element, "tint");
    const rgb = element.getAttribute("rgb");
    if (rgb) return tinted(rgb.slice(-6), tint);
    if (element.hasAttribute("theme")) return tinted(this.theme[numberOf(element, "theme")] ?? "000000", tint);
    const index = numberOf(element, "indexed", -1);
    return palette[index] ? tinted(palette[index], tint) : undefined;
  }

  private letters(font: Element): Partial<CSSStyleDeclaration> {
    const css: Partial<CSSStyleDeclaration> = {};
    const name = (first(font, "name") ?? first(font, "rFont"))?.getAttribute("val");
    const size = first(font, "sz")?.getAttribute("val");
    const colour = this.colour(first(font, "color"));
    const lines = [isOn(first(font, "u")) && "underline", isOn(first(font, "strike")) && "line-through"].filter(Boolean).join(" ");
    if (name) css.fontFamily = `"${name.replace(/["\\]/gu, "")}", Calibri, sans-serif`;
    if (size) css.fontSize = `${Number(size)}pt`;
    if (colour) css.color = colour;
    if (isOn(first(font, "b"))) css.fontWeight = "700";
    if (isOn(first(font, "i"))) css.fontStyle = "italic";
    if (lines) css.textDecoration = lines;
    const raised = first(font, "vertAlign")?.getAttribute("val");
    if (raised === "superscript" || raised === "subscript") css.verticalAlign = raised === "superscript" ? "super" : "sub";
    return css;
  }

  private fill(fill: Element): string | undefined {
    const pattern = first(fill, "patternFill");
    const kind = pattern?.getAttribute("patternType");
    if (kind === "solid") return this.colour(first(pattern, "fgColor"));
    if (kind && kind !== "none") return this.colour(first(pattern, "bgColor"));
    const stops = every(fill, "stop").map((stop) => `${this.colour(first(stop, "color")) ?? "transparent"} ${numberOf(stop, "position") * 100}%`);
    return stops.length ? `linear-gradient(${90 + numberOf(first(fill, "gradientFill"), "degree")}deg, ${stops.join(", ")})` : undefined;
  }

  private edges(border: Element): Look["edges"] {
    const edge = (...names: string[]) => {
      const side = names.map((name) => Array.from(border.children).find((one) => one.localName === name)).find(Boolean);
      const drawn = widths[side?.getAttribute("style") ?? ""];
      return drawn && { width: drawn[0], style: drawn[1], colour: this.colour(first(side, "color")) ?? tinted("000000", 0) };
    };
    return { left: edge("left", "start"), right: edge("right", "end"), top: edge("top"), bottom: edge("bottom") };
  }

  private formattedStrings(strings: string | null): Map<number, Run[]> {
    const runs = new Map<number, Run[]>();
    let at = -1;
    for (const [item] of (strings ?? "").matchAll(/<(?:\w+:)?si\b[^>]*?(?:\/>|>[\s\S]*?<\/(?:\w+:)?si>)/gu)) {
      at += 1;
      if (!/<(?:\w+:)?rPr[\s>]/u.test(item)) continue;
      const parsed = parse(item.replace(/^<(?:(\w+):)?si/u, (open, prefix: string) => `${open} xmlns${prefix ? `:${prefix}` : ""}="urn:strings"`));
      runs.set(at, every(parsed, "r").map((run) => ({ text: first(run, "t")?.textContent ?? "", css: first(run, "rPr") ? this.letters(first(run, "rPr")!) : {} })));
    }
    return runs;
  }

  sheet(name: string): Promise<Sheet | null> {
    if (!this.sheets.has(name)) this.sheets.set(name, this.read(this.paths.get(name)));
    return this.sheets.get(name)!;
  }

  private async read(path: string | undefined): Promise<Sheet | null> {
    const text = path ? await this.parts(path) : null;
    if (!path || !text) return null;
    const said = (tag: string, name: string) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
    const number = (tag: string, name: string) => (said(tag, name) === undefined ? undefined : Number(said(tag, name)));
    const hidden = (tag: string) => ["1", "true"].includes(said(tag, "hidden") ?? "");
    const usual = /<(?:\w+:)?sheetFormatPr\b[^>]*>/u.exec(text)?.[0] ?? "";
    const sheet: Sheet = {
      lines: !/<(?:\w+:)?sheetView\b[^>]*\bshowGridLines="(?:0|false)"/u.test(text), rows: new Map(), columns: [], tables: [], merges: [],
      usual: { height: number(usual, "defaultRowHeight") ?? 15, width: number(usual, "defaultColWidth") ?? 9.14 }, used: { rows: 0, columns: 0 },
    };
    for (const [tag] of text.matchAll(/<(?:\w+:)?col\s[^>]*>/gu)) {
      sheet.columns.push({ from: Number(said(tag, "min")) - 1, to: Number(said(tag, "max")) - 1, look: number(tag, "style") ?? 0, width: number(tag, "width"), hidden: hidden(tag) });
    }
    for (const [, from, top, to, bottom] of text.slice(text.lastIndexOf("</sheetData>") + 1).matchAll(/<(?:\w+:)?mergeCell\s[^>]*ref="([A-Z]+)(\d+):([A-Z]+)(\d+)"/gu)) {
      sheet.merges.push({ top: Number(top) - 1, left: columnAt(from), bottom: Number(bottom) - 1, right: columnAt(to) });
    }
    const reach = (row: number, column: number) => {
      sheet.used.rows = Math.max(sheet.used.rows, row + 1);
      sheet.used.columns = Math.max(sheet.used.columns, column + 1);
    };
    for (const { bottom, right } of sheet.merges) reach(bottom, right);
    let row: Row = { look: -1, sized: false, hidden: false, cells: new Map() };
    let rowAt = -1;
    let cellAt = -1;
    let read = 0;
    let since = performance.now();
    for (const [tag, what, words] of text.matchAll(/<(?:\w+:)?(row|c)(?:\s[^>]*)?>(?:<(?:\w+:)?v>(\d+)<)?/gu)) {
      // A large sheet's a few thousand at a time: read at once, a million cells held the page for most of a second.
      read += 1;
      if (read % 2_000 === 0 && performance.now() - since > TURN_MS) {
        await new Promise((next) => window.setTimeout(next));
        since = performance.now();
      }
      if (what === "row") {
        rowAt = said(tag, "r") ? Number(said(tag, "r")) - 1 : rowAt + 1;
        cellAt = -1;
        row = { look: said(tag, "customFormat") ? Number(said(tag, "s") ?? -1) : -1, sized: said(tag, "ht") !== undefined, height: number(tag, "ht"), hidden: hidden(tag), cells: new Map() };
        sheet.rows.set(rowAt, row);
        continue;
      }
      const ref = /^([A-Z]+)/u.exec(said(tag, "r") ?? "")?.[1];
      cellAt = ref ? columnAt(ref) : cellAt + 1;
      reach(rowAt, cellAt);
      const held = said(tag, "t") === "s" && words ? Number(words) : -1;
      const look = Number(said(tag, "s") ?? 0);
      if (look || this.runs.has(held)) row.cells.set(cellAt, { look, words: held });
    }
    const beside = `${path.slice(0, path.lastIndexOf("/"))}/_rels${path.slice(path.lastIndexOf("/"))}.rels`;
    for (const one of every(parse(await this.parts(beside)), "Relationship")) {
      if (!one.getAttribute("Type")?.endsWith("/table")) continue;
      const target = one.getAttribute("Target") ?? "";
      const table = first(parse(await this.parts(target.startsWith("/") ? target.slice(1) : target.replace(/^\.\.\//u, "xl/"))), "table");
      const bounds = /^([A-Z]+)(\d+):([A-Z]+)(\d+)$/u.exec(table?.getAttribute("ref") ?? "");
      const info = first(table, "tableStyleInfo");
      if (!table || !bounds || !info?.getAttribute("name")) continue;
      sheet.tables.push({
        top: Number(bounds[2]) - 1, left: columnAt(bounds[1]), bottom: Number(bounds[4]) - 1, right: columnAt(bounds[3]),
        head: numberOf(table, "headerRowCount", 1), foot: numberOf(table, "totalsRowCount"), style: info.getAttribute("name")!, stripes: ["1", "true"].includes(info.getAttribute("showRowStripes") ?? ""),
      });
    }
    return sheet;
  }

  /** A cell's look: its own, its row's or its column's. */
  look(sheet: Sheet, row: number, column: number): Look {
    const of = sheet.rows.get(row);
    const own = of?.cells.get(column)?.look ?? (of && of.look >= 0 ? of.look : sheet.columns.find(({ from, to }) => column >= from && column <= to)?.look ?? 0);
    return this.looks[own] ?? { css: {}, edges: {} };
  }

  /** Whether a look is the file's first, which a cell with no format of its own has. */
  plain(look: Look): boolean {
    return look === this.looks[0] || !this.looks.length;
  }

  words(sheet: Sheet, row: number, column: number): Run[] | undefined {
    return this.runs.get(sheet.rows.get(row)?.cells.get(column)?.words ?? -1);
  }

  /** What the table over a cell draws under the cell's own look: near Excel's styles, by the family and the colour their names say. */
  table(sheet: Sheet, row: number, column: number): Pick<Look, "fill" | "css" | "edges"> | null {
    const table = sheet.tables.find(({ top, left, bottom, right }) => row >= top && row <= bottom && column >= left && column <= right);
    const [, family, number] = /^TableStyle(Light|Medium|Dark)(\d+)$/u.exec(table?.style ?? "") ?? [];
    if (!table || !family) return null;
    const at = (Number(number) - 1) % 7;
    const base = at === 0 ? this.theme[1] : this.theme[at + 3];
    const line: Edge = { width: 1, style: "solid", colour: tinted(base, 0.4) };
    const under = row < table.top + table.head ? "head" : row > table.bottom - table.foot ? "foot" : (row - table.top - table.head) % 2 === 0 ? "odd" : "even";
    const edges: Look["edges"] = { top: row === table.top || under === "foot" ? line : undefined, bottom: row === table.bottom || under === "head" ? line : undefined };
    if (under === "head" && family !== "Light") return { fill: tinted(base, 0), css: { color: tinted(this.theme[0], 0), fontWeight: "700" }, edges };
    if (under !== "odd" && under !== "even") return { css: { fontWeight: "700" }, edges };
    const striped = table.stripes && under === "odd" ? tinted(base, family === "Dark" || (family === "Medium" && Number(number) > 7) ? 0.6 : 0.8) : undefined;
    return { fill: striped ?? (family === "Medium" && Number(number) > 7 && Number(number) < 15 ? tinted(base, 0.8) : undefined), css: {}, edges };
  }
}
