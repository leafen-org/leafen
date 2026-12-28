// What the light view (light.js) draws each kind of file with — docx-preview
// and JSZip, SheetJS, pptx-renderer (vendor/) —, loaded once however often it
// is asked for, and ahead of the drawing where a page knows the kind before
// the file has come (office-web's firstLook.ts): this module imports nothing,
// so that what it loads is asked for at once, ahead of what else the page
// asks for meanwhile (fetchPriority), with the light view's own modules.

const vendor = new URL("./vendor/", import.meta.url);

// script loads an engine that sets a global, as a classic script: once, and
// anew after a load that failed. Those asked for together come together and
// run in the order they were asked for, as one may need the one before.
const scripts = new Map();
export function script(path) {
  if (!scripts.has(path)) {
    scripts.set(path, new Promise((resolve, reject) => {
      const element = document.createElement("script");
      element.src = new URL(path, vendor).href;
      element.async = false;
      element.fetchPriority = "high";
      element.onload = resolve;
      element.onerror = () => (scripts.delete(path), reject(new Error(`couldn't load ${path}`)));
      document.head.append(element);
    }));
  }
  return scripts.get(path);
}

// How a file the page keeps apart from the browser's cache is read, where it keeps any (office-web's read.ts): the
// browser holds on to scripts, but lets go of the calculator's engine (light-sheet-formulas.js) in a busy hour.
let readKept = null;
export function readFilesWith(read) {
  readKept = read;
}

/** A file's bytes by the page's own reading; null where the page has none, or it can't be had so. */
export async function bytesKept(href) {
  const answer = await readKept?.(href).catch(() => null);
  return answer?.ok ? answer.arrayBuffer().catch(() => null) : null;
}

// The light view's modules light.js imports, and those they import: asked for
// together, not each once the one importing it has come. A sheet's view, which
// light.js imports for a sheet only, comes for a sheet, and what cuts a document's pages for a document, and what
// opens and prints a deck for a deck.
const modules = ["light.js", "light-hangul.js", "light-fonts.js", "light-serif.js", "light-linked.js"];
const pageModules = ["light-pages.js", "light-page-heads.js", "light-latin.js", "light-direction.js", "light-letters.js", "light-lines.js", "light-notes.js", "light-tables.js", "light-table-look.js", "light-cell-looks.js"];
const sheetModules = ["light-sheet.js", "light-sheet-grid.js", "light-sheet-rows.js", "light-looks.js", "light-number-words.js", "light-sheet-book.js", "light-sheet-tools.js", "light-words.js",
  "light-sheet-cell.js", "light-sheet-parts.js"];
const moreModules = ["light-sheet-more.js", "light-sheet-drawing.js", "light-sheet-rules.js", "light-sheet-notes.js", "light-sheet-icons.js", "light-sheet-sparks.js", "light-sheet-chart.js", "light-formula-refs.js"];
const deckModules = ["light-deck.js", "light-deck-boxes.js", "light-deck-faces.js", "light-deck-words.js", "light-crops.js", "light-deck-paper.js"];
const preloaded = new Set();
const preload = (href) => document.head.append(Object.assign(document.createElement("link"), { rel: "modulepreload", href, fetchPriority: "high" }));
function preloadModules(names) {
  for (const name of names) {
    if (preloaded.has(name)) continue;
    preloaded.add(name);
    preload(new URL(name, import.meta.url).href);
  }
}

/** What draws a sheet's charts, pictures and rules (light-sheet-more.js), asked for with all it imports. */
export function readyMore() {
  preloadModules(moreModules);
  return import("./light-sheet-more.js");
}

// pptx-renderer, a module: asked for as the scripts are, ahead of the rest.
function deck() {
  const href = new URL(drawers.pptx[0], vendor).href;
  preload(href);
  return import(href);
}

// What draws each kind, by the path its script or module is at (vendor/).
const drawers = {
  docx: ["jszip-3.10.2/jszip.min.js", "docx-preview-0.4.1/docx-preview.min.js"],
  xlsx: ["xlsx-0.20.3/xlsx.full.min.js"],
  pptx: ["pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js"],
};

// readAheadFor has the browser keep the light view's files and what draws the
// kinds named, where files are chosen to be opened (office-web's read.ts
// readAhead): fetched when the browser has nothing else to do, and run by
// nothing until a file is drawn.
// A browser that reads nothing ahead by a link (WebKit: Safari, the Mac app's
// window) reads each by the page's own request instead, one after another, its
// bytes let go as they come: it keeps them (each well under the 10 MB it keeps
// an answer up to), and one it has comes from there, the server asked nothing.
export function readAheadFor(kinds = Object.keys(drawers)) {
  const files = [[new URL("light.css", import.meta.url).href, false]];
  for (const name of ["light-ready.js", ...modules, ...pageModules, ...sheetModules, ...moreModules, ...deckModules]) files.push([new URL(name, import.meta.url).href, true]);
  for (const kind of kinds) for (const path of drawers[kind] ?? []) files.push([new URL(path, vendor).href, path.endsWith(".es.js")]);
  if (document.createElement("link").relList?.supports?.("prefetch")) {
    for (const [href, cors] of files) document.head.append(Object.assign(document.createElement("link"), { rel: "prefetch", href, ...(cors ? { crossOrigin: "anonymous" } : {}) }));
    return;
  }
  const after = async () => {
    const [href] = files.shift() ?? [];
    if (!href) return;
    try {
      const reader = (await fetch(href, { cache: "force-cache", credentials: "same-origin" })).body?.getReader();
      while (reader && !(await reader.read()).done);
    } catch {
      // It comes as a file is drawn.
    }
    return after();
  };
  void after();
}

// readyFor loads what draws a kind of file ahead of its drawing; nothing it
// can't load is said, as its drawing says it. What draws the kind is asked for
// first, the light view's modules after: the drawer is by far the largest, and
// a browser that may have only six requests out at once to a server (HTTP/1.1)
// starts those waiting in the order they were asked for.
export function readyFor(ext) {
  const ready = ext === "docx" ? Promise.all(drawers.docx.map(script))
    : ext === "xlsx" || ext === "csv" ? script(drawers.xlsx[0])
    : ext === "pptx" ? deck() : Promise.resolve();
  preloadModules([...modules, ...(ext === "xlsx" || ext === "csv" ? sheetModules : ext === "docx" ? pageModules : ext === "pptx" ? deckModules : [])]);
  return ready.then(() => undefined, () => undefined);
}
