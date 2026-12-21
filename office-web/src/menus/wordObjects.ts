// Format's lines for what is picked in a Word file — a table, a picture, a shape — as Google Docs' (word.ts).
import { aside, together, type Call } from "../engineCalls";
import { columnTypeLine } from "./smartChips";
import { quietly, runs, type Do, type Doing, type Line } from "./types";
import { t, type MessageKey } from "../i18n";

/** A list's choices, each a value and its words. */
export const choices = (pairs: [string, MessageKey][]) => pairs.map(([value, label]) => ({ value, label: t(label) }));
/** Format › Borders and lines of a picture or a shape: its outline's colour, weight and dashes, as the original's. */
export const borderLines: Line[] = [
  { label: "tool.stroke", sub: [{ label: "tool.stroke", colour: { none: "colour.transparent", noneLast: true, pick: (colour) => (doing) => doing.run("shape.outline", { color: colour ?? null }) } }] },
  { label: "tool.weight", sub: [1, 2, 3, 4, 8, 12, 16, 24].map((width): Line => ({ label: "tool.weight", text: `${width}pt`, do: (doing) => doing.run("shape.outline", { width }) })) },
  { label: "tool.dash", sub: (["solid", "dash", "sysDot", "dashDot"] as const).map((dash): Line => ({ label: `dash.${dash}` as MessageKey, do: (doing) => doing.run("shape.outline", { dash }) })) },
];
/** Format › Image, on a picture picked: its options, its alt text, another picture in its place, the picture as it came, cropping. */
export const imageLines: Line[] = [
  {
    label: "image.options",
    do: (doing) => doing.ask({
      title: "image.options",
      fields: [
        { name: "width", label: "ask.width", kind: "number", optional: true, least: 1, most: 2000 },
        { name: "height", label: "ask.height", kind: "number", optional: true, least: 1, most: 2000 },
        { name: "wrap", label: "ask.wrap", kind: "choice", value: "inline", choices: choices([["inline", "wrap.inline"], ["square", "wrap.square"], ["topAndBottom", "wrap.topAndBottom"], ["behindText", "wrap.behind"], ["inFrontOfText", "wrap.front"]]) },
      ],
      press: "ask.apply",
      then: async ({ width, height, wrap }) => {
        if (width || height) await doing.run("picture.size", { ...(width ? { width: Number(width) } : {}), ...(height ? { height: Number(height) } : {}), lockAspect: !(width && height) });
        await doing.run("arrange.wrap", { wrap });
      },
    }),
  },
  {
    label: "image.altText",
    do: (doing) => doing.ask({ title: "image.altText", fields: [{ name: "text", label: "ask.altText", kind: "lines" }], press: "ask.apply", then: ({ text }) => doing.run("picture.altText", { text }) }),
  },
  { label: "image.replace", do: (doing) => doing.picture(({ base64 }) => doing.run("picture.change", { data: base64 })) },
  runs("image.reset", "picture.reset"),
  {
    label: "image.crop",
    do: (doing) => doing.ask({
      title: "image.crop",
      fields: (["Left", "Top", "Right", "Bottom"] as const).map((side) => ({ name: side.toLowerCase(), label: `ask.crop${side}` as MessageKey, kind: "number" as const, value: "0", least: 0, most: 95 })),
      press: "ask.apply",
      then: (sides) => doing.run("picture.crop", Object.fromEntries(Object.entries(sides).map(([side, percent]) => [side, Number(percent) / 100]))),
    }),
  },
];
type Spot = { story: string; path: number[]; off: number };
type Cell = { cell?: { span?: number; vmerge?: string }; row?: { header?: boolean } };
/** The table the caret is in, by its path, and the caret's row and column in it. */
async function caretTable(doing: Doing): Promise<{ focus: Spot; table: number[]; row: number; column: number } | null> {
  const { focus } = ((await doing.run("document.selection")) ?? {}) as { focus?: Spot };
  if (!focus || focus.path.length < 4) return null;
  return { focus, table: focus.path.slice(0, -3), row: focus.path[focus.path.length - 3], column: focus.path[focus.path.length - 2] };
}
/** What puts the caret in a cell. */
const inCell = ({ story }: Spot, path: number[]): Call => ["caret.set", { pos: { story, path: [...path, 0], off: 0 } }];
const engineOf = (doing: Doing) => ({ execute: quietly(doing) });
/** How many rows are read in a frame, two commands each. */
const atOnce = 12;
/** How many rows there are from one on, one after another, whose cell in a column is `wanted`, read with the caret left where it is. */
async function cellsDown(doing: Doing, at: { focus: Spot; table: number[] }, from: number, column: number, wanted: (cell: Cell) => boolean): Promise<number> {
  for (let row = from; ; row += atOnce) {
    const read = await aside(engineOf(doing), Array.from({ length: atOnce }, (_, n): Call[] => [inCell(at.focus, [...at.table, row + n, column]), ["table.properties", {}]]));
    // A row the table hasn't leaves the caret where it was: what is said then is of another cell.
    const end = read.findIndex(([there, said]) => there === null || !said || !wanted(said as Cell));
    if (end >= 0 || !read.length) return row - from + Math.max(0, end);
  }
}
/** Insert header row, as the original's: a row put in above the first, kept as the table's heading on each page. */
const headerRow: Do = async (doing) => {
  const at = await caretTable(doing);
  if (at) await together({ execute: doing.run }, [inCell(at.focus, [...at.table, 0, 0]), ["table.insertRowAbove"], ["table.properties", { headerRow: true }]]);
};
/** Unpin header rows: the rows kept as the table's heading, from its first, no longer. */
const unpin: Do = async (doing) => {
  const at = await caretTable(doing);
  if (!at) return;
  const rows = await cellsDown(doing, at, 0, 0, ({ row }) => Boolean(row?.header));
  await aside(engineOf(doing), Array.from({ length: rows }, (_, row): Call[] => [inCell(at.focus, [...at.table, row, 0]), ["table.properties", { headerRow: false }]]));
  await doing.run("document.selection");
};
/** Unmerge cells: the cell the caret is in split back into the cells it was merged from, across and down. */
const unmerge: Do = async (doing) => {
  const at = await caretTable(doing);
  if (!at) return;
  const { cell } = ((await doing.run("table.properties", {})) ?? {}) as Cell;
  const below = cell?.vmerge === "restart" ? await cellsDown(doing, at, at.row + 1, at.column, (one) => one.cell?.vmerge === "continue") : 0;
  await doing.run("table.split", { columns: Math.max(1, cell?.span ?? 1), rows: below + 1 });
};
/** Format › Table's lines the right-click menu has too (context/lines.ts). */
export const splitLine: Line = {
  label: "table.split",
  do: (doing) => doing.ask({
    title: "table.split",
    fields: [{ name: "columns", label: "ask.columns", kind: "number", value: "2", least: 1, most: 63 }, { name: "rows", label: "ask.rows", kind: "number", value: "1", least: 1, most: 100 }],
    press: "ask.apply",
    then: ({ columns, rows }) => doing.run("table.split", { columns: Number(columns), rows: Number(rows) }),
  }),
};
export const pinLine: Line = runs("table.pinHeader", "table.repeatHeader");
export const sortUp: Line = runs("table.sortAscending", "table.sort", { descending: false });
export const sortDown: Line = runs("table.sortDescending", "table.sort", { descending: true });
export const propertiesLine: Line = {
  label: "table.properties",
  do: (doing) => doing.ask({
    title: "table.properties",
    fields: [
      { name: "align", label: "ask.tableAlign", kind: "choice", value: "left", choices: choices([["left", "format.left"], ["center", "format.center"], ["right", "format.right"]]) },
      { name: "widthPct", label: "ask.widthPercent", kind: "number", optional: true, least: 10, most: 100 },
    ],
    press: "ask.apply",
    then: ({ align, widthPct }) => doing.run("table.properties", { align, ...(widthPct ? { widthPct: Number(widthPct) } : {}) }),
  }),
};
/** Format › Table, as the original's, in its order. */
export const tableLines: Line[] = [
  { label: "table.headerRow", do: headerRow },
  "line",
  runs("table.rowAbove", "table.insertRowAbove"), runs("table.rowBelow", "table.insertRowBelow"),
  runs("table.columnLeft", "table.insertColumnLeft"), runs("table.columnRight", "table.insertColumnRight"),
  "line",
  runs("table.deleteRow", "table.deleteRow"), runs("table.deleteColumn", "table.deleteColumn"), runs("table.delete", "table.deleteTable"),
  "line",
  pinLine,
  { label: "table.unpinHeader", do: unpin, finishing: ["caret.set"] },
  "line",
  runs("table.evenRows", "table.distributeRows"), runs("table.evenColumns", "table.distributeColumns"),
  "line",
  runs("table.merge", "table.merge", undefined, { off: (here) => !here.cells }),
  { label: "table.unmerge", do: unmerge, off: (here) => !here.merged, finishing: ["caret.set"] },
  "line",
  splitLine,
  "line",
  sortUp,
  sortDown,
  columnTypeLine,
  "line",
  propertiesLine,
];
