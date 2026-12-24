// Runs a Craft app's web build (ui/vendor: WordCraft, GridCraft and
// DeckCraft, MIT OR Apache-2.0) on this page's own canvas in the apps'
// "page host" mode: with data-host="page" on its canvas the app talks to the
// page in DOM events on that canvas — it says <app>:ready, <app>:save,
// <app>:dirty and <app>:failed, and the page hands it a file with
// <app>:open. That needs no frame of the app's own: the Craft apps' other way
// (their page in a frame of the host's, ?host=parent) never connects where
// the frames have no origin, as an app's frame in Leafen has none (tried
// 2026-11-29: no ready in 15 seconds). The WebAssembly is kept
// zstd-compressed in the package, and the server sends it so to a browser
// that unpacks zstd as it arrives, and unpacked to one that doesn't
// (internal/keptzstd).

import { givePastes } from "./pasting.js";
import { keepWritingFromEngine } from "./writing-kept.js";
import { drawAfterCommands, drawBetweenLetterAndKey } from "./late-keys.js";
import { keepAltFromEngines } from "./alt-keys.js";
import { keepLetterInBox } from "./letter-kept.js";
import { noCommunityButton } from "./outside.js";
import { readFont } from "./cff-font.js";
import { linksAhead, readAheadOnce, readThrough, unpacked, vendor } from "./engine-files.js";
import { drawWritten, readForWords, readOwnAhead } from "./font-files.js";
import { fontsAhead } from "./fonts.js";
import { hearWriting } from "./written-letters.js";
import { readWorkbook, weighFromWorkbook, weighRichRuns } from "./pdf-cells.js";
import { withEmbeddedLetters, withLetterFonts } from "./pdf-fonts.js";
import { shapingAhead } from "./pdf-shaping.js";

export { readFilesWith } from "./engine-files.js";
export { addFonts, readFonts, readFontsAsTheyCome } from "./font-files.js";

/**
 * The engine for each format: its build, as ui/vendor holds it. The word
 * processor and the presentations carry no Hangul for a document's text (its
 * glyphs drew as boxes) and few of the fonts Office files are written in, and
 * are handed what a file needs of them (fonts.js), TrueType and OpenType as
 * published; the spreadsheet has Hangul and takes only the faces as wide as
 * the Office fonts its cells name, which its web build has none of.
 * The PDF the spreadsheet prints sets every letter outside its standard
 * fonts in one font it doesn't embed, without Hangul and much else; before
 * Leafen prints it, it gets the part of the presentations' Noto Sans KR its
 * text draws, embedded, and of Noto Sans, Noto Sans Thai and Noto Sans
 * Devanagari for the letters that lacks (ui/vendor, kept compressed), and
 * fonts that have the rest where there are such (`printable`, pdf-fonts.js),
 * a bold cell's in the bold faces and an italic one's slanted; the other two
 * embed the fonts they were handed.
 */
export const engines = {
  docx: { app: "wordcraft", version: "0.21.0", build: "5655c4ed318eee5e" },
  xlsx: { app: "gridcraft", version: "0.20.0", build: "1bd1af4067a6ee56", printable: printableSheet },
  pptx: { app: "deckcraft", version: "0.20.0", build: "d2759f88871dba81" },
};

/**
 * The fonts the spreadsheet's PDF embeds, in the order a letter looks for
 * itself in them, each its regular and its bold face: the presentations'
 * Noto Sans KR (Hangul, kana, han characters, Cyrillic and much of Greek),
 * then Noto Sans (Latin, Greek and Cyrillic whole), Noto Sans Thai and Noto
 * Sans Devanagari.
 */
const sheetFaces = [
  ["noto-sans-kr-2.004/NotoSansKR-Regular.otf", "noto-sans-kr-2.004/NotoSansKR-Bold.otf"],
  ["noto-sans-2.015/NotoSans-Regular.otf", "noto-sans-2.015/NotoSans-Bold.otf"],
  ["noto-sans-thai-2.002/NotoSansThai-Regular.otf", "noto-sans-thai-2.002/NotoSansThai-Bold.otf"],
  ["noto-sans-devanagari-2.007/NotoSansDevanagari-Regular.otf", "noto-sans-devanagari-2.007/NotoSansDevanagari-Bold.otf"],
];

/** The fonts read, each the first time a print needs it (and again after a read that failed). */
const sheetFonts = new Map();

/** A face of ui/vendor, read, with its file, which the print shapes Devanagari and Thai in (pdf-shaping.js); null where it can't be. */
function sheetFont(file) {
  if (!sheetFonts.has(file)) {
    sheetFonts.set(file, unpacked(file, "font/otf").then((answer) => answer.arrayBuffer()).then((buffer) => {
      const font = readFont(new Uint8Array(buffer));
      return font && Object.assign(font, { file: buffer });
    }));
  }
  return sheetFonts.get(file).catch(() => {
    sheetFonts.delete(file);
    return null;
  });
}

/**
 * The spreadsheet's PDF with its letters in fonts that have them: embedded
 * where a font has them, in its bold face where their cell is bold and
 * slanted where it is italic — which the cell's own standard-font text
 * tells, else `control`, the engine, from the workbook (pdf-cells.js). The
 * bold faces are read only for a print with a bold cell; a font that can't
 * be read leaves its letters to the next, and without Noto Sans KR the
 * letters keep the fonts of their language.
 */
async function printableSheet(pdf, control) {
  shapingAhead(pdf);
  const fonts = await Promise.all(sheetFaces.map(([regular]) => sheetFont(regular)));
  if (!fonts[0]) return withLetterFonts(pdf);
  return withEmbeddedLetters(pdf, fonts, async (pages) => {
    await weighRichRuns(pages, control).catch(() => undefined);
    const open = pages.map(({ styles }) => styles.includes(null));
    if (control && open.includes(true)) {
      const workbook = await readWorkbook(control, pages.length, open).catch(() => null);
      if (workbook) weighFromWorkbook(pages, workbook);
    }
    const styles = pages.map((page) => page.styles);
    const bold = styles.some((page) => page.some((style) => style?.bold));
    if (!bold && !styles.some((page) => page.some((style) => style?.italic))) return null;
    return { styles, bold: bold ? await Promise.all(sheetFaces.map(([, face], index) => (fonts[index] ? sheetFont(face) : null))) : null };
  });
}

/**
 * Whether the browser can draw an engine at all: each needs WebGPU or WebGL2.
 * A browser may name WebGPU and give no adapter (no graphics it may use), which
 * draws nothing: it counts only with one.
 */
export async function canDraw() {
  if (navigator.gpu) {
    try {
      if (await navigator.gpu.requestAdapter()) return true;
    } catch {
      // As one without WebGPU.
    }
  }
  try {
    return Boolean(document.createElement("canvas").getContext("webgl2"));
  } catch {
    return false;
  }
}

/** The engines' formats, in the order they are read ahead where none is named: Word's files are the most opened. */
const aheadOrder = ["docx", "xlsx", "pptx"];

/**
 * Has the browser read, when it has nothing else to do, the fonts most files
 * in a language need, and the engines of the formats `kinds` names (all of
 * them where it names none, the first first), and keep them: the first file
 * opened then starts as fast as one opened again. An engine is read once a
 * version — its address names its build, and the browser keeps it for good —:
 * one the browser has is not read again. Nothing is read on a line that saves
 * data or is slow (a phone's), where the editor reads its engine as a file
 * opens. Each comes after the one before, so the line stays free for what the
 * page asks meanwhile, and goes on while the person opens a file. A browser
 * that reads nothing ahead by a link (WebKit: Safari, the Mac app's window)
 * reads the fonts by the page's own request instead, one after another; not
 * the engines, which it would read for nothing: it keeps no answer larger
 * than 10 MB, and each engine is several times that.
 */
export function readAhead(language, kinds = aheadOrder) {
  const line = navigator.connection;
  if (line?.saveData || /2g|3g/u.test(line?.effectiveType ?? "")) return;
  const fonts = fontsAhead(language).map((file) => new URL(file, vendor).href);
  if (!linksAhead()) {
    const after = () => {
      const font = fonts.shift();
      if (font) void readThrough(font).then(after);
    };
    return after();
  }
  for (const font of fonts) void readAheadOnce(font);
  const addresses = [...new Set([...kinds, ...aheadOrder])].filter((kind) => engines[kind]).map((kind) => engineAddress(engines[kind]));
  const next = async () => {
    const address = addresses.shift();
    if (!address) return;
    await readAheadOnce(address);
    next();
  };
  void next();
}

/** Where a format's engine's WebAssembly is read: the package keeps it compressed beside that name. */
const wasmPath = ({ app, version, build }) => `${app}-web-${version}/${app}-web-${build}_bg.wasm`;
const engineAddress = (engine) => new URL(wasmPath(engine), vendor).href;

/** Each engine's code and WebAssembly as they come and are compiled, from the first time they are asked for. */
const prepared = new Map();

/**
 * Fetches a format's engine and compiles it, once, ahead of its start: a
 * page that knows which it will run asks for it while it still opens the
 * file, so that the tens of megabytes come, and are compiled, meanwhile.
 * Answers the module (the glue), the compiled WebAssembly, and `listen`,
 * which tells a listener the bytes come and there are so far and as they
 * come, till the answer it gives is called. A WebAssembly that doesn't come
 * whole or doesn't compile — the browser kept a copy cut short — is fetched
 * once more past the browser's copy. One that failed is fetched anew by the
 * next to ask.
 */
export function prepareEngine(engine) {
  const { app, version, build } = engine;
  const had = prepared.get(app);
  if (had) return had;
  const heard = { come: 0, there: 0, to: new Set() };
  const tell = () => heard.to.forEach((to) => to(heard.come, heard.there));
  const counted = { there: (bytes) => ((heard.there += bytes), tell()), come: (bytes) => ((heard.come += bytes), tell()) };
  const compile = (init) => WebAssembly.compileStreaming(unpacked(wasmPath(engine), "application/wasm", counted, init));
  const ready = {
    glue: import(new URL(`${app}-web-${version}/${app}-web-${build}.js`, vendor).href),
    module: compile().catch(() => {
      heard.come = heard.there = 0;
      return compile({ cache: "reload" });
    }),
    listen: (to) => {
      heard.to.add(to);
      if (heard.come || heard.there) to(heard.come, heard.there);
      return () => heard.to.delete(to);
    },
  };
  Promise.all([ready.glue, ready.module]).catch(() => prepared.delete(app));
  prepared.set(app, ready);
  return ready;
}

/**
 * Starts a format's engine on canvas, each of its events going to the
 * handler of that name in `on` with the event's details, and what it prints
 * to on.print (printedHere). The handlers are in place before the module
 * starts, as the app says it is ready while it is still starting. Settles
 * once the module runs, with the app's own control calls (window.<app>:
 * request, execute, commands …).
 */
export async function startEngine(engine, canvas, on) {
  const { app } = engine;
  canvas.id = `${app}_canvas`;
  canvas.dataset.host = "page";
  for (const kind of ["ready", "save", "dirty", "failed"]) {
    canvas.addEventListener(`${app}:${kind}`, (event) => on[kind]?.(event.detail ?? {}));
  }
  // A letter written that none of the file's fonts has is drawn once a font that has it came. The spreadsheet has its own.
  if (app !== "gridcraft") {
    canvas.addEventListener(`${app}:ready`, () => {
      const control = globalThis[app];
      hearWriting(control, () => globalThis[app], (words) => void drawWritten(control, words).catch(() => undefined), readForWords);
    }, { once: true });
  }
  if (on.print) printedHere(on.print);
  // Starting, it doesn't take the keys from what the person writes in on the page meanwhile.
  keepWritingFromEngine(canvas);
  // Alt doesn't have it wait for a ribbon's key tips, nor write a character with a number of the row above the letters.
  keepAltFromEngines();
  // Nor does it empty its box under a letter being put together, and a key that ends a letter comes after it.
  keepLetterInBox(canvas);
  drawBetweenLetterAndKey(app);
  canvas.addEventListener(`${app}:ready`, () => queueMicrotask(() => drawAfterCommands(app)), { once: true });
  // Nor does it draw its button to the makers' community, which goes nowhere here.
  noCommunityButton(app);
  // The engine is tens of megabytes: how much of it has come is told (on.coming: come, there), for one who waits and
  // for whoever gives up on an engine that doesn't start, who can't tell that from a slow line otherwise.
  const { glue, module, listen } = prepareEngine(engine);
  if (on.coming) listen(on.coming);
  await (await glue).default({ module_or_path: module });
  givePastes(app, canvas);
  return globalThis[app];
}

/**
 * Hands `print` the PDF an engine prints. The word processor's and the
 * spreadsheet's Print, and the spreadsheet's Cmd+P, make the document a PDF
 * and load it in a hidden frame of this page to print it there; an app's
 * frame may open no print dialog, so nothing showed. The PDF a hidden frame
 * is about to load goes to `print` instead (Leafen prints it, as the
 * presentations' Print, which hands its PDF over as an export), and the
 * frame stays empty. A PDF made for anything else (an address, not a frame's
 * page) goes on as it was.
 */
function printedHere(print) {
  const pdfs = new Map();
  const make = URL.createObjectURL;
  URL.createObjectURL = function createObjectURL(object) {
    const address = make.call(URL, object);
    if (object instanceof Blob && object.type === "application/pdf") pdfs.set(address, object);
    return address;
  };
  const revoke = URL.revokeObjectURL;
  URL.revokeObjectURL = function revokeObjectURL(address) {
    pdfs.delete(String(address));
    return revoke.call(URL, address);
  };
  const source = Object.getOwnPropertyDescriptor(HTMLIFrameElement.prototype, "src");
  Object.defineProperty(HTMLIFrameElement.prototype, "src", {
    configurable: true,
    enumerable: source.enumerable,
    get() { return source.get.call(this); },
    set(value) {
      const pdf = pdfs.get(String(value));
      if (!pdf) return source.set.call(this, value);
      pdfs.delete(String(value));
      pdf.arrayBuffer().then(print, () => print(null));
    },
  });
}

/**
 * Waits until the engine lists the file it was handed as open; fails once it
 * can't. An engine reads a file whole between two answers of its control
 * channel, so a file it goes on answering about without listing it is one it
 * couldn't read (a damaged one, which it doesn't say), as is one it shows a
 * message instead of. While it asks something (a dialog, such as for a
 * password) and in any case, it fails after a minute.
 */
export async function opened(control, name) {
  let missed = 0, since = 0;
  for (const until = performance.now() + 60_000; performance.now() < until;) {
    const { documents = [], message, dialog } = await control.uiInspect();
    if (documents.some((document) => document.path === name || document.title === name)) return readOwnAhead();
    if (message && !dialog) break;
    if (!dialog) {
      missed += 1;
      since ||= performance.now();
      if (missed >= 20 && performance.now() - since >= 3_000) break;
    }
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw new Error("the editor couldn't open the file");
}

/** Hands the engine on canvas a file to open, once it said it is ready. */
export function openFile(engine, canvas, name, bytes) {
  canvas.dispatchEvent(new CustomEvent(`${engine.app}:open`, { detail: { name, bytes } }));
}
