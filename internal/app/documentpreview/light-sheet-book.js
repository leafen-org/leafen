// A workbook as the light view of a sheet (light-sheet.js) reads it: the book SheetJS makes of the file, or the notice of
// one it can't, and what SheetJS doesn't keep: the widest digit of its face, each sheet's part in the file and its own
// default sizes.
import { partText } from "./light-looks.js";
import { staysOf } from "./light-sheet-stays.js";

// digitWidth is the widest digit of a font from the file's styles, in whole pixels. Calibri's digits are
// 1038/2048 of an em, as Carlito's, its stand-in; a face the computer lacks falls back to
// them; another face is measured as this page draws it.
export function digitWidth(font) {
  const px = (Number(font?.sz) || 11) * 4 / 3;
  const face = String(font?.name || "Calibri").replace(/["\\]/g, "");
  const calibri = Math.round(px * 1038 / 2048);
  const context = /^calibri( light)?$/i.test(face) ? null : document.createElement("canvas").getContext("2d");
  if (!context) return calibri;
  const width = (fallback) => {
    context.font = `${px}px "${face}", ${fallback}`;
    return context.measureText("0123456789").width;
  };
  if (width("monospace") !== width("serif")) return calibri;
  let widest = 0;
  for (const digit of "0123456789") widest = Math.max(widest, context.measureText(digit).width);
  return Math.round(widest) || calibri;
}

// sheetParts names each sheet's part in the file (read with bookFiles): the workbook names each by relationship.
export function sheetParts(book) {
  const parts = new Map();
  const workbook = String(book.Directory?.workbooks?.[0] || "xl/workbook.xml").replace(/^\//, "");
  const folder = workbook.slice(0, workbook.lastIndexOf("/") + 1);
  const value = (tag, name) => tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1];
  const words = (raw = "") => raw.replace(/&(lt|gt|quot|apos|amp);/g, (_, entity) => ({ lt: "<", gt: ">", quot: "\"", apos: "'", amp: "&" })[entity]);
  const targets = new Map();
  for (const [tag] of partText(book, `${folder}_rels/${workbook.slice(folder.length)}.rels`).matchAll(/<Relationship\b[^>]*>/g)) {
    targets.set(value(tag, "Id"), value(tag, "Target"));
  }
  for (const [tag] of partText(book, workbook).matchAll(/<sheet\b[^>]*>/g)) {
    const target = targets.get(value(tag, "\\w+:id"));
    if (target) parts.set(words(value(tag, "name")), target.startsWith("/") ? target.slice(1) : folder + target);
  }
  return parts;
}

// sheetFormats reads each sheet's own default column width and row height (its sheetFormatPr), which SheetJS
// doesn't keep, from the head of its part: sheetFormatPr comes before the sheet's cells; and whether that height was
// set (customHeight), which keeps a page's embed from growing rows to their words (light-sheet-rows.js). A sheet whose view
// the file has from the right (its sheetView's rightToLeft, which SheetJS keeps for a workbook as a whole) says so too,
// and the rows and columns that view freezes (light-sheet-stays.js).
export function sheetFormats(book, parts) {
  const formats = new Map();
  for (const [name, part] of parts) {
    const start = partText(book, part, 4096);
    const format = start.match(/<sheetFormatPr\b[^>]*>/)?.[0] ?? "";
    const number = (key, otherwise) => {
      const said = Number(format.match(new RegExp(`\\s${key}="([^"]*)"`))?.[1] ?? NaN);
      return Number.isFinite(said) && said >= 0 ? said : otherwise;
    };
    formats.set(name, { columnWidth: number("defaultColWidth", null), rowPoints: number("defaultRowHeight", null), rowsFixed: /\scustomHeight="(?:1|true)"/.test(format),
      fromRight: /<(?:\w+:)?sheetView\b[^>]*\srightToLeft="(?:1|true)"/.test(start), stays: staysOf(start) });
  }
  return formats;
}

// readBook reads an Excel or CSV file with SheetJS, or null when it can't be read as one. An Excel file must be a
// ZIP package: SheetJS would draw any other bytes as words in a sheet, where a person expects to be told the file
// can't be shown (a cut-off or a random-byte .xlsx file).
export function readBook(XLSX, data, csv) {
  const bytes = new Uint8Array(data);
  if (!csv && !(bytes[0] === 0x50 && bytes[1] === 0x4b)) return null;
  // Stubs keep a formula cell whose file holds no value, its formula shown with nothing in the cell;
  // cellStyles keeps the file's column widths and row heights, and bookFiles its parts for sheetFormats.
  const read = (cellStyles) => XLSX.read(bytes, { type: "array", dense: true, cellFormula: true, sheetStubs: true, cellStyles, cellNF: true, bookFiles: !csv, raw: csv });
  try {
    if (csv || hasStyles(bytes)) return read(true);
    const book = read(false);
    // One whose styles are in a part of another name is read as any.
    if (book.Directory?.style) return read(true);
    for (const [name, part] of sheetParts(book)) if (book.Sheets[name]) keepSizes(book.Sheets[name], partText(book, part));
    return book;
  } catch {
    return null;
  }
}

/** The least an Excel file has for it to be read apart from the page: what a smaller one holds the page for is less than the reader takes to begin and to hand it over. */
const LARGE_BYTES = 2 << 20;

/**
 * A workbook, or null where it can't be read as one: as readBook has it, a large Excel file's read apart from the page
 * (light-sheet-worker.js), which goes on meanwhile. Its cells have their formats already (`marked`), as `region` writes them.
 */
export async function bookOf(XLSX, data, csv, region) {
  const bytes = new Uint8Array(data);
  if (csv || bytes.length < LARGE_BYTES) return readBook(XLSX, bytes, csv);
  return readApart(bytes, region).catch(() => readBook(XLSX, bytes, csv));
}

async function readApart(bytes, region) {
  const at = new URL("./", import.meta.url).href;
  const address = `${at}light-sheet-worker.js`;
  // A page of another origin than the files', or of none, as a preview's frame, may start one by a script of its own making alone.
  const own = new URL(at).origin === self.origin;
  const script = own ? address : URL.createObjectURL(new Blob([`importScripts(${JSON.stringify(address)})`], { type: "text/javascript" }));
  const worker = new Worker(script);
  try {
    return await new Promise((done, fail) => {
      let book = null;
      worker.onerror = () => fail(new Error("the workbook's reader stopped"));
      worker.onmessage = ({ data }) => {
        if (data.kind === "broke") fail(new Error(data.why));
        else if (data.kind === "unreadable") done(null);
        else if (data.kind === "book") book = data.book;
        else if (data.kind === "rows") data.rows.forEach((row, r) => (book.Sheets[data.name]["!data"][data.from + r] = row));
        else done(Object.assign(book, { marked: book.SheetNames }));
      };
      worker.postMessage({ bytes, region, at });
    });
  } finally {
    worker.terminate();
    if (!own) URL.revokeObjectURL(script);
  }
}

/**
 * Whether a workbook has a part of styles, by its parts' names at the ZIP's end. For one that has none, as a program may
 * write it, SheetJS asked for its styles fails, and goes on, at every cell: a sheet of a million took half a minute.
 */
function hasStyles(bytes) {
  const at = (from, size) => bytes.subarray(from, from + size).reduceRight((sum, byte) => sum * 256 + byte, 0);
  for (let end = bytes.length - 22; end >= 0 && end > bytes.length - 66_000; end -= 1) {
    if (at(end, 4) !== 0x06054b50) continue;
    const [size, from] = [at(end + 12, 4), at(end + 16, 4)];
    return from + size > end || /style/iu.test(new TextDecoder("latin1").decode(bytes.subarray(from, from + size)));
  }
  return true;
}

/** Gives a sheet read without its styles the widths and heights its part (xml) says, and what it hides, as SheetJS keeps them. */
function keepSizes(sheet, xml) {
  const value = (tag, name) => tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1];
  const hides = (tag) => /^(?:1|true)$/.test(value(tag, "hidden") ?? "");
  const [columns, rows] = [[], []];
  const cells = xml.search(/<(?:\w+:)?sheetData\b/);
  for (const [tag] of xml.slice(0, Math.max(0, cells)).matchAll(/<(?:\w+:)?col\b[^>]*>/g)) {
    const width = Number(value(tag, "width") ?? NaN);
    for (let c = Number(value(tag, "min")) - 1; c < Number(value(tag, "max")); c += 1) columns[c] = { ...(width >= 0 ? { width } : {}), ...(hides(tag) ? { hidden: true } : {}) };
  }
  let next = 0;
  for (const [tag] of xml.matchAll(/<(?:\w+:)?row\b[^>]*>/g)) {
    const r = Number(value(tag, "r") ?? next + 1) - 1;
    next = r + 1;
    const points = parseFloat(value(tag, "ht") ?? "");
    if (points || hides(tag)) rows[r] = { ...(points ? { hpt: points } : {}), ...(hides(tag) ? { hidden: true } : {}) };
  }
  if (columns.length) sheet["!cols"] = columns;
  if (rows.length) sheet["!rows"] = rows;
}

// showUnreadable puts the notice of a sheet that can't be drawn in its grid, in an embed and the preview window
// alike, in any theme: on #f7f7f8, a red ⚠ 32% down, the words 46% down and the reason under them, each sized and
// placed from the grid's shorter side (light.css .grid.unreadable).
export function showUnreadable(grid, say) {
  const line = (className, text) => Object.assign(document.createElement("p"), { className, textContent: text });
  // In its text form (U+FE0E), so a phone draws it in the notice's red rather than as a yellow emoji.
  const mark = line("mark", "⚠\uFE0E");
  mark.setAttribute("aria-hidden", "true");
  grid.replaceChildren(mark, line("title", say.unreadable), line("why", say.unreadableWhy));
  grid.classList.add("unreadable");
}
