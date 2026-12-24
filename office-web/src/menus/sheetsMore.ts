// Excel files' menu lines past sheets.ts, where GridCraft has a command or the
// page can do it with the cells' values: Edit › Move, Insert › Function's
// categories, Format › Wrapping and Rotation › Custom angle, Data's range lines
// and cleanup, Tools › Suggestion controls, and File › Settings (the workbook's
// locale among them).
import { together } from "../engineCalls";
import { t, type MessageKey } from "../i18n";
import { calculateBy, calculationOf } from "./calculation";
import { cellsOf, named as a1, putInOrder, putTrimmed, rangeOf, spaced, TooLarge } from "./sheetCells";
import { letters } from "./smartChips";
import { localeChoices } from "./sheetLocales";
import { named, runs, under, type Do, type Doing, type Field, type Here, type Line } from "./types";
import { languageName } from "../joined";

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
  const shift = down ? 1 : -1;
  await together({ execute: doing.run }, [
    ["home.insertRows", { rows: `${empty}:${empty}` }], ["range.move", { range: `${passed}:${passed}`, to: `A${empty}`, overwrite: true }],
    ["home.deleteRows", { rows: `${passed}:${passed}` }], ["selection.set", { range: `${top + shift}:${bottom + shift}` }],
  ]);
};
const moveColumns = (right: boolean): Do => async (doing) => {
  const { from, to } = await selectionOf(doing);
  if (!right && from[0] < 2) return;
  const shift = right ? 1 : -1;
  await together({ execute: doing.run }, [["sheet.moveColumns", { cols: `${letters(from[0])}:${letters(to[0])}`, before: right ? to[0] + 1 : from[0] - 2 }],
    ["selection.set", { range: `${letters(from[0] + shift)}:${letters(to[0] + shift)}` }]]);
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
// The categories the engine's Excel ones don't have, by lists of their own; the others by Excel's.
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
/** The categories in their order. */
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

/** Format › Wrapping, as the toolbar's list: Overflow and Wrap (cutting the words off has no place in an Excel
   file). */
export const wrapLines: Line = under("format.wrap", [
  { label: "wrap.overflow", do: (doing) => doing.run("home.wrapText", { on: false }), on: (here) => !here.wrap },
  { label: "wrap.wrap", do: (doing) => doing.run("home.wrapText", { on: true }), on: (here) => Boolean(here.wrap) },
]);
/** Format › Rotation › Custom angle: -90° to 90° by 15°. */
export const customAngles: Line = under("rotate.custom", Array.from({ length: 13 }, (_, n) => (n - 6) * 15).map((angle) => named(`${angle}°`, "home.orientation", { angle })));

/** The chosen range's first column, by its letters. */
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

/** The cells chosen, or null where they hold nothing; of more than can be read at once the person is told. */
const cellsChosen = (doing: Doing, title: MessageKey) => cellsOf(doing.run, "chosen").catch((error: unknown) => {
  if (!(error instanceof TooLarge)) throw error;
  doing.ask({ title, says: "data.tooLarge", fields: [], press: "ask.ok", then: () => undefined });
  return undefined;
});
/**
 * Data › Randomize range: the chosen rows in another order, what is in their cells with them (sheetCells.ts); with cells
 * merged down rows in it, none, and it is said so.
 */
export const randomize: Line = {
  label: "data.randomize", off: oneCell,
  do: async (doing) => {
    const cells = await cellsChosen(doing, "data.randomize");
    if (!cells || cells.written.length < 2) return;
    const order = cells.written.map((_, at) => at);
    for (let at = order.length - 1; at > 0; at--) {
      const other = Math.floor(Math.random() * (at + 1));
      [order[at], order[other]] = [order[other], order[at]];
    }
    const merged = await putInOrder(doing.run, cells, order);
    if (merged) doing.ask({ title: "data.problem", fields: [], press: "ask.ok", then: () => undefined, said: t("data.mergedDown", { range: a1(merged) }) });
  },
};
/** Data › Split text to columns: parted at once at the separator found, the box under the cells for another (useLineBoxes.tsx); of one column at a time. */
export const splitLine: Line = {
  label: "data.split", do: (doing) => doing.split?.(),
  off: (here) => String(here.view.selection ?? "").includes(",") || chosen(here).from[0] !== chosen(here).to[0],
};
/** Data › Data cleanup › Trim whitespace: spaces before and after the words of the chosen cells, and runs of them inside, gone. */
export const trimWhitespace: Line = {
  label: "data.trim",
  do: async (doing) => {
    const cells = await cellsChosen(doing, "data.trim");
    if (cells === undefined) return;
    const found = cells ? await spaced(doing.run, cells) : [];
    if (cells && found.length) await putTrimmed(doing.run, cells.sheet, found);
    doing.ask({ title: "data.trim", fields: [], press: "ask.ok", then: () => undefined, said: found.length ? t("data.trimmedCount", { n: found.length }) : t("data.trimmedNone") });
  },
};

/** Tools › Suggestion controls › Enable autocomplete: on till it is turned off here. */
let autoComplete = true;
export const suggestionControls: Line = under("tools.suggestionControls", [
  { label: "tools.autoComplete", on: () => autoComplete,
    do: async (doing) => { const { on } = ((await doing.run("options.autoComplete", { on: !autoComplete })) ?? {}) as { on?: boolean }; autoComplete = on ?? !autoComplete; } },
]);

/**
 * File › Settings: the workbook's own locale, which it takes at once where the person may change it and the drive keeps
 * with the file (sheetFileLocale.ts); Calculation: automatic or manual, iterative calculation and
 * its limits.
 */
export const settingsLine: Line = {
  label: "sheets.settings",
  do: async (doing) => {
    const has = await calculationOf(doing);
    // As the window shows them, automatic but for data tables too: what is saved as it was shown isn't told the engine.
    const shown = { maxIterations: 50, maxChange: 0.05, iterative: false, ...has, mode: has?.mode === "manual" ? "manual" : "automatic" };
    // A workbook that has none of its own says so, and goes on without one till another line is chosen.
    // An engine of an older package has none to give one.
    const { own } = ((await doing.run("app.region", {})) ?? {}) as { own?: string | null };
    const [locale, keep] = [own ?? "", own === undefined ? null : doing.page.locale];
    const none = locale ? [] : [{ value: "", label: t("settings.localeNone") }];
    const locales: Field[] = keep ? [{ name: "locale", label: "settings.locale", kind: "choice", value: locale, about: ["settings.localeAbout", "settings.localeChanges"],
      choices: [...none, ...localeChoices(locale, document.documentElement.lang || "en")] }] : [];
    doing.ask({
      title: "sheets.settingsTitle", press: "sheets.settingsSave",
      fields: [
        ...locales,
        { name: "mode", label: "settings.mode", kind: "choice", value: shown.mode,
          choices: [{ value: "automatic", label: t("tools.automatic") }, { value: "manual", label: t("tools.manual") }] },
        { name: "iterative", label: "settings.iterative", kind: "choice", value: shown.iterative ? "on" : "off",
          choices: [{ value: "on", label: t("settings.on") }, { value: "off", label: t("settings.off") }] },
        { name: "maxIterations", label: "settings.maxIterations", kind: "number", value: String(shown.maxIterations), least: 1, most: 32767 },
        { name: "maxChange", label: "settings.threshold", kind: "text", value: String(shown.maxChange) },
      ],
      told: [["settings.displayLanguage", languageName(document.documentElement.lang || "en")]],
      // One after the other: each is a step of its own to undo.
      then: async ({ locale: chosen, mode, iterative, maxIterations, maxChange }) => {
        if (keep && chosen && chosen !== locale) await keep(chosen);
        await calculateBy(doing, {
          mode, iterative: iterative === "on", maxIterations: Number(maxIterations), maxChange: Number.isFinite(Number(maxChange)) ? Number(maxChange) : shown.maxChange,
        }, has && shown);
      },
    });
  },
};

/** Data › Optimization, the engine's Solver window. */
export const optimization = runs("data.optimize", "data.solver");
