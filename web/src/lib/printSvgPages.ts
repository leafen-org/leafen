/**
 * Prints pages an app drew as SVG — a Hangul document's, say — in a hidden
 * frame of Leafen's page, since the app's own sandboxed frame can't open a
 * print dialog (appCalls.ts, printPages). Each page is an image on a sheet of
 * its own size: an SVG drawn as an image runs no script and loads nothing
 * from elsewhere, so what the app hands over reaches no further than its
 * frame could, and the frame's own policy takes only those images and the
 * sheets' style. The browser's print window shows them, to print or to save
 * as a PDF.
 */

import { openPrintWindowOn, sizeAsWebKitSheet } from "./webKitPrintWindow";

/** A page to print: an SVG document and its sheet's width and height in millimetres. */
export type SvgPrintPage = { svg: string; width: number; height: number };

/** The most an app may hand over to print, all its pages' drawings together, in characters. */
export const PRINT_SVG_PAGES_MAX_CHARS = 96 * 1024 * 1024;
/** The most pages one print takes. */
export const PRINT_SVG_PAGES_MAX = 10_000;
/** A sheet's side, in millimetres: a few centimetres to a few metres. */
const SHEET_MM = { min: 10, max: 5_000 };

const PRINT_LOAD_WAIT_MS = 20_000;
const POINTS_PER_MM = 72 / 25.4;
let printingPages: (() => void) | null = null;

/** Pages as an app's call gives them, or null when they aren't pages to print. */
export function svgPrintPages(value: unknown): SvgPrintPage[] | null {
  if (!Array.isArray(value) || value.length === 0 || value.length > PRINT_SVG_PAGES_MAX) return null;
  let characters = 0;
  const pages: SvgPrintPage[] = [];
  for (const item of value as unknown[]) {
    const { svg, width, height } = (item ?? {}) as Record<string, unknown>;
    if (typeof svg !== "string" || typeof width !== "number" || typeof height !== "number") return null;
    if (![width, height].every((side) => Number.isFinite(side) && side >= SHEET_MM.min && side <= SHEET_MM.max)) return null;
    characters += svg.length;
    if (characters > PRINT_SVG_PAGES_MAX_CHARS) return null;
    pages.push({ svg, width, height });
  }
  return pages;
}

/**
 * Prints the pages, the page's title being `title` until the print window
 * closes — Chrome names a PDF after the top page's title, whichever frame
 * prints, and reads it as the PDF is saved; print() returns while the window
 * is still open (2026-11-30: a title put back as print() returned named the
 * PDF after the page). The frame and the title go once the print ends (its
 * afterprint, which Chrome fires as the window closes), when `until` aborts —
 * the app's frame that asked closed — or with the next print, never while the
 * window may still be reading the frame.
 */
export async function printSvgPages(pages: SvgPrintPage[], title: string, until: AbortSignal, owner: Document = document) {
  until.throwIfAborted();
  printingPages?.();
  const images = pages.map((page) => URL.createObjectURL(new Blob([page.svg], { type: "image/svg+xml" })));
  const frame = owner.createElement("iframe");
  frame.setAttribute("sandbox", "allow-same-origin allow-modals");
  frame.setAttribute("aria-hidden", "true");
  frame.setAttribute("data-print-pages", "");
  frame.tabIndex = -1;
  Object.assign(frame.style, {
    position: "fixed", insetInlineEnd: "0", insetBlockEnd: "0", width: "0", height: "0", border: "0", visibility: "hidden",
  });
  const before = owner.title;
  let titled = false;
  const remove = () => {
    // The page's own title again, unless the page has taken another meanwhile.
    if (titled && owner.title === title) owner.title = before;
    titled = false;
    until.removeEventListener("abort", remove);
    frame.remove();
    for (const image of images) URL.revokeObjectURL(image);
    if (printingPages === remove) printingPages = null;
  };
  printingPages = remove;
  until.addEventListener("abort", remove, { once: true });
  const sheet = { width: pages[0].width * POINTS_PER_MM, height: pages[0].height * POINTS_PER_MM, margin: 0 };
  sizeAsWebKitSheet(frame, sheet);
  const loaded = new Promise<void>((resolve) => { frame.addEventListener("load", () => resolve(), { once: true }); setTimeout(resolve, PRINT_LOAD_WAIT_MS); });
  frame.srcdoc = sheetsDocument(pages, images);
  owner.body.append(frame);
  try {
    await loaded;
    const view = frame.contentWindow;
    const printed = frame.contentDocument;
    if (!frame.isConnected || !view || !printed) return;
    await Promise.all(Array.from(printed.images, (image) => image.decode().catch(() => undefined)));
    await openPrintWindowOn(sheet);
    if (!frame.isConnected) return;
    view.addEventListener("afterprint", () => window.setTimeout(remove, 0), { once: true });
    if (title) {
      owner.title = title;
      titled = true;
    }
    // The focus stays where the person left it, as for every print of Leafen's (printExportDocument.ts).
    view.print();
  } catch (error) {
    remove();
    throw error;
  }
}

// The printed document: one sheet a page, its size the page's own (a named
// page for each size), the page's drawing filling it. A sheet doesn't clip
// its drawing — the drawing is its exact size — as a clipped sheet held the
// print window at loading its preview (Chrome 145, overflow hidden or clip
// alike). Its policy takes the pages' images and this style, and nothing else.
function sheetsDocument(pages: SvgPrintPage[], images: string[]) {
  const mm = (value: number) => `${Number(value.toFixed(3))}mm`;
  const sizes = [...new Set(pages.map((page) => `${mm(page.width)} ${mm(page.height)}`))];
  const style = [
    ...sizes.map((size, index) => `@page s${index} { size: ${size}; margin: 0; }`),
    "html, body { margin: 0; padding: 0; background: #fff; }",
    ".sheet { break-after: page; }",
    ".sheet:last-child { break-after: auto; }",
    ".sheet img { display: block; width: 100%; height: 100%; }",
    ...sizes.map((size, index) => {
      const [width, height] = size.split(" ");
      return `.s${index} { page: s${index}; width: ${width}; height: ${height}; }`;
    }),
  ].join("\n");
  const sheets = pages.map((page, index) => {
    const size = sizes.indexOf(`${mm(page.width)} ${mm(page.height)}`);
    return `<div class="sheet s${size}"><img alt="" src="${images[index]}"></div>`;
  }).join("");
  return "<!doctype html><html><head><meta charset=\"utf-8\">"
    + "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; img-src blob:; style-src 'unsafe-inline'\">"
    + `<style>${style}</style></head><body>${sheets}</body></html>`;
}
