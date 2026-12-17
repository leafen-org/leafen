// Format's lines for what is picked in a Word file — a table, a picture, a shape — as Google Docs' (word.ts).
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
/** The caret put in a cell, or null where the table has no such cell. */
const cellAt = (doing: Doing, story: string, path: number[]) => quietly(doing)("caret.set", { pos: { story, path: [...path, 0], off: 0 } }).catch(() => null);
/** Insert header row, as the original's: a row put in above the first, kept as the table's heading on each page. */
const headerRow: Do = async (doing) => {
  const at = await caretTable(doing);
  if (!at) return;
  await cellAt(doing, at.focus.story, [...at.table, 0, 0]);
  await doing.run("table.insertRowAbove");
  await doing.run("table.properties", { headerRow: true });
};
/** Unpin header rows: the rows kept as the table's heading, from its first, no longer. */
const unpin: Do = async (doing) => {
  const at = await caretTable(doing);
  if (!at) return;
  for (let row = 0; row < 1000; row++) {
    if ((await cellAt(doing, at.focus.story, [...at.table, row, 0])) === null) break;
    const { row: now } = ((await doing.run("table.properties", {})) ?? {}) as Cell;
    if (!now?.header) break;
    await doing.run("table.properties", { headerRow: false });
  }
  await doing.run("caret.set", { pos: at.focus });
};
/** Unmerge cells: the cell the caret is in split back into the cells it was merged from, across and down. */
const unmerge: Do = async (doing) => {
  const at = await caretTable(doing);
  if (!at) return;
  const { cell } = ((await doing.run("table.properties", {})) ?? {}) as Cell;
  let rows = 1;
  if (cell?.vmerge === "restart") {
    for (let row = at.row + 1; row < at.row + 1000; row++) {
      if ((await cellAt(doing, at.focus.story, [...at.table, row, at.column])) === null) break;
      const below = ((await doing.run("table.properties", {})) ?? {}) as Cell;
      if (below.cell?.vmerge !== "continue") break;
      rows += 1;
    }
    await doing.run("caret.set", { pos: at.focus });
  }
  await doing.run("table.split", { columns: Math.max(1, cell?.span ?? 1), rows });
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
