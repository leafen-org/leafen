// Works out a workbook's formulas whose values its file doesn't keep (light-sheet-formulas.js), apart from the page, which
// goes on meanwhile and stops this after a while. IronCalc does (vendor/ironcalc-wasm-0.9.1): it is given every cell's
// value, the formulas to work out with the workbook's names put in their place (light-formula-refs.js), and asked for
// each one's value as it is, without a format: the page gives it the file's own, or the one it is told here for a cell
// the file gives none (light-formula-formats.js). What it can't do — a function it
// doesn't have, a circle, an error of its own, a number read from words or written in them where the workbook has a
// region of its own, which it knows none of — isn't answered, nor is what looks at it: an empty cell is better than a
// wrong one.
import init, { Model } from "./vendor/ironcalc-wasm-0.9.1/wasm.js";
import { formatTeller } from "./light-formula-formats.js";
import { formulaReader, readsWords, spread } from "./light-formula-refs.js";

// What a cell holds, as IronCalc numbers the kinds (as Excel's TYPE does).
const NUMBER = 1, TEXT = 2, LOGICAL = 4, ERROR = 16;
// The errors a workbook's own sums come to. Others may be the calculator's.
const OWN_ERRORS = new Set(["#DIV/0!", "#N/A"]);
// A number in every digit it has.
const EVERY_DIGIT = "0.00000000000000E+00";

// The engine's bytes come with the question where the page keeps them; else they are read here.
onmessage = async ({ data }) => {
  await init(data.engine ? { module_or_path: data.engine } : undefined);
  postMessage(workOut(data));
};

function workOut({ sheets, names, formulas, zone, own }) {
  const model = new Model("book", "en", zone, "en");
  model.pauseEvaluation();
  sheets.forEach(({ name }, at) => {
    if (at) model.newSheet();
    model.renameSheet(at, name);
  });
  const failed = new Set();
  const formats = new Map();
  const filled = sheets.map(() => []);
  const keep = (sheet, r, c, format) => (filled[sheet].push(r, c), formats.set(`${sheet},${r},${c}`, format));
  const put = (sheet, r, c, input) => {
    try {
      model.setUserInput(sheet, r + 1, c + 1, input);
    } catch {
      failed.add(`${sheet},${r},${c}`);
    }
  };
  // Each cell's row, column, value and format: words as words whatever they read as.
  sheets.forEach(({ cells }, sheet) => {
    for (let at = 0; at < cells.length; at += 4) {
      const [r, c, value] = [cells[at], cells[at + 1], cells[at + 2]];
      keep(sheet, r, c, cells[at + 3]);
      if (value === null) failed.add(`${sheet},${r},${c}`);
      else put(sheet, r, c, typeof value === "string" ? `'${value}` : typeof value === "boolean" ? String(value).toUpperCase() : String(value));
    }
  });
  const read = formulaReader(sheets.map(({ name }) => name), names);
  const asked = [];
  for (let at = 0; at < formulas.length; at += 5) {
    const [sheet, r, c, formula, format] = formulas.slice(at, at + 5);
    keep(sheet, r, c, format);
    const one = { sheet, r, c, key: `${sheet},${r},${c}`, ...read(formula, sheet) };
    asked.push(one);
    if (own && readsWords(one.text)) failed.add(one.key);
    put(sheet, r, c, `=${one.text}`);
  }
  model.resumeEvaluation();
  model.evaluate();
  const said = (format) => asked.map(({ sheet, r, c }) => {
    model.updateRangeStyle({ sheet, row: r + 1, column: c + 1, width: 1, height: 1 }, "num_fmt", format);
    return model.getFormattedCellValue(sheet, r + 1, c + 1);
  });
  const plain = said("general");
  const whole = said(EVERY_DIGIT);
  const values = asked.map(({ sheet, r, c, key }, at) => {
    const value = valueOf(model.getCellType(sheet, r + 1, c + 1), plain[at], whole[at]);
    if (!value || (own && own.decimal !== "." && value.t === "s" && /\d\.\d/u.test(value.v))) failed.add(key);
    return value;
  });
  if (!spread(asked, failed)) return [];
  const tell = formatTeller(new Map(sheets.map(({ name }, at) => [name.toLowerCase(), at])), (key) => formats.get(key), filled, new Map(asked.map((one) => [one.key, one])));
  return values.map((value, at) => {
    if (failed.has(asked[at].key)) return null;
    if (value.t !== "n") return value;
    const { empty, format } = tell(asked[at].key);
    return empty ? { t: "s", v: "" } : { ...value, format };
  });
}

// valueOf is a value as SheetJS keeps one, or null for what isn't sure: a number said two ways that aren't the same one.
function valueOf(kind, plain, whole) {
  if (kind === TEXT) return { t: "s", v: plain };
  if (kind === LOGICAL) return plain === "TRUE" || plain === "FALSE" ? { t: "b", v: plain === "TRUE" } : null;
  if (kind === ERROR) return OWN_ERRORS.has(plain) ? { t: "e", v: plain } : null;
  if (kind !== NUMBER || plain === "" || whole === "") return null;
  const [near, exact] = [Number(plain), Number(whole)];
  return Number.isFinite(near) && Number.isFinite(exact) && Math.abs(near - exact) <= Math.max(1e-8, Math.abs(exact) * 1e-4) ? { t: "n", v: exact } : null;
}
