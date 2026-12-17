// Excel files' menu lines past sheets.ts, as Google Sheets' where GridCraft
// has a command or the page can do it with the cells' values: Edit › Move,
// Insert › Function's categories, Format › Wrapping and Rotation › Custom
// angle, Data's range lines and cleanup, Tools › Suggestion controls, and
// File › Settings.
import { t, type MessageKey } from "../i18n";
import { letters, place } from "./smartChips";
import { named, quietly, runs, under, type Do, type Doing, type Here, type Line } from "./types";

type Range = { from: [number, number]; to: [number, number] };
/** The range chosen, by its columns and rows, as a sheet's selection names it ("B2:D4"); its first part where it has several. */
export function rangeOf(selection: unknown): Range {
  const [first = "A1"] = String(selection ?? "A1").split(",");
  const [one, other = one] = first.trim().split(":");
  const whole = (name: string, end: boolean): [number, number] => {
    if (/^\$?\d+$/u.test(name)) return [end ? 16384 : 1, Number(name.replace("$", ""))];
    if (/^\$?[A-Z]+$/iu.test(name)) return place(`${name}${end ? 1048576 : 1}`);
    return place(name);
  };
  const [c1, r1] = whole(one, false);
  const [c2, r2] = whole(other, true);
  return { from: [Math.min(c1, c2), Math.min(r1, r2)], to: [Math.max(c1, c2), Math.max(r1, r2)] };
}
const a1 = ({ from, to }: Range) => `${letters(from[0])}${from[1]}:${letters(to[0])}${to[1]}`;
const chosen = (here: Here) => rangeOf(here.view.selection);
/** Whole rows are chosen, or whole columns. */
const wholeRows = (here: Here) => { const { from, to } = chosen(here); return from[0] === 1 && to[0] >= 16384; };
const wholeColumns = (here: Here) => { const { from, to } = chosen(here); return from[1] === 1 && to[1] >= 1048576; };
const oneCell = (here: Here) => here.view.oneCell !== false;
const selectionOf = async (doing: Doing) => rangeOf(((await doing.run("document.inspect")) as { selection?: string } | undefined)?.selection);

/** Edit › Move: the rows chosen a row up or down — the row they pass goes to their other side —, the columns a column left or right; still chosen after. */
const moveRows = (down: boolean): Do => async (doing) => {
  const { from, to } = await selectionOf(doing);
  const [top, bottom] = [from[1], Math.min(to[1], 1048576)];
  if (!down && top < 2) return;
  // A row made empty on the other side, the passed one's cells moved into it, the passed one taken out.
  const empty = down ? top : bottom + 1;
  const passed = down ? bottom + 2 : top - 1;
  await doing.run("home.insertRows", { rows: `${empty}:${empty}` });
  await doing.run("range.move", { range: `${passed}:${passed}`, to: `A${empty}`, overwrite: true });
  await doing.run("home.deleteRows", { rows: `${passed}:${passed}` });
  const shift = down ? 1 : -1;
  await doing.run("selection.set", { range: `${top + shift}:${bottom + shift}` });
};
const moveColumns = (right: boolean): Do => async (doing) => {
  const { from, to } = await selectionOf(doing);
  if (!right && from[0] < 2) return;
  await doing.run("sheet.moveColumns", { cols: `${letters(from[0])}:${letters(to[0])}`, before: right ? to[0] + 1 : from[0] - 2 });
  const shift = right ? 1 : -1;
  await doing.run("selection.set", { range: `${letters(from[0] + shift)}:${letters(to[0] + shift)}` });
};
export const moveLines: Line = under("edit.move", [
  { label: "move.rowUp", do: moveRows(false), off: (here) => !wholeRows(here) },
  { label: "move.rowDown", do: moveRows(true), off: (here) => !wholeRows(here) },
  { label: "move.columnLeft", do: moveColumns(false), off: (here) => !wholeColumns(here) },
  { label: "move.columnRight", do: moveColumns(true), off: (here) => !wholeColumns(here) },
], { off: (here) => !wholeRows(here) && !wholeColumns(here) });

type Fn = { name: string; category: string };
/** The engine's functions, read once a workbook is open (here.ts). */
let functions: Fn[] = [];
export const knowFunctions = (all: Fn[]) => void (functions = all);
export const functionsKnown = () => functions.length > 0;
// Google's categories the engine's Excel ones don't have, by the original's own lists; the others by Excel's.
const own: [MessageKey, string[]][] = [
  ["fn.array", ["ARRAY_CONSTRAIN", "BYCOL", "BYROW", "CHOOSECOLS", "CHOOSEROWS", "FLATTEN", "FREQUENCY", "GROWTH", "HSTACK", "LINEST", "LOGEST", "MAKEARRAY", "MAP",
    "MDETERM", "MINVERSE", "MMULT", "REDUCE", "SCAN", "SUMPRODUCT", "SUMX2MY2", "SUMX2PY2", "SUMXMY2", "TOCOL", "TOROW", "TRANSPOSE", "TREND", "VSTACK", "WRAPCOLS", "WRAPROWS"]],
  ["fn.operator", ["ADD", "CONCAT", "DIVIDE", "EQ", "GT", "GTE", "ISBETWEEN", "LT", "LTE", "MINUS", "MULTIPLY", "NE", "POW", "UMINUS", "UNARY_PERCENT", "UPLUS"]],
  ["fn.parser", ["CONVERT", "TO_DATE", "TO_DOLLARS", "TO_PERCENT", "TO_PURE_NUMBER", "TO_TEXT"]],
  ["fn.filter", ["FILTER", "SORT", "SORTN", "UNIQUE"]],
  ["fn.web", ["ENCODEURL", "HYPERLINK", "ISURL"]],
];
const byExcel: Record<string, MessageKey> = {
  Lookup: "fn.lookup", DateTime: "fn.date", Logical: "fn.logical", Database: "fn.database", MathTrig: "fn.math", Engineering: "fn.engineering",
  Financial: "fn.financial", Information: "fn.info", Text: "fn.text", Statistical: "fn.statistical", Compatibility: "fn.statistical", Web: "fn.web",
};
/** The original's categories in its order (its Google category, its own functions, left out). */
const order: MessageKey[] = ["fn.lookup", "fn.date", "fn.logical", "fn.database", "fn.array", "fn.math", "fn.engineering", "fn.operator", "fn.web",
  "fn.financial", "fn.info", "fn.text", "fn.statistical", "fn.parser", "fn.filter"];
export const categoryOf = (fn: Fn): MessageKey | null => own.find(([, names]) => names.includes(fn.name))?.[0] ?? byExcel[fn.category] ?? null;
const fnLine = (name: string): Line => named(name, "formulas.insertFunction", { name });
const sorted = (list: Fn[]) => [...new Set(list.map(({ name }) => name))].sort((one, other) => one.localeCompare(other)).map(fnLine);
/** Insert › Function's All and categories, each its functions by name, putting one in the cell chosen. */
export const functionCategories: Line[] = [
  { label: "fn.all", sub: () => sorted(functions), off: () => !functionsKnown() },
  ...order.map((category): Line => ({ label: category, sub: () => sorted(functions.filter((fn) => categoryOf(fn) === category)),
    off: () => !functions.some((fn) => categoryOf(fn) === category) })),
];

/** Format › Wrapping, as the toolbar's list: Overflow and Wrap (the original's Clip has no place in an Excel file). */
export const wrapLines: Line = under("format.wrap", [
  { label: "wrap.overflow", do: (doing) => doing.run("home.wrapText", { on: false }), on: (here) => !here.wrap },
  { label: "wrap.wrap", do: (doing) => doing.run("home.wrapText", { on: true }), on: (here) => Boolean(here.wrap) },
]);
/** Format › Rotation › Custom angle: -90° to 90° by 15°. */
export const customAngles: Line = under("rotate.custom", Array.from({ length: 13 }, (_, n) => (n - 6) * 15).map((angle) => named(`${angle}°`, "home.orientation", { angle })));

/** The chosen range's first column, by its letters, as the original names its sort lines. */
const columnOf = (here: Here) => letters(chosen(here).from[0]);
/** Data › Sort range, greyed with one cell chosen: by the range's first column, up or down, or the engine's Sort window. */
export const sortRange: Line = under("data.sortRange", [
  { label: "data.sortRangeUp", textAt: (here) => t("data.sortRangeUpNamed", { column: columnOf(here) }), strong: (here) => t("menu.columnNamed", { column: columnOf(here) }),
    do: async (doing) => { const range = await selectionOf(doing); await doing.run("data.sortAscending", { range: a1(range), column: letters(range.from[0]) }); } },
  { label: "data.sortRangeDown", textAt: (here) => t("data.sortRangeDownNamed", { column: columnOf(here) }), strong: (here) => t("menu.columnNamed", { column: columnOf(here) }),
    do: async (doing) => { const range = await selectionOf(doing); await doing.run("data.sortDescending", { range: a1(range), column: letters(range.from[0]) }); } },
  "line",
  { label: "data.sortRangeAdvanced", do: async (doing) => doing.run("data.sort", { range: a1(await selectionOf(doing)) }) },
], { off: oneCell });

/** Data › Randomize range: the chosen rows in another order, what is in their cells with them. */
export const randomize: Line = {
  label: "data.randomize", off: oneCell,
  do: async (doing) => {
    const range = a1(await selectionOf(doing));
    const rows = (((await quietly(doing)("sheet.read", { range, formulas: true }).catch(() => null)) ?? {}) as { values?: unknown[][] }).values ?? [];
    if (rows.length < 2) return;
    for (let at = rows.length - 1; at > 0; at--) {
      const other = Math.floor(Math.random() * (at + 1));
      [rows[at], rows[other]] = [rows[other], rows[at]];
    }
    await doing.run("range.setValues", { range, values: rows, parse: false });
  },
};
/** Data › Data cleanup › Trim whitespace: spaces before and after the words of the chosen cells, and runs of them inside, gone. */
export const trimWhitespace: Line = {
  label: "data.trim",
  do: async (doing) => {
    const range = a1(await selectionOf(doing));
    const rows = (((await quietly(doing)("sheet.read", { range, formulas: true }).catch(() => null)) ?? {}) as { values?: unknown[][] }).values ?? [];
    let trimmed = 0;
    const values = rows.map((row) => row.map((value) => {
      if (typeof value !== "string" || value.startsWith("=")) return value;
      const clean = value.replace(/\s+/gu, " ").trim();
      if (clean !== value) trimmed += 1;
      return clean;
    }));
    if (trimmed) await doing.run("range.setValues", { range, values, parse: false });
    doing.ask({ title: "data.trim", fields: [], press: "ask.ok", then: () => undefined, told: [["data.trimmed", t("data.trimmedCount", { n: trimmed })]] });
  },
};

/** Tools › Suggestion controls › Enable autocomplete: on, as the original starts, till it is turned off here. */
let autoComplete = true;
export const suggestionControls: Line = under("tools.suggestionControls", [
  { label: "tools.autoComplete", on: () => autoComplete,
    do: async (doing) => { const { on } = ((await doing.run("options.autoComplete", { on: !autoComplete })) ?? {}) as { on?: boolean }; autoComplete = on ?? !autoComplete; } },
]);

/** File › Settings, as the original's Calculation: automatic or manual, iterative calculation and its limits. */
export const settingsLine: Line = {
  label: "sheets.settings",
  do: async (doing) => {
    const { calculation = {} } = ((await doing.run("file.options")) ?? {}) as { calculation?: { mode?: string; iterative?: boolean; maxIterations?: number; maxChange?: number } };
    doing.ask({
      title: "sheets.settingsTitle", press: "sheets.settingsSave",
      fields: [
        { name: "mode", label: "settings.mode", kind: "choice", value: calculation.mode === "manual" ? "manual" : "automatic",
          choices: [{ value: "automatic", label: t("tools.automatic") }, { value: "manual", label: t("tools.manual") }] },
        { name: "iterative", label: "settings.iterative", kind: "choice", value: calculation.iterative ? "on" : "off",
          choices: [{ value: "on", label: t("settings.on") }, { value: "off", label: t("settings.off") }] },
        { name: "maxIterations", label: "settings.maxIterations", kind: "number", value: String(calculation.maxIterations ?? 50), least: 1, most: 32767 },
        { name: "maxChange", label: "settings.threshold", kind: "text", value: String(calculation.maxChange ?? 0.05) },
      ],
      told: [["settings.displayLanguage", t("settings.languageNow")]],
      then: ({ mode, iterative, maxIterations, maxChange }) => doing.run("formulas.calculationOptions", {
        mode, iterative: iterative === "on", maxIterations: Number(maxIterations), ...(Number.isFinite(Number(maxChange)) ? { maxChange: Number(maxChange) } : {}),
      }),
    });
  },
};

/** Data › Optimization, the engine's Solver window. */
export const optimization = runs("data.optimize", "data.solver");
