// Runs a Craft app's web build (ui/vendor: WordCraft, GridCraft and
// DeckCraft, MIT OR Apache-2.0) on this page's own canvas in the apps'
// "page host" mode: with data-host="page" on its canvas the app talks to the
// page in DOM events on that canvas — it says <app>:ready, <app>:save,
// <app>:dirty and <app>:failed, and the page hands it a file with
// <app>:open. That needs no frame of the app's own: the Craft apps' other way
// (their page in a frame of the host's, ?host=parent) never connects where
// the frames have no origin, as an app's frame in Leafen has none (tried
// 2026-11-29: no ready in 15 seconds). The WebAssembly is kept gzip-compressed
// in the package and unpacked here as it arrives.

import { readFont } from "./cff-font.js";
import { readWorkbook, weighFromWorkbook } from "./pdf-cells.js";
import { withEmbeddedLetters, withLetterFonts } from "./pdf-fonts.js";

const vendor = new URL("./vendor/", import.meta.url);

/**
 * The engine for each format: its build, as ui/vendor holds it, and the
 * Hangul fonts it is handed — the word processor and the presentations carry
 * no Hangul for a document's text (its glyphs drew as boxes), the
 * spreadsheet does. The word processor takes WOFF2, the Hangul app's copy of
 * Noto Sans KR (ui/fonts, which the executable keeps once), a sixth of the
 * presentations' size; the presentations take only TrueType or OpenType, the
 * published OpenType files (ui/vendor/noto-sans-kr-2.004, kept compressed).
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
  docx: { app: "wordcraft", version: "0.19.1", build: "9be594f245719563",
    hangul: ["fonts/NotoSansKR-Regular.woff2", "fonts/NotoSansKR-Bold.woff2"] },
  xlsx: { app: "gridcraft", version: "0.20.0", build: "acb53b913f21dfef", hangul: [], printable: printableSheet },
  pptx: { app: "deckcraft", version: "0.20.0", build: "be77e323bcc52491",
    hangul: ["vendor/noto-sans-kr-2.004/NotoSansKR-Regular.otf.gz", "vendor/noto-sans-kr-2.004/NotoSansKR-Bold.otf.gz"] },
};

/**
 * The fonts the spreadsheet's PDF embeds, in the order a letter looks for
 * itself in them, each its regular and its bold face: the presentations'
 * Noto Sans KR (Hangul, kana, han characters, Cyrillic and much of Greek),
 * then Noto Sans (Latin, Greek and Cyrillic whole), Noto Sans Thai and Noto
 * Sans Devanagari.
 */
const sheetFaces = [
  ["noto-sans-kr-2.004/NotoSansKR-Regular.otf.gz", "noto-sans-kr-2.004/NotoSansKR-Bold.otf.gz"],
  ["noto-sans-2.015/NotoSans-Regular.otf.gz", "noto-sans-2.015/NotoSans-Bold.otf.gz"],
  ["noto-sans-thai-2.002/NotoSansThai-Regular.otf.gz", "noto-sans-thai-2.002/NotoSansThai-Bold.otf.gz"],
  ["noto-sans-devanagari-2.007/NotoSansDevanagari-Regular.otf.gz", "noto-sans-devanagari-2.007/NotoSansDevanagari-Bold.otf.gz"],
];

/** The fonts read, each the first time a print needs it (and again after a read that failed). */
const sheetFonts = new Map();

/** A face of ui/vendor, read; null where it can't be. */
function sheetFont(file) {
  if (!sheetFonts.has(file)) {
    sheetFonts.set(file, unpacked(file, "font/otf")
      .then((answer) => answer.arrayBuffer()).then((buffer) => readFont(new Uint8Array(buffer))));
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
  const fonts = await Promise.all(sheetFaces.map(([regular]) => sheetFont(regular)));
  if (!fonts[0]) return withLetterFonts(pdf);
  return withEmbeddedLetters(pdf, fonts, async (pages) => {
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

/** Whether the browser can draw an engine at all: each needs WebGPU or WebGL2. */
export function canDraw() {
  if (navigator.gpu) return true;
  try {
    return Boolean(document.createElement("canvas").getContext("webgl2"));
  } catch {
    return false;
  }
}

/** Starts reading an engine's Hangul fonts, as base64 the engine takes them in. */
export function readHangulFonts(engine) {
  return Promise.all(engine.hangul.map(async (path) => {
    const answer = path.endsWith(".gz") ? await unpacked(path.replace(/^vendor\//u, ""), "font/otf")
      : await fetch(new URL(`./${path}`, import.meta.url));
    if (!answer.ok) throw new Error(`couldn't load ${path}: ${answer.status}`);
    const bytes = new Uint8Array(await answer.arrayBuffer());
    let binary = "";
    for (let at = 0; at < bytes.length; at += 0x8000) binary += String.fromCharCode(...bytes.subarray(at, at + 0x8000));
    return { name: path.split("/").at(-1).replace(/\.gz$/u, ""), data: btoa(binary) };
  }));
}

/**
 * Hands the engine the fonts read: the word processor takes them as a method
 * of its control channel, the presentations as a command. A font it refuses
 * leaves its text as it was.
 */
export async function addFonts(control, fonts) {
  for (const font of fonts) {
    await control.request("font.add", font).catch(() => control.execute("font.add", { data: font.data })).catch(() => undefined);
  }
}

/** A file of ui/vendor kept gzip-compressed, as a response unpacked as it arrives. */
export async function unpacked(path, type) {
  const answer = await fetch(new URL(path, vendor));
  if (!answer.ok || !answer.body) throw new Error(`couldn't load ${path}: ${answer.status}`);
  return new Response(answer.body.pipeThrough(new DecompressionStream("gzip")), { headers: { "Content-Type": type } });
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
  const { app, version, build } = engine;
  canvas.id = `${app}_canvas`;
  canvas.dataset.host = "page";
  for (const kind of ["ready", "save", "dirty", "failed"]) {
    canvas.addEventListener(`${app}:${kind}`, (event) => on[kind]?.(event.detail ?? {}));
  }
  if (on.print) printedHere(on.print);
  const folder = `${app}-web-${version}/`;
  const glue = await import(new URL(`${folder}${app}-web-${build}.js`, vendor).href);
  await glue.default({ module_or_path: unpacked(`${folder}${app}-web-${build}_bg.wasm.gz`, "application/wasm") });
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
    if (documents.some((document) => document.path === name || document.title === name)) return;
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
