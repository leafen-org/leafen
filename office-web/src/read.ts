// Reading a file without editing it: a Hangul file's pages drawn by rhwp's
// core from the Hangul Documents app, a Word, Excel or PowerPoint file in the
// Office Editor package's light view. The one module both the office's
// screens and the drive's preview draw with — the build gives it at
// /office/read.js — so what a file someone else uploaded may draw on a page
// of the server's own origin is judged in one place (svgOf).
import { mendPackage, mendQuietFiles, watchPackage } from "@leafen/shared-web/packageFiles";
import { readEngineFile } from "@leafen/shared-web/engineFiles";
import { dressSheets } from "./sheetLooks";
import { forgetRead, readOnce } from "./readOnce";

/** rhwp's version as the Hangul Documents app carries it. */
export const RHWP_VERSION = "0.9.2";

/** A file of a package's vendor folder, at the address the server gives the package. */
export const vendor = (base: string, path: string) => new URL(`${base}vendor/${path}`, window.location.origin).href;

/** Another address of the same files of a package's (internal/drive/engine.go), where this page read none yet. */
const again = (base: string) => `${base.slice(0, -1)}.again/`;
// Where a package's files are read from in this page once something of them broke (withPackage).
const elsewhere = new Map<string, string>();

/**
 * Does something with a package's files, at the address `run` is given.
 * Where it fails by a file this browser kept cut short, that is fetched
 * anew, for the pages after this one too, and it is done again: a module
 * that broke stays broken for as long as the page does, however whole its
 * file has come since, so the package's are read at the files' other address
 * from then on. The page isn't loaded again for it: it may be the drive's,
 * or one being edited in.
 */
async function withPackage<Done>(base: string, run: (from: string) => Promise<Done>): Promise<Done> {
  watchPackage(base);
  const from = elsewhere.get(base);
  try {
    return await run(from ?? base);
  } catch (error) {
    // Two that break together are mended by the first of them.
    if (from || !((await mendPackage(base)) || elsewhere.has(base))) throw error;
    forgetRead(base);
    elsewhere.set(base, again(base));
    return run(again(base));
  }
}

export type HangulFile = { pageCount: () => number; renderPageSvg: (page: number) => string; renderPageToCanvas: (page: number, canvas: HTMLCanvasElement, scale: number) => void };

type Rhwp = { HwpDocument: new (bytes: Uint8Array) => HangulFile };

// rhwp's core, by the package's address: its code and its WebAssembly compiled once, however many files it reads.
const cores = new Map<string, Promise<Rhwp>>();

/**
 * rhwp's core, come and compiled: once, and anew after it failed. Asked for
 * as soon as the page knows where the package is (begin.ts), it comes while
 * the file does.
 */
function core(base: string): Promise<Rhwp> {
  const had = cores.get(base);
  if (had) return had;
  const coming = withPackage(base, async (from) => {
    const rhwp = (await import(/* @vite-ignore */ vendor(from, `rhwp-core-${RHWP_VERSION}/rhwp.js`))) as Rhwp & {
      default: (options: { module_or_path: string | Response | Promise<Response> }) => Promise<unknown>;
    };
    // Its WebAssembly is no module of the page's: whole again, it is read where it was — the
    // studio's own, which the editor's studio asks for meanwhile and has from the same request.
    await rhwp.default({ module_or_path: readOnce(vendor(base, `rhwp-studio-${RHWP_VERSION}/assets/rhwp_bg.wasm`)) });
    return rhwp;
  });
  cores.set(base, coming);
  void coming.catch(() => cores.delete(base));
  return coming;
}

/** Has rhwp's core come and compile while a Hangul file still comes, to draw it the moment it has. */
export function readyHangul(base: string): void {
  void core(base).catch(() => undefined);
}

/** A Hangul file read by rhwp's core. */
export async function hangulFile(base: string, bytes: Uint8Array): Promise<HangulFile> {
  const context = document.createElement("canvas").getContext("2d")!;
  // rhwp lays text out by widths the page measures.
  (globalThis as unknown as { measureTextWidth: (font: string, text: string) => number }).measureTextWidth = (font, text) => {
    if (context.font !== font) context.font = font;
    return context.measureText(text).width;
  };
  const { HwpDocument } = await core(base);
  return new HwpDocument(bytes);
}

/** How the words over a page's canvas look — not at all —, said once for every page that reads them (the drive's preview too). */
function unpaintedWords() {
  if (document.getElementById("leafen-hwp-words")) return;
  const style = document.createElement("style");
  style.id = "leafen-hwp-words";
  style.textContent = ".hwp-words * { fill: transparent !important; stroke: transparent !important; } .hwp-words image { display: none; }";
  document.head.append(style);
}

/** Draws a file's pages to read, as they come near; answers how to draw them all, to print them. */
export async function readPages(base: string, bytes: Uint8Array, root: HTMLElement): Promise<() => void> {
  const doc = await hangulFile(base, bytes);
  unpaintedWords();
  const pages = Array.from({ length: doc.pageCount() }, (_, index) => {
    const page = document.createElement("div");
    page.className = "hwp-page";
    page.dataset.page = String(index);
    return page;
  });
  root.replaceChildren(...pages);
  // A page is drawn on a canvas, where the browser shapes each run of text as the studio does (rhwp's SVG
  // sets each letter apart, which breaks scripts whose letters join, such as Devanagari), and its SVG lies
  // over it without paint: its words to pick and copy, its links to follow.
  const draw = (page: HTMLElement) => {
    if (page.dataset.drawn) return;
    page.dataset.drawn = "1";
    const at = Number(page.dataset.page);
    const words = svgOf(doc.renderPageSvg(at));
    const canvas = document.createElement("canvas");
    // Sharp at the width it is shown at (up to the page's place, 820), on a screen of any density.
    const scale = Math.max(1, window.devicePixelRatio || 1) * Math.max(1, Math.min(820, page.clientWidth || 820) / 794);
    try {
      doc.renderPageToCanvas(at, canvas, scale);
    } catch {
      return page.replaceChildren(words);
    }
    // Both as wide as the page's place, as the SVG alone was, the canvas keeping its proportion.
    canvas.style.cssText = "display: block; width: 100%; height: auto;";
    words.classList.add("hwp-words");
    words.setAttribute("style", "position: absolute; top: 0; left: 0; width: 100%; height: 100%;");
    page.style.position = "relative";
    page.replaceChildren(canvas, words);
  };
  const near = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (entry.isIntersecting) draw(entry.target as HTMLElement);
    }
  }, { rootMargin: "1200px 0px" });
  for (const page of pages) near.observe(page);
  return () => pages.forEach(draw);
}

// What a page's drawing may hold, by what it is allowed rather than what is
// known to harm: nothing that runs, changes itself (animation) or reaches
// another address. Links go to the web or mail, pictures are the document's
// own bytes (data:), references stay within the drawing (#…).
const dropped = "script, foreignObject, animate, animateMotion, animateTransform, set, discard, iframe, object, embed, audio, video";
const linkAllowed = /^\s*(https?:|mailto:)/iu;
const pictureAllowed = /^\s*data:image\/(png|jpeg|gif|webp|bmp|svg\+xml);/iu;

/** rhwp's drawing of a page as SVG elements, kept to what the page may draw. */
export function svgOf(markup: string): Element {
  const parsed = new DOMParser().parseFromString(markup, "image/svg+xml");
  for (const element of parsed.querySelectorAll(dropped)) element.remove();
  for (const element of parsed.querySelectorAll("*")) {
    const name = element.localName.toLowerCase();
    for (const attribute of [...element.attributes]) {
      const key = attribute.localName.toLowerCase();
      const value = attribute.value;
      if (key.startsWith("on") || /javascript:|vbscript:/iu.test(value)) {
        element.removeAttribute(attribute.name);
      } else if (key === "href" || key === "src") {
        const fits = value.trim().startsWith("#") || (name === "a" && linkAllowed.test(value)) || (name === "image" && pictureAllowed.test(value));
        if (!fits) element.removeAttribute(attribute.name);
      } else if (key === "style" && /url\(\s*['"]?\s*(?!#|data:image\/)/iu.test(value)) {
        element.removeAttribute(attribute.name);
      }
    }
    if (name === "a") {
      element.setAttribute("target", "_blank");
      element.setAttribute("rel", "noopener noreferrer");
    }
  }
  const svg = document.importNode(parsed.documentElement, true);
  svg.removeAttribute("height");
  svg.setAttribute("width", "100%");
  return svg;
}

type Light = {
  lightWords: Record<"en" | "ko", Record<string, unknown>>;
  showLight: (kind: string, bytes: Uint8Array, say: Record<string, unknown>,
    where: { root: HTMLElement; tabs: HTMLElement; place: (text: string) => void; name: string; editorFonts?: boolean; changes?: boolean }) => Promise<void>;
};

/** The sheet put in the page, or in another's place, once it has come or failed. */
const worn = (sheet: HTMLLinkElement, put: () => void) => new Promise<void>((done) => {
  sheet.onload = sheet.onerror = () => done();
  put();
});

/**
 * Dresses the page for the light view, once, its style sheet whole before
 * anything is drawn with it: one this browser kept cut short fails nowhere,
 * and a workbook under half of it draws rows without end.
 */
async function dress(base: string): Promise<void> {
  watchPackage(base);
  if (document.querySelector(`link[data-light="${base}"]`)) return;
  const sheet = document.createElement("link");
  sheet.rel = "stylesheet";
  sheet.href = `${base}light.css`;
  sheet.dataset.light = base;
  await worn(sheet, () => document.head.append(sheet));
  if (!(await mendQuietFiles(base, (path) => path === `${base}light.css`))) return;
  const whole = sheet.cloneNode() as HTMLLinkElement;
  whole.href = `${again(base)}light.css`;
  await worn(whole, () => sheet.replaceWith(whole));
}

/**
 * What the light view draws each kind with, as the package's light-ready.js
 * names it (its `drawers`, under vendor/; a module for a deck, scripts else):
 * asked for beside light-ready.js rather than once it has come and named it —
 * a round trip sooner, ahead of what the page's own start asks the server for
 * meanwhile, where a browser has six requests out at once to it (HTTP/1.1).
 * light-ready.js loading the same address takes what came. A package that
 * draws with another leaves this unused, and loads its own as before.
 */
const drawers: Record<string, { paths: string[]; module?: true }> = {
  docx: { paths: ["jszip-3.10.2/jszip.min.js", "docx-preview-0.4.1/docx-preview.min.js"] },
  xlsx: { paths: ["xlsx-0.20.3/xlsx.full.min.js"] },
  pptx: { paths: ["pptx-renderer-1.4.0/aiden0z-pptx-renderer.browser.es.js"], module: true },
};
const drawersAsked = new Set<string>();

/** Asks for what the light view draws a kind with, at a package's address: once. */
function askDrawer(from: string, kind: string): void {
  const drawer = drawers[kind === "csv" ? "xlsx" : kind];
  for (const path of drawer?.paths ?? []) {
    const href = vendor(from, path);
    if (drawersAsked.has(href)) continue;
    drawersAsked.add(href);
    const link = Object.assign(document.createElement("link"), drawer.module ? { rel: "modulepreload", href } : { rel: "preload", as: "script", href });
    link.fetchPriority = "high";
    document.head.append(link);
  }
}

/**
 * Has what the light view draws a kind of file with loaded while the file
 * still comes: its style, its code and what it draws that kind with.
 */
export function readyLight(base: string, kind: string): void {
  void dress(base).catch(() => undefined);
  void withPackage(base, async (from) => {
    askDrawer(from, kind);
    // A package from the Office Editor 1.0.45 has what draws each kind in a module of its own, which imports nothing.
    const ready = import(/* @vite-ignore */ `${from}light-ready.js`) as Promise<{ readyFor?: (kind: string) => Promise<void> }>;
    await Promise.all([import(/* @vite-ignore */ `${from}light.js`), ready.then((module) => module.readyFor?.(kind), () => undefined)]);
  }).catch(() => undefined);
}

/** Has the light view read the editor's faces as the editor does, from what is kept of them here (a package from the Office Editor 1.0.84). */
const keptFaces = (from: string) => (import(/* @vite-ignore */ `${from}light-fonts.js`) as Promise<{ readFontFilesWith?: (read: typeof readEngineFile) => void }>)
  .then((faces) => faces.readFontFilesWith?.(readEngineFile), () => undefined);

/**
 * Draws the file to read with the package's light view — the one the
 * documents' Office Editor reads with where it doesn't edit — as the engines
 * have no way to open a file only to read. kind is docx, xlsx or pptx.
 */
export async function readInLight(base: string, kind: string, bytes: Uint8Array, name: string, language: string,
  root: HTMLElement, tabs: HTMLElement, { changes = false }: { changes?: boolean } = {}): Promise<void> {
  const dressed = dress(base);
  await withPackage(base, async (from) => {
    const light = (await import(/* @vite-ignore */ `${from}light.js`)) as Light;
    await Promise.all([dressed, keptFaces(from)]);
    const say = language.toLowerCase().startsWith("ko") ? light.lightWords.ko : light.lightWords.en;
    // The package has the editor's fonts beside its light view: the file is drawn in the faces the editor draws it with, and
    // with `changes` a document's suggested changes drawn, as the original's viewer shows them (reading-doc.css, ReadingReview.tsx).
    await light.showLight(kind, bytes, say, { root, tabs, place: () => undefined, name, editorFonts: true, changes });
  });
  if (kind === "xlsx") await dressSheets(bytes, root, tabs);
}

/** How long a screen files are chosen in is left to itself before anything is read ahead. */
const aheadAfter = 3_000;

/**
 * Has the browser read what opening a file needs, where files are chosen to
 * be opened: once the screen has been there a while and the browser has
 * nothing else to do. Of the Office Editor's package, what draws a file of
 * the kinds named to read the moment it comes (its light-ready.js), and (its
 * craft-host.js) the fonts most files in a language need and the engines of
 * the kinds named, the first first, then the others; of the Hangul Documents
 * app's ("hwp" named), rhwp's engine and its studio's code. The first file
 * opened then starts as fast as one opened again; nothing is read twice.
 * What fails by a file kept cut short has it whole for the editor's page.
 */
export function readAhead(base: string, language: string, kinds?: string[]): void {
  const read = async () => {
    watchPackage(base);
    void editorsPageAhead().catch(() => undefined);
    if (kinds?.includes("hwp")) return hangulAhead(base);
    // What draws a file to read the moment it comes, first: a package from the Office Editor 1.0.50 says what it is.
    const light = (await import(/* @vite-ignore */ `${base}light-ready.js`)) as { readAheadFor?: (kinds?: string[]) => void };
    light.readAheadFor?.(kinds?.filter((kind) => kind !== "hwp"));
    const host = (await import(/* @vite-ignore */ `${base}craft-host.js`)) as { readAhead?: (language: string, kinds?: string[]) => void };
    host.readAhead?.(language, kinds);
  };
  const idle = window.requestIdleCallback ?? ((then: () => void) => window.setTimeout(then));
  window.setTimeout(() => idle(() => void read().catch(() => mendPackage(base))), aheadAfter);
}

/**
 * The editors' page's own code and style, as its page names them — its
 * scripts, the modules it reads ahead and its style: a file opened from the
 * drive opens in a page of the office's, whose code the drive's page doesn't
 * have. Asked for as the page asks for them, so the browser keeps them as one.
 */
async function editorsPageAhead(): Promise<void> {
  const page = await (await fetch("/office/document", { credentials: "same-origin" })).text();
  const named = /<(?:script (type="module" crossorigin(?: async)? )?src|link rel="(?:stylesheet|modulepreload)" (crossorigin) href)="(\/office\/assets\/[^"]+)"/gu;
  for (const [, module, crossorigin, address] of page.matchAll(named)) {
    if (!linksAhead()) {
      await readThrough(address);
      continue;
    }
    // A plain script is asked for without an origin, as the page asks for it.
    const link = Object.assign(document.createElement("link"), { rel: "prefetch", href: address, ...(module || crossorigin ? { crossOrigin: "anonymous" } : {}) });
    document.head.append(link);
  }
}

/** rhwp's engine and its studio's code, read one after another where the line is neither saving data nor slow, and not had yet. */
async function hangulAhead(base: string): Promise<void> {
  const line = (navigator as Navigator & { connection?: { saveData?: boolean; effectiveType?: string } }).connection;
  if (line?.saveData || /2g|3g/u.test(line?.effectiveType ?? "")) return;
  for (const path of ["assets/rhwp_bg.wasm", "assets/index.js", "assets/index.css"]) {
    const href = vendor(base, `rhwp-studio-${RHWP_VERSION}/${path}`);
    // Not the engine where links read nothing ahead: WebKit keeps no answer larger than 10 MB, which it is.
    if (!linksAhead()) await (path.endsWith(".wasm") ? undefined : readThrough(href));
    else if (!(await keptHere(href))) await prefetched(href);
  }
}

/** Whether the browser reads a file ahead by a link: WebKit (Safari, the Mac app's window) has the link no meaning. */
const linksAhead = () => document.createElement("link").relList.supports("prefetch");

/**
 * Reads a file through by the page's own request, its bytes let go as they come, where links read nothing ahead: the
 * browser keeps it (WebKit keeps an answer up to 10 MB), and one it keeps already comes from there, the server asked
 * nothing. (Asked only from its cache, WebKit answers a file it hasn't with an error in the
 * console.) Settles once it came or failed.
 */
async function readThrough(href: string): Promise<void> {
  try {
    const reader = (await fetch(href, { cache: "force-cache", credentials: "same-origin" })).body?.getReader();
    while (reader && !(await reader.read()).done);
  } catch {
    // The page asks for it as a file opens.
  }
}

/** Whether the browser keeps a file, the server asked nothing and its bytes not read. */
async function keptHere(href: string): Promise<boolean> {
  const answer = await fetch(href, { cache: "only-if-cached", mode: "same-origin", credentials: "same-origin" }).catch(() => null);
  void answer?.body?.cancel().catch(() => undefined);
  return Boolean(answer?.ok);
}

/** Has the browser read a file into its cache as the page's own files are asked for, with no origin named; settles once it came or failed. */
const prefetched = (href: string) => new Promise<void>((done) => {
  const link = Object.assign(document.createElement("link"), { rel: "prefetch", as: "fetch", href });
  link.onload = link.onerror = () => done();
  document.head.append(link);
});
