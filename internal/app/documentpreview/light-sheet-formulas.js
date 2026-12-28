// The values of a workbook's formulas its file keeps none of, as one made by a script or an agent rather than by a
// spreadsheet: worked out apart from the page (light-formulas-worker.js) once its first sheet is drawn, and put in their
// cells in the formats the file gives them, or in those such a formula is shown in where it gives none. A workbook with a value for each formula, as spreadsheets save them, loads
// none of this. Past these limits, or where they can't be worked out, the cells stay empty, as they were.
import { piecesOf } from "./light-formula-refs.js";
import { markFormats, partText } from "./light-looks.js";
import { askable, formatOf, numberWords, wordsOf } from "./light-number-words.js";
import { bytesKept } from "./light-ready.js";

const CELLS_MOST = 300_000;
const FORMULAS_MOST = 50_000;
const LONGEST_MS = 15_000;

/**
 * Works out the formulas of a book SheetJS read with stubs, and gives their cells the values; parts are the sheets'
 * parts in the file, marked the sheets whose cells' formats were read; their numbers are written as `region` writes them
 * (light-number-words.js). Answers the cells given one.
 */
export async function workOut(XLSX, book, parts, marked, region = null) {
  const { sheets, asked, formulas, count } = given(XLSX, book, book.SheetNames, parts, marked, region);
  if (!asked.length || asked.length > FORMULAS_MOST || count > CELLS_MOST) return new Set();
  const values = await answered(question(book, region, sheets, formulas));
  const done = new Set();
  const date1904 = Boolean(book.Workbook?.WBProps?.date1904);
  values?.forEach((value, at) => {
    if (!value) return;
    const { t, v, format } = value;
    Object.assign(asked[at], { t, v, w: t === "n" ? shown(XLSX, format, v, date1904, region) : t === "b" ? String(v).toUpperCase() : v });
    done.add(asked[at]);
  });
  return done;
}

/**
 * Of formulas asked for each cell of a sheet, as its rules ask them (light-sheet-rules.js) — each of `asks` its `cells`,
 * a row, a column and the formula as it is there —, the cells each is true of, `${r},${c}`; null for one none of whose
 * could be worked out. `ws` is the sheet as it is shown.
 */
export async function truthsOf(XLSX, book, sheet, ws, parts, marked, region, asks) {
  const names = book.SheetNames;
  // The other sheets are asked about only where a formula may look at one.
  const wide = asks.some(({ cells }) => cells.some(([, , formula]) => namesMore(formula, sheet)));
  const { sheets, formulas, count } = given(XLSX, { ...book, Sheets: { ...book.Sheets, [sheet]: ws } }, wide ? names : [sheet], parts, marked, region);
  const total = asks.reduce((sum, { cells }) => sum + cells.length, 0);
  if (!total || total + formulas.length / 5 > FORMULAS_MOST || count > CELLS_MOST) return asks.map(() => null);
  const from = formulas.length / 5;
  // Each rule's are worked out on a sheet of its own, at the cells' own places: a formula may ask where it is.
  asks.forEach(({ cells }, at) => {
    let name = `rule ${at + 1}`;
    while (names.some((one) => one.toLowerCase() === name)) name += "_";
    sheets.push({ name, cells: [] });
    for (const [r, c, formula] of cells) formulas.push(names.length + at, r, c, formula, "");
  });
  const values = await answered(question(book, region, sheets, formulas));
  let next = from;
  return asks.map(({ cells }) => {
    const said = cells.map(() => values?.[next++]);
    // An error, which the worker answers as nothing, is no truth.
    if (!said.some(Boolean)) return null;
    return new Set(cells.flatMap(([r, c], i) => ((said[i]?.t === "b" && said[i].v) || (said[i]?.t === "n" && said[i].v !== 0) ? [`${r},${c}`] : [])));
  });
}

/** Whether a formula may look at another sheet than its own: it names one, or a name of the workbook's. */
function namesMore(formula, sheet) {
  const pieces = piecesOf(formula);
  const own = sheet.toLowerCase();
  return pieces.some(({ kind, text }, at) => (kind === "sheet" && text.slice(0, -1).replace(/^'|'$/gu, "").replace(/''/gu, "'").toLowerCase() !== own)
    || (kind === "word" && pieces[at + 1]?.text !== "(" && !/^(?:true|false)$/iu.test(text)) || kind === "bracket");
}

/** What the worker is asked: the sheets' cells, the formulas, and the names and region of the book. */
function question(book, region, sheets, formulas) {
  const names = (book.Workbook?.Names ?? []).filter((name) => typeof name.Ref === "string")
    .map((name) => ({ name: name.Name, sheet: name.Sheet ?? null, ref: name.Ref }));
  // A region of the workbook's own that isn't the calculator's.
  const own = region?.own && region.locale !== "en-US" ? { decimal: wordsOf(region).decimal } : null;
  return { sheets, names, formulas, own, zone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC" };
}

/** The cells of a book as the worker is given them, those of the sheets `told` alone, and the formulas among them no value is kept of. */
function given(XLSX, book, told, parts, marked, region) {
  const asked = [];
  const formulas = [];
  let count = 0;
  const sheets = book.SheetNames.map((name, at) => {
    const cells = [];
    if (!told.includes(name)) return { name, cells };
    if (!marked.has(name) && book.Sheets[name]?.["!data"]) {
      marked.add(name);
      markFormats(XLSX, book.Sheets[name]["!data"], partText(book, parts.get(name) ?? ""), book, region);
    }
    book.Sheets[name]?.["!data"]?.forEach((row, r) => row?.forEach((cell, c) => {
      if (!cell || (cell.t === "z" && !cell.f)) return;
      count += 1;
      if (cell.t === "z" && !cell.F) {
        asked.push(cell);
        formulas.push(at, r, c, cell.f, formatOf(XLSX, book, cell, region));
      } else cells.push(r, c, ["n", "s", "b"].includes(cell.t) ? cell.v : null, formatOf(XLSX, book, cell, region)); // a value that isn't known is null
    }));
    return { name, cells };
  });
  return { sheets, asked, formulas, count };
}

/** A number in a format: the file's own, or a day, an hour or both as the workbook's region (else the person's language) writes them. */
function shown(XLSX, format, number, date1904, region) {
  if (["day", "hour", "moment"].includes(format)) {
    // Of a region the browser can't say, as the page says it writes them.
    if (region?.marks) return numberWords(XLSX, { day: region.date, hour: region.time, moment: `${region.date} ${region.time}` }[format], number, date1904, region);
    const { y, m, d, H, M, S } = XLSX.SSF.parse_date_code(number, { date1904 }) ?? {};
    if (!y && format !== "hour") return XLSX.SSF.format("General", number);
    const when = new Date(Date.UTC(y || 1900, (m || 1) - 1, d || 1, H, M, S));
    const said = (parts) => new Intl.DateTimeFormat(askable(region?.locale || document.documentElement.lang || "en"), { ...parts, timeZone: "UTC" }).format(when).replace(/\.$/u, "");
    const day = format === "hour" ? "" : said({ year: "numeric", month: "numeric", day: "numeric" });
    return `${day} ${format === "day" ? "" : said({ hour: "numeric", minute: "2-digit", second: "2-digit" })}`.trim();
  }
  return numberWords(XLSX, format, number, date1904, region);
}

/** Asks the worker, for as long as it may take; null where it can't be had, breaks or takes longer. */
async function answered(question) {
  const [worker, engine] = await Promise.all([started().catch(() => null), bytesKept(new URL("./vendor/ironcalc-wasm-0.9.1/wasm_bg.wasm", import.meta.url).href)]);
  if (!worker) return null;
  return new Promise((done) => {
    const end = (values) => {
      clearTimeout(late);
      worker.terminate();
      done(values);
    };
    const late = setTimeout(() => end(null), LONGEST_MS);
    worker.onmessage = ({ data }) => end(data);
    worker.onerror = () => end(null);
    worker.postMessage({ ...question, engine }, engine ? [engine] : []);
  });
}

// A page with no origin of its own — the preview's frame — may start no worker from another's address, nor one that is a
// module, but may start a plain one from a script of its own making, which then reads this one.
async function started() {
  const address = new URL("./light-formulas-worker.js", import.meta.url).href;
  if (self.origin !== "null") return new Worker(address, { type: "module" });
  const script = `let first; onmessage = (event) => { first = event; }; import(${JSON.stringify(address)}).then(() => first && onmessage(first));`;
  return new Worker(URL.createObjectURL(new Blob([script], { type: "text/javascript" })));
}
