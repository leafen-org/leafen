// The values of a workbook's formulas its file keeps none of, as one made by a script or an agent rather than by a
// spreadsheet: worked out apart from the page (light-formulas-worker.js) once its first sheet is drawn, and put in their
// cells in the formats the file gives them, or in those such a formula is shown in where it gives none. A workbook with a value for each formula, as spreadsheets save them, loads
// none of this. Past these limits, or where they can't be worked out, the cells stay empty, as they were.
import { markFormats, partText } from "./light-looks.js";
import { formatOf, numberWords } from "./light-number-words.js";

const CELLS_MOST = 300_000;
const FORMULAS_MOST = 50_000;
const LONGEST_MS = 15_000;

/**
 * Works out the formulas of a book SheetJS read with stubs, and gives their cells the values; parts are the sheets'
 * parts in the file, marked the sheets whose cells' formats were read. Answers the cells given one.
 */
export async function workOut(XLSX, book, parts, marked) {
  const asked = [];
  const formulas = [];
  let count = 0;
  const sheets = book.SheetNames.map((name, at) => {
    const cells = [];
    if (!marked.has(name) && book.Sheets[name]?.["!data"]) {
      marked.add(name);
      markFormats(XLSX, book.Sheets[name]["!data"], partText(book, parts.get(name) ?? ""), book);
    }
    book.Sheets[name]?.["!data"]?.forEach((row, r) => row?.forEach((cell, c) => {
      if (!cell || (cell.t === "z" && !cell.f)) return;
      count += 1;
      if (cell.t === "z" && !cell.F) {
        asked.push(cell);
        formulas.push(at, r, c, cell.f, formatOf(XLSX, book, cell));
      } else cells.push(r, c, ["n", "s", "b"].includes(cell.t) ? cell.v : null, formatOf(XLSX, book, cell)); // a value that isn't known is null
    }));
    return { name, cells };
  });
  if (!asked.length || asked.length > FORMULAS_MOST || count > CELLS_MOST) return new Set();
  const names = (book.Workbook?.Names ?? []).filter((name) => typeof name.Ref === "string")
    .map((name) => ({ name: name.Name, sheet: name.Sheet ?? null, ref: name.Ref }));
  const values = await answered({ sheets, names, formulas, zone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC" });
  const given = new Set();
  const date1904 = Boolean(book.Workbook?.WBProps?.date1904);
  values?.forEach((value, at) => {
    if (!value) return;
    const { t, v, format } = value;
    Object.assign(asked[at], { t, v, w: t === "n" ? shown(XLSX, format, v, date1904) : t === "b" ? String(v).toUpperCase() : v });
    given.add(asked[at]);
  });
  return given;
}

/** A number in a format: the file's own, or a day, an hour or both as the person's language writes them. */
function shown(XLSX, format, number, date1904) {
  if (["day", "hour", "moment"].includes(format)) {
    const { y, m, d, H, M, S } = XLSX.SSF.parse_date_code(number, { date1904 }) ?? {};
    if (!y && format !== "hour") return XLSX.SSF.format("General", number);
    const when = new Date(Date.UTC(y || 1900, (m || 1) - 1, d || 1, H, M, S));
    const said = (parts) => new Intl.DateTimeFormat(document.documentElement.lang || undefined, { ...parts, timeZone: "UTC" }).format(when).replace(/\.$/u, "");
    const day = format === "hour" ? "" : said({ year: "numeric", month: "numeric", day: "numeric" });
    return `${day} ${format === "day" ? "" : said({ hour: "numeric", minute: "2-digit", second: "2-digit" })}`.trim();
  }
  return numberWords(XLSX, format, number, date1904);
}

/** Asks the worker, for as long as it may take; null where it can't be had, breaks or takes longer. */
async function answered(question) {
  const worker = await started().catch(() => null);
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
    worker.postMessage(question);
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
