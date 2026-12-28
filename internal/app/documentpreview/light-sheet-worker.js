// Reads a large workbook apart from the page (light-sheet-book.js bookOf), which goes on meanwhile: SheetJS's reading of
// it, and each cell's format, are one piece of work of seconds each. What it made of the file goes to the page a few
// rows at a time, so that taking it in is no long piece of work there either. A plain script, which a page with no origin
// of its own may start by one of its own making; `at` is the address of the light view's files.
/** How many cells go to the page at a time. */
const CELLS_AT_ONCE = 8_000;

/** Of a cell, what the page draws and reads: SheetJS keeps words that are written in several forms, and the fill. */
function drawn(cell) {
  const kept = { t: cell.t, v: cell.v };
  for (const part of ["w", "f", "F", "xf"]) if (cell[part] !== undefined) kept[part] = cell[part];
  return kept;
}

// What breaks is said, for the page to read it itself: an asynchronous failure isn't an error of the worker's.
onmessage = ({ data }) => void read(data).catch((error) => postMessage({ kind: "broke", why: String(error) }));

async function read({ bytes, region, at }) {
  importScripts(new URL("vendor/xlsx-0.20.3/xlsx.full.min.js", at).href);
  const { XLSX } = globalThis;
  const [{ markFormats, partText }, { readBook, sheetParts }, { partBytes, tailOf }] = await Promise.all(["light-looks.js", "light-sheet-book.js", "light-sheet-parts.js"].map((name) => import(new URL(name, at).href)));
  const book = readBook(XLSX, bytes, false);
  if (!book) return postMessage({ kind: "unreadable" });
  const parts = sheetParts(book);
  // Of the file's parts, those the page reads of a book: the small ones, what stands over the sheets, and of each sheet's
  // its head and what comes after its cells.
  const sheets = new Set(parts.values());
  const files = {};
  for (const [path, file] of Object.entries(book.files ?? {})) {
    if (!file.content) continue;
    if (sheets.has(path)) files[path] = { content: new TextEncoder().encode(partText(book, path, 8192)), tail: tailOf(partBytes(book, path)) };
    else if (/\.rels$|styles|workbook\.xml$|^xl\/(?:drawings|charts|diagrams|media|theme|comments|threadedComments|persons)/iu.test(path) || path === String(book.Directory?.style ?? "").replace(/^\//u, "")) files[path] = { content: Uint8Array.from(file.content) };
  }
  const { SheetNames, Workbook, Styles, Themes, SSF, Directory } = book;
  const bare = Object.fromEntries(Object.entries(book.Sheets).map(([name, sheet]) => [name, { ...sheet, ...(sheet["!data"] ? { "!data": [] } : {}) }]));
  postMessage({ kind: "book", book: { SheetNames, Workbook, Styles: { Fonts: Styles?.Fonts?.slice(0, 1), CellXf: Styles?.CellXf }, Themes, SSF, Directory, files, Sheets: bare } });
  for (const name of SheetNames) {
    const data = book.Sheets[name]?.["!data"];
    if (!data) continue;
    markFormats(XLSX, data, partText(book, parts.get(name) ?? ""), book, region);
    for (let from = 0; from < data.length;) {
      const rows = [];
      let cells = 0;
      for (; from + rows.length < data.length && cells < CELLS_AT_ONCE; cells += rows.at(-1)?.length || 1) {
        rows.push(data[from + rows.length]?.map(drawn));
      }
      postMessage({ kind: "rows", name, from, rows });
      from += rows.length;
    }
    delete book.Sheets[name];
  }
  postMessage({ kind: "whole" });
}
