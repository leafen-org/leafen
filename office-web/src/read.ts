// Reading a file without editing it: a Hangul file's pages drawn by rhwp's
// core from the Hangul Documents app, a Word, Excel or PowerPoint file in the
// Office Editor package's light view. The one module both the office's
// screens and the drive's preview draw with — the build gives it at
// /office/read.js — so what a file someone else uploaded may draw on a page
// of the server's own origin is judged in one place (svgOf).
import { mendPackage, mendQuietFiles, watchPackage } from "@leafen/shared-web/packageFiles";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { officeReadingWords } from "@leafen/shared-web/officeReadingWords";
import { keptLocale, lightRegion, type LightRegion } from "./menus/sheetLocale";
import { readEngineFile } from "@leafen/shared-web/engineFiles";
import { lineFree, readBehind } from "@leafen/shared-web/filesComing";
import { dressSheets } from "./sheetLooks";
import { again, withPackage } from "./packageMended";
import { readOnce } from "./readOnce";
import { FileShut, given, officeFile } from "./shutFiles";
import { formulaFont, formulaFontAt } from "./formulaFont";
import { holdBack } from "./heldBack";
import { drawPage, readPage, textOf, type HangulPages, type Read } from "@leafen/shared-web/hangulWords";
import { onItsPaper, printsWhole } from "./hangulPaper";

/** rhwp's version as the Hangul Documents app carries it. */
export const RHWP_VERSION = "0.9.2";

/** A file of a package's vendor folder, at the address the server gives the package. */
export const vendor = (base: string, path: string) => new URL(`${base}vendor/${path}`, window.location.origin).href;

export type HangulFile = HangulPages & {
  pageCount: () => number; renderPageSvg: (page: number) => string;
  /** What the file holds besides its words, as JSON: a formula is an "eqed". */
  getControls?: () => string;
};

type Rhwp = { HwpDocument: { new (bytes: Uint8Array): HangulFile; openWithPassword: (bytes: Uint8Array, password: string) => HangulFile } };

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

/** What rhwp says of one kept shut, in its own words; null for an error that is another's. */
const shutBy = (error: unknown): FileShut["why"] | null => {
  const said = String(error);
  if (said.includes("비밀번호가 필요한")) return "asked";
  if (said.includes("비밀번호가 일치하지 않")) return "wrong";
  if (said.includes("HWPX_DISTRIBUTION_UNSUPPORTED")) return "distribution";
  return /지원하지 않는 암호화 방식|DRM/u.test(said) ? "unknown" : null;
};

/** Opens a file by the password given for it, else by those the page keeps, once it is found to be kept shut. */
function opened({ HwpDocument }: Rhwp, bytes: Uint8Array, password?: string): HangulFile {
  try {
    return new HwpDocument(bytes);
  } catch (error) {
    const why = shutBy(error);
    if (!why) throw error;
    if (why === "unknown" || why === "distribution") throw new FileShut(why);
  }
  for (const each of password === undefined ? given : [password]) {
    try {
      return HwpDocument.openWithPassword(bytes, each);
    } catch (error) {
      const why = shutBy(error);
      if (why !== "wrong") throw why ? new FileShut(why) : error;
    }
  }
  throw new FileShut(password === undefined ? "asked" : "wrong");
}

/** A Hangul file read by rhwp's core; one kept shut by a password, by it. */
export async function hangulFile(base: string, bytes: Uint8Array, password?: string): Promise<HangulFile> {
  const context = document.createElement("canvas").getContext("2d")!;
  // rhwp lays text out by widths the page measures.
  (globalThis as unknown as { measureTextWidth: (font: string, text: string) => number }).measureTextWidth = (font, text) => {
    if (context.font !== font) context.font = font;
    return context.measureText(text).width;
  };
  const doc = opened(await core(base), bytes, password);
  formulaFontAt(vendor(base, `rhwp-studio-${RHWP_VERSION}/fonts/LeafenFormula.woff2`));
  if (doc.getControls?.().includes('"eqed"')) await formulaFont();
  return doc;
}

/**
 * What a file is drawn in reads as the file says, whatever language the screen around it is in: its pages, a sheet's first
 * column and a slide's words start at the left, and what the file itself has read from the right does. A screen in Arabic
 * else had every table, sheet and slide turned over, and its pages where no editor draws them.
 */
export const asTheFileReads = (root: HTMLElement): void => void (root.dir = "ltr");

/** Draws a file's pages to read, as they come near, what its maker holds back held back (heldBack.ts); answers how to draw them all, to print them. */
export async function readPages(base: string, bytes: Uint8Array, root: HTMLElement, password?: string): Promise<() => void> {
  holdBack(root, bytes);
  return drawPages(await hangulFile(base, bytes, password), root).all;
}

/** Draws the pages of a file read, as they come near; answers how to draw them all, and one there, drawn. */
export function drawPages(doc: HangulFile, root: HTMLElement): { all: () => void; page: (at: number) => HTMLElement } {
  asTheFileReads(root);
  const pages = Array.from({ length: doc.pageCount() }, (_, index) => {
    const page = document.createElement("div");
    page.className = "hwp-page";
    page.dataset.page = String(index);
    return page;
  });
  root.replaceChildren(...pages);
  // A page's words as rhwp lays it out, read once: ahead for a page not drawn yet, kept for its drawing.
  const reads = new Map<number, Read>();
  const readAt = (at: number): Read => {
    const read = reads.get(at) ?? readPage(doc, at);
    reads.set(at, read);
    return read;
  };
  const draw = (page: HTMLElement) => {
    if (page.dataset.drawn) return;
    page.dataset.drawn = "1";
    const at = Number(page.dataset.page);
    const drawing = svgOf(doc.renderPageSvg(at)) as SVGSVGElement;
    onItsPaper(page, drawing);
    drawPage(doc, at, page, drawing, () => {
      const read = readAt(at);
      reads.delete(at);
      return read;
    });
  };
  const near = new IntersectionObserver((entries) => {
    for (const entry of entries) {
      if (entry.isIntersecting) draw(entry.target as HTMLElement);
    }
  }, { rootMargin: "1200px 0px" });
  for (const page of pages) near.observe(page);
  sayAhead(pages, readAt);
  const all = () => pages.forEach(draw);
  printsWhole(root, pages, all);
  return { all, page: (at) => (draw(pages[at]), pages[at]) };
}

/**
 * Has each page not drawn yet hold its words meanwhile, unseen — what its words say once it is drawn —, read a few at
 * a time while the browser has nothing else to do: a find finds them on every page, before the page comes near.
 */
function sayAhead(pages: HTMLElement[], readAt: (at: number) => Read): void {
  // WebKit has no idle callback: a slice of 10 ms every 50.
  const idle = window.requestIdleCallback ?? ((then: IdleRequestCallback) => window.setTimeout(() => {
    const end = performance.now() + 10;
    then({ didTimeout: false, timeRemaining: () => Math.max(0, end - performance.now()) });
  }, 50));
  let next = 0;
  const say = (time: IdleDeadline) => {
    // The pages were put away (another version shown, the preview closed).
    if (!pages[0]?.isConnected) return;
    do {
      const page = pages[next++];
      if (page.dataset.drawn || page.firstChild) continue;
      const unseen = document.createElement("span");
      unseen.hidden = true;
      unseen.textContent = textOf(readAt(Number(page.dataset.page)));
      if (unseen.textContent) page.append(unseen);
    } while (next < pages.length && time.timeRemaining() > 4);
    if (next < pages.length) idle(say);
  };
  if (pages.length) idle(say);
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

/** The ways a document is drawn as if its suggested changes were settled (from the Office Editor 1.0.127; drawn marked by one before, and shown or hidden by reading-doc.css). */
export type Settled = "accepted" | "rejected";

type Light = {
  showLight: (kind: string, bytes: Uint8Array, say: Record<string, unknown>, where: {
    root: HTMLElement; tabs: HTMLElement; place: (text: string) => void; name: string; editorFonts?: boolean; changes?: boolean | Settled;
    /** From the Office Editor 1.0.106: a workbook's numbers as its region writes them. */
    region?: LightRegion;
  }) => Promise<void>;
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

/**
 * Has the light view read the editor's faces as the editor does, from what is kept of them here (a package from the
 * Office Editor 1.0.84), which a read asked only of the copies finds (`kept`, a package from the Office Editor 1.0.109).
 */
type FaceFiles = { readFontFilesWith?: (read: typeof readEngineFile, how?: { kept: boolean }) => void };
const keptFaces = (from: string) => (import(/* @vite-ignore */ `${from}light-fonts.js`) as Promise<FaceFiles>)
  .then((faces) => faces.readFontFilesWith?.(readEngineFile, { kept: true }), () => undefined);

/** Has what else the light view reads by the page's own reading kept here too: a workbook's calculator (a package from the Office Editor 1.0.121). */
const keptFiles = (from: string) => (import(/* @vite-ignore */ `${from}light-ready.js`) as Promise<{ readFilesWith?: (read: typeof readEngineFile) => void }>)
  .then((ready) => ready.readFilesWith?.(readEngineFile), () => undefined);

/** The locale the drive keeps with a file (sheetFileLocale.ts), asked of it; "" where it keeps none or can't be asked. */
export async function localeKept(fileId: string): Promise<string> {
  const read = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}?supportsAllDrives=true&fields=appProperties`).catch(() => null);
  return read?.ok ? keptLocale(((await read.json()) as { appProperties?: Record<string, string> }).appProperties) : "";
}

/**
 * Draws the file to read with the package's light view — the one the
 * documents' Office Editor reads with where it doesn't edit — as the engines
 * have no way to open a file only to read. kind is docx, xlsx or pptx. A
 * workbook's numbers are written in its locale: the one kept with the drive's
 * file `fileId` names (the drive's preview), else the workbook's here
 * (sheetLocale.ts), as its engine draws them. One kept shut by a password is
 * drawn by the one given, or those the page keeps, and fails as a FileShut.
 */
export async function readInLight(base: string, kind: string, content: Uint8Array, name: string, language: string,
  root: HTMLElement, tabs: HTMLElement, { changes = false, fileId, password }: { changes?: boolean | Settled; fileId?: string; password?: string } = {}): Promise<void> {
  asTheFileReads(root);
  const dressed = dress(base);
  // A document is drawn with none; what counts a deck's slides is each screen's own.
  const words = kind === "docx" ? {} : officeReadingWords(language);
  const { bytes } = await officeFile(base, kind, content, password);
  const region = kind !== "xlsx" ? undefined : fileId ? localeKept(fileId).then(lightRegion) : Promise.resolve(lightRegion());
  await withPackage(base, async (from) => {
    const light = (await import(/* @vite-ignore */ `${from}light.js`)) as Light;
    await Promise.all([dressed, keptFaces(from), keptFiles(from)]);
    const say = { ...(await words), slide: () => "" };
    // The package has the editor's fonts beside its light view: the file is drawn in the faces the editor draws it with, and
    // with `changes` a document's suggested changes drawn (reading-doc.css, ReadingReview.tsx).
    await light.showLight(kind, bytes, say, { root, tabs, place: () => undefined, name, editorFonts: true, changes, region: await region });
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
 * Nothing more is asked for while a file someone opened comes, here or in
 * another tab (shared-web filesComing.ts): it has the line. Where the page
 * goes to the file itself (`leaves`), what is on its way goes on as it does.
 */
export function readAhead(base: string, language: string, kinds?: string[], leaves = false): void {
  const read = async () => {
    watchPackage(base);
    await lineFree();
    void editorsPageAhead().catch(() => undefined);
    if (kinds?.includes("hwp")) return hangulAhead(base, leaves);
    // What draws a file to read the moment it comes, first: a package from the Office Editor 1.0.50 says what it is.
    const light = (await import(/* @vite-ignore */ `${base}light-ready.js`)) as { readAheadFor?: (kinds?: string[]) => void };
    light.readAheadFor?.(kinds?.filter((kind) => kind !== "hwp"));
    const host = (await import(/* @vite-ignore */ `${base}craft-host.js`)) as {
      readAhead?: (language: string, kinds?: string[]) => void; readFilesWith?: (read: typeof readEngineFile) => void;
    };
    // What the page keeps of the engines is looked for, and not read ahead again (a package from the Office Editor 1.0.107).
    host.readFilesWith?.(enginesBehind(leaves));
    host.readAhead?.(language, kinds);
  };
  const idle = window.requestIdleCallback ?? ((then: () => void) => window.setTimeout(then));
  window.setTimeout(() => idle(() => void read().catch(() => mendPackage(base))), aheadAfter);
}

/**
 * How the engines and the fonts are read ahead (craft-host.js, which looks for each among the copies before it has the
 * browser fetch it by a link): one there is no copy of is fetched as it is first looked for, behind what someone waits for
 * (fetchBehind); or by that link, once the line is free, where the page goes to a file itself.
 */
function enginesBehind(leaves: boolean): typeof readEngineFile {
  const looked = new Set<string>();
  return async (address, init) => {
    if (init?.cache === "only-if-cached" && !looked.has(address)) {
      looked.add(address);
      const had = await readEngineFile(address, init).catch(() => null);
      if (had?.ok) return had;
      await (leaves ? lineFree() : fetchBehind(address));
    }
    return readEngineFile(address, init);
  };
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
async function hangulAhead(base: string, leaves: boolean): Promise<void> {
  const line = (navigator as Navigator & { connection?: { saveData?: boolean; effectiveType?: string } }).connection;
  if (line?.saveData || /2g|3g/u.test(line?.effectiveType ?? "")) return;
  for (const path of ["assets/rhwp_bg.wasm", "assets/index.js", "assets/index.css"]) {
    const href = vendor(base, `rhwp-studio-${RHWP_VERSION}/${path}`);
    // Not the engine where links read nothing ahead: WebKit keeps no answer larger than 10 MB, which it is.
    if (!linksAhead()) await (path.endsWith(".wasm") ? undefined : readThrough(href));
    // Read into the browser's cache, then from there to where the page keeps it apart (engineFiles.ts).
    else if (!(await keptHere(href))) await (leaves ? lineFree().then(() => prefetched(href)) : fetchBehind(href)).then(() => keptHere(href));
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

/** Whether the browser keeps a file, or the page does (engineFiles.ts), the server asked nothing and its bytes not read. */
async function keptHere(href: string): Promise<boolean> {
  const answer = await readEngineFile(href, { cache: "only-if-cached", mode: "same-origin" }).catch(() => null);
  void answer?.body?.cancel().catch(() => undefined);
  return Boolean(answer?.ok);
}

/** Has the browser read a file into its cache as the page's own files are asked for, with no origin named, and go on as the page is left; settles once it came or failed. */
const prefetched = (href: string) => new Promise<void>((done) => {
  const link = Object.assign(document.createElement("link"), { rel: "prefetch", as: "fetch", href });
  link.onload = link.onerror = () => done();
  document.head.append(link);
});

/**
 * Has the browser read a file into its cache behind what someone waits for (readBehind), while the page stays: a link's
 * reading goes on however much a file someone opened needs the line.
 */
const fetchBehind = (href: string): Promise<void> => readBehind(() => fetch(href, { credentials: "same-origin", priority: "low" } as RequestInit));
