// The looks of a workbook's cells as an OpenDocument file's automatic styles:
// a cell style for each cell format used — its font, fill, borders,
// alignment and data style —, a text style for each run's font, column and
// row styles by their sizes. Each is written once, named by its order.
import { dataStyleOf, type Kind } from "./odsNumbers";
import { escaped } from "./odsText";
import type { Alignment, Edges, Font, Look, Side } from "./xlsxLooks";

const hex = (rgb: number) => `#${rgb.toString(16).padStart(6, "0")}`;
const points = (value: number) => `${Math.round(value * 100) / 100}pt`;
const family = (name: string) => (/[\s,'"]/u.test(name) ? `'${name.replace(/'/gu, "")}'` : name);

/** A font as text properties: the same for Latin, Asian and complex scripts, as one font name covers all of them in a workbook. */
export function fontProperties(font: Font, base?: Font): string {
  const attributes: string[] = [];
  const both = (name: string, value: string) => attributes.push(`fo:${name}="${value}"`, `style:${name}-asian="${value}"`, `style:${name}-complex="${value}"`);
  if (font.name && font.name !== base?.name) {
    const named = escaped(family(font.name));
    attributes.push(`fo:font-family="${named}"`, `style:font-family-asian="${named}"`, `style:font-family-complex="${named}"`);
  }
  if (font.size && font.size !== base?.size) both("font-size", points(font.size));
  if (font.bold !== undefined && font.bold !== Boolean(base?.bold)) both("font-weight", font.bold ? "bold" : "normal");
  if (font.italic !== undefined && font.italic !== Boolean(base?.italic)) both("font-style", font.italic ? "italic" : "normal");
  if (font.underline) attributes.push(`style:text-underline-style="solid"`, `style:text-underline-type="${font.underline}"`, `style:text-underline-width="auto"`, `style:text-underline-color="font-color"`);
  if (font.strike) attributes.push(`style:text-line-through-style="solid"`, `style:text-line-through-type="single"`);
  if (font.colour !== undefined && font.colour !== null && font.colour !== base?.colour) attributes.push(`fo:color="${hex(font.colour)}"`);
  if (font.script) attributes.push(`style:text-position="${font.script} 58%"`);
  return attributes.length ? `<style:text-properties ${attributes.join(" ")}/>` : "";
}

/** A border's side, as fo:border writes it; the program's widths and dashes as LibreOffice reads them, a double line with its three widths. */
function sideOf(side: Side | undefined): { line: string; widths?: string } {
  if (!side) return { line: "none" };
  const colour = hex(side.colour ?? 0);
  const ways: Record<string, string> = {
    hair: "0.06pt solid", thin: "0.74pt solid", medium: "1.76pt solid", thick: "2.49pt solid", double: "1.76pt double", dotted: "0.74pt dotted",
    dashed: "0.74pt dashed", dashDot: "0.74pt dash-dot", dashDotDot: "0.74pt dash-dot-dot", mediumDashed: "1.76pt dashed", mediumDashDot: "1.76pt dash-dot",
    mediumDashDotDot: "1.76pt dash-dot-dot", slantDashDot: "1.76pt fine-dashed",
  };
  return { line: `${ways[side.style] ?? ways.thin} ${colour}`, widths: side.style === "double" ? "0.51pt 0.74pt 0.51pt" : undefined };
}

/** A cell's borders, fill and alignment as table cell properties, and its alignment's paragraph properties. */
function cellProperties(fill: number | null, edges: Edges, align: Alignment): string {
  const cell: string[] = [];
  if (fill !== null) cell.push(`fo:background-color="${hex(fill)}"`);
  const sides = [edges.left, edges.right, edges.top, edges.bottom];
  if (sides.some(Boolean)) {
    const [left, right, top, bottom] = sides.map(sideOf);
    if ([right, top, bottom].every((one) => one.line === left.line)) {
      cell.push(`fo:border="${left.line}"`);
      if (left.widths) cell.push(`style:border-line-width="${left.widths}"`);
    } else {
      for (const [name, side] of [["left", left], ["right", right], ["top", top], ["bottom", bottom]] as const) {
        cell.push(`fo:border-${name}="${side.line}"`);
        if (side.widths) cell.push(`style:border-line-width-${name}="${side.widths}"`);
      }
    }
  }
  if (edges.diagonal && edges.down) cell.push(`style:diagonal-tl-br="${sideOf(edges.diagonal).line}"`);
  if (edges.diagonal && edges.up) cell.push(`style:diagonal-bl-tr="${sideOf(edges.diagonal).line}"`);
  // Turned words the program sets by their turn where nothing else is said: up from the start, down to the end, as LibreOffice reads them.
  const turned = align.rotation ? (align.rotation <= 90 ? "left" : "right") : null;
  const horizontal = align.horizontal && align.horizontal !== "general" ? align.horizontal : turned;
  if (horizontal) cell.push(`style:text-align-source="fix"`);
  if (horizontal === "fill") cell.push(`style:repeat-content="true"`);
  if (align.wrap) cell.push(`fo:wrap-option="wrap"`);
  if (align.shrink) cell.push(`style:shrink-to-fit="true"`);
  if (align.rotation === 255) cell.push(`style:direction="ttb"`);
  else if (align.rotation) cell.push(`style:rotation-angle="${align.rotation <= 90 ? align.rotation : 360 - (align.rotation - 90)}"`);
  const vertical: Record<string, string> = { top: "top", center: "middle", bottom: "bottom", justify: "justify", distributed: "justify" };
  if (align.vertical && vertical[align.vertical]) cell.push(`style:vertical-align="${vertical[align.vertical]}"`);
  if ((align.vertical === "justify" || align.vertical === "distributed") && !align.wrap) cell.push(`fo:wrap-option="wrap"`);
  const paragraph: string[] = [];
  const along: Record<string, string> = { left: "start", center: "center", centerContinuous: "center", right: "end", fill: "start", justify: "justify", distributed: "justify" };
  if (horizontal && along[horizontal]) paragraph.push(`fo:text-align="${along[horizontal]}"`);
  if (horizontal === "distributed") paragraph.push(`css3t:text-justify="distribute"`);
  // An indent is three of the font's characters a step, about 7.5 points in the usual font.
  if (align.indent) paragraph.push(`fo:margin-left="${points(align.indent * 7.5)}"`);
  return (cell.length ? `<style:table-cell-properties ${cell.join(" ")}/>` : "") + (paragraph.length ? `<style:paragraph-properties ${paragraph.join(" ")}/>` : "");
}

export type Styles = {
  /** The cell style a cell format is written as, and the kind of value its data style shows; Default where it differs in nothing. */
  cell: (look: number) => { name: string; kind: Kind | null };
  /** The text style of a run in a cell's font. */
  text: (font: Font, cell: Font) => string | undefined;
  column: (width: number) => string;
  row: (height: number, custom: boolean) => string;
  table: (hidden: boolean, tab: number | null) => string;
  /** The automatic styles, written. */
  written: () => string;
};

/** The styles of one OpenDocument file made of a workbook whose cell formats are `looks`, its usual font `base`. */
export function stylesFor(looks: Look[], base: Font): Styles {
  const written: string[] = [];
  const named = new Map<string, string>();
  const counts = new Map<string, number>();
  const once = (key: string, prefix: string, make: (name: string) => string): string => {
    const known = named.get(key);
    if (known) return known;
    const count = (counts.get(prefix) ?? 0) + 1;
    counts.set(prefix, count);
    const name = `${prefix}${count}`;
    named.set(key, name);
    written.push(make(name));
    return name;
  };
  const data = new Map<string, { name: string; kind: Kind } | null>();
  const dataStyle = (code: string) => {
    if (!data.has(code)) {
      const name = `N${data.size + 1}`;
      const made = dataStyleOf(code, name);
      if (made) written.push(made.xml);
      data.set(code, made ? { name, kind: made.kind } : null);
    }
    return data.get(code) ?? null;
  };
  const cells = new Map<number, { name: string; kind: Kind | null }>();
  return {
    cell: (at) => {
      const known = cells.get(at);
      if (known) return known;
      const look = looks[at] ?? looks[0];
      const number = dataStyle(look.format);
      const inside = cellProperties(look.fill, look.edges, look.align) + fontProperties(look.font, base);
      const made = !inside && !number ? { name: "Default", kind: null }
        : { name: once(`ce|${number?.name ?? ""}|${inside}`, "ce", (name) => `<style:style style:name="${name}" style:family="table-cell" style:parent-style-name="Default"${
          number ? ` style:data-style-name="${number.name}"` : ""}>${inside}</style:style>`), kind: number?.kind ?? null };
      cells.set(at, made);
      return made;
    },
    text: (font, cell) => {
      const inside = fontProperties({ ...cell, ...Object.fromEntries(Object.entries(font).filter(([, value]) => value !== undefined)) }, cell);
      return inside ? once(`T|${inside}`, "T", (name) => `<style:style style:name="${name}" style:family="text">${inside}</style:style>`) : undefined;
    },
    column: (width) => once(`co|${width}`, "co", (name) => `<style:style style:name="${name}" style:family="table-column"><style:table-column-properties fo:break-before="auto" style:column-width="${points(width)}"/></style:style>`),
    row: (height, custom) => once(`ro|${height}|${custom}`, "ro", (name) =>
      `<style:style style:name="${name}" style:family="table-row"><style:table-row-properties style:row-height="${points(height)}" fo:break-before="auto" style:use-optimal-row-height="${!custom}"/></style:style>`),
    table: (hidden, tab) => once(`ta|${hidden}|${tab}`, "ta", (name) => `<style:style style:name="${name}" style:family="table" style:master-page-name="Default"><style:table-properties table:display="${
      !hidden}" style:writing-mode="lr-tb"${tab === null ? "" : ` tableooo:tab-color="${hex(tab)}"`}/></style:style>`),
    written: () => written.join(""),
  };
}
