import { workspaceExportErrorCodes } from "@/workspaceExportWire.generated";
import { savesPdfFile } from "./desktopMenuCommands";
import { drawPrintedEquations } from "./printExportEquations";
import { drawPrintedMermaid } from "./printExportMermaid";
import { withPicturesShown } from "./printOutsidePictures";
import { fitPrintedTables } from "./printTableWidths";
import { appPrintsPdf, openPrintWindowOn, type PrintedSheet, printedSheetWidth, printWindowWait, sizeAsWebKitSheet } from "./webKitPrintWindow";

/**
 * PDF export prints the server's printable HTML export: the page (and its
 * subpages) as one document, paper size and scale applied, saved as a PDF
 * through the browser's print dialog, or in the Mac app's window straight to
 * a file (desktopPdfFile.ts).
 */

const PRINT_LOAD_WAIT_MS = 20_000;

export const PRINT_PAPER_FORMATS = ["A4", "A3", "Letter", "Legal", "Tabloid"] as const;
export type PrintPaperFormat = (typeof PRINT_PAPER_FORMATS)[number];

export const PRINT_SCALE_BOUNDS = Object.freeze({ min: 10, max: 200, default: 100 });

/** The export's papers in points with an inch of margin, as its own @page has it. */
function exportSheet(paper: PrintPaperFormat): PrintedSheet {
  const sizes: Record<PrintPaperFormat, [number, number]> = {
    A4: [595.28, 841.89], A3: [841.89, 1190.55], Letter: [612, 792], Legal: [612, 1008], Tabloid: [792, 1224],
  };
  const [width, height] = sizes[paper] ?? sizes.A4;
  return { width, height, margin: 72 };
}

/** The largest printable document the browser reads into memory: one the server fills with pictures (printEmbeddedBytes) and the page's words. */
const PRINT_DOCUMENT_MAX_BYTES = 96 * 1024 * 1024;

export function clampPrintScale(value: number) {
  if (!Number.isFinite(value)) return PRINT_SCALE_BOUNDS.default;
  return Math.min(PRINT_SCALE_BOUNDS.max, Math.max(PRINT_SCALE_BOUNDS.min, Math.round(value)));
}

const printZoom = (scalePercent: number, engineZoom = 1) => (clampPrintScale(scalePercent) / 100) * engineZoom;

/**
 * The printable export with the person's paper and scale. Its margins, the
 * title and sheet number at each sheet's foot and where sheets break are the
 * server's document's own (workspace_export_print_sheets.go). The scale
 * sizes the page's content alone (at 50% the inch of margin and the foot
 * stay as at 100%), so it zooms the body: zooming the root would shrink the
 * margins and the foot too.
 */
export function printableExportHtml(html: string, paper: PrintPaperFormat, scalePercent: number, engineZoom = 1) {
  const size = PRINT_PAPER_FORMATS.includes(paper) ? paper : "A4";
  const zoom = printZoom(scalePercent, engineZoom);
  const style = `<style>@page{size:${size}}body{zoom:${zoom}}</style>`;
  return html.includes("</head>") ? html.replace("</head>", `${style}</head>`) : `${style}${html}`;
}

/** Why a document past that isn't opened: no try again mends it, so its words say what does (pageExportFailure.ts). */
function tooLargeToPrint() {
  return Object.assign(new RangeError("The printable export is too large to open."), { code: workspaceExportErrorCodes.printTooLarge });
}

export async function readPrintableExport(response: Response) {
  const declared = Number(response.headers.get("content-length"));
  if (Number.isFinite(declared) && declared > PRINT_DOCUMENT_MAX_BYTES) throw tooLargeToPrint();
  const blob = await response.blob();
  if (blob.size > PRINT_DOCUMENT_MAX_BYTES) throw tooLargeToPrint();
  return blob.text();
}

/**
 * Opens the printable document in a hidden frame that runs no script and
 * asks the browser to print it; the frame goes when the print ends — its
 * afterprint, which Chrome fires as the dialog closes, print() returning only
 * then (2026-11-18). The frame never takes the focus (printFrameWithoutFocus).
 * In the Mac app's window it is saved straight to a file named fileName
 * instead, once a place is chosen; nothing is printed when none is, and the
 * export is canceled.
 */
export async function printExportDocument(
  html: string,
  options: { paper: PrintPaperFormat; scale: number; signal?: AbortSignal; fileName?: string },
  owner: Document = document,
) {
  options.signal?.throwIfAborted();
  const toFile = savesPdfFile() && options.fileName ? await import("./desktopPdfFile") : null;
  const webKit = toFile ? await import("./webKitPrintSheets") : null;
  // A save window closed without saving ends the export as a cancel does,
  // as for every file export (nativeExport.ts).
  if (toFile && !await toFile.choosePdfFile(options.fileName ?? "")) throw new DOMException("The save was canceled.", "AbortError");
  const shown = await withPicturesShown(html, options.signal);
  options.signal?.throwIfAborted();
  const frame = owner.createElement("iframe");
  frame.setAttribute("sandbox", "allow-same-origin allow-modals");
  frame.setAttribute("aria-hidden", "true");
  frame.tabIndex = -1;
  Object.assign(frame.style, {
    position: "fixed", insetInlineEnd: "0", insetBlockEnd: "0", width: "0", height: "0", border: "0", visibility: "hidden",
  });
  const sheet = exportSheet(options.paper);
  if (!toFile) sizeAsWebKitSheet(frame, sheet);
  // An image that never arrives doesn't hold printing past the wait.
  const loaded = new Promise<void>((resolve) => { frame.addEventListener("load", () => resolve(), { once: true }); setTimeout(resolve, PRINT_LOAD_WAIT_MS); });
  frame.srcdoc = printableExportHtml(shown, options.paper, options.scale, webKit?.WEBKIT_PRINT_ZOOM);
  owner.body.append(frame);
  let removed = false;
  const remove = () => {
    if (removed) return;
    removed = true;
    frame.remove();
  };
  try {
    await loaded;
    options.signal?.throwIfAborted();
    const view = frame.contentWindow;
    const printed = frame.contentDocument;
    if (!view || !printed) throw new Error("The printable export could not be opened.");
    await drawPrintedEquations(printed);
    await drawPrintedMermaid(printed);
    options.signal?.throwIfAborted();
    await Promise.all(Array.from(printed.images, (image) => image.decode().catch(() => undefined)));
    fitPrintedTables(printed, printedSheetWidth(sheet) / printZoom(options.scale, webKit?.WEBKIT_PRINT_ZOOM));
    // Where Chrome draws the sheets' feet, their numbers are placed here.
    if (!webKit) (await import("./printSheetFoot")).centerSheetNumbers(printed, options.paper);
    options.signal?.throwIfAborted();
    if (toFile) {
      await toFile.savePrintedFrame(frame, view, printed, options.paper);
      remove();
      return;
    }
    await openPrintWindowOn(sheet);
    view.addEventListener("afterprint", () => window.setTimeout(remove, 0), { once: true });
    printFrameWithoutFocus(view);
    window.setTimeout(remove, printWindowWait());
  } catch (error) {
    remove();
    throw error;
  }
}

/** The largest PDF an app may hand Leafen to print. */
export const PRINT_PDF_MAX_BYTES = 96 * 1024 * 1024;
let printingPdf: (() => void) | null = null;

/**
 * Prints a PDF an app made — an office document, say — in a frame of
 * Leafen's page, since the app's own sandboxed frame can't open a print
 * dialog. The frame lives until `until` aborts — the app's frame that asked
 * closed — or the next print takes it away: Chrome tells the page nothing
 * when a PDF's print dialog closes (print() returns at once, no afterprint —
 * 2026-11-18), and while the dialog is open the page under it takes no
 * presses, so the app isn't closed before the print ends.
 */
export async function printPdfDocument(bytes: ArrayBuffer, until: AbortSignal, owner: Document = document) {
  if (bytes.byteLength > PRINT_PDF_MAX_BYTES || new TextDecoder().decode(bytes.slice(0, 5)) !== "%PDF-") {
    throw new RangeError("Not a printable PDF.");
  }
  until.throwIfAborted();
  printingPdf?.();
  const url = URL.createObjectURL(new Blob([bytes], { type: "application/pdf" }));
  if (appPrintsPdf(url, owner)) return;
  const frame = owner.createElement("iframe");
  frame.setAttribute("aria-hidden", "true");
  frame.setAttribute("data-print-pdf", "");
  frame.tabIndex = -1;
  // The browser's PDF viewer draws only in a frame on the page, so it sits
  // off screen, past the side the page never scrolls to.
  Object.assign(frame.style, {
    position: "fixed", insetInlineStart: "-10000px", insetBlockStart: "0", width: "800px", height: "600px", border: "0",
  });
  const remove = () => {
    until.removeEventListener("abort", remove);
    frame.remove();
    URL.revokeObjectURL(url);
    if (printingPdf === remove) printingPdf = null;
  };
  printingPdf = remove;
  until.addEventListener("abort", remove, { once: true });
  // An image that never arrives doesn't hold printing past the wait.
  const loaded = new Promise<void>((resolve) => { frame.addEventListener("load", () => resolve(), { once: true }); setTimeout(resolve, PRINT_LOAD_WAIT_MS); });
  frame.src = url;
  owner.body.append(frame);
  await loaded;
  // The viewer needs a moment after its frame loads before it can print.
  await new Promise((resolve) => setTimeout(resolve, 400));
  // Closed or followed by another print meanwhile: nothing is left to print.
  if (!frame.isConnected || !frame.contentWindow) return;
  printFrameWithoutFocus(frame.contentWindow);
}

/**
 * Prints a hidden frame's own document while the focus stays where the
 * person left it — the app's editor, the export window — so the key after the
 * print dialog closes, printed or cancelled, goes there, as after a print of
 * the page itself. print() on the frame's window prints that frame whichever
 * has the focus; a frame focused to print kept the focus once the dialog
 * closed, and a PDF's frame says nothing then, so nothing could hand it back
 * (Chrome for Testing 147, 2026-11-18: a PDF frame and a page frame focused
 * first — the next key went nowhere; unfocused — the dialog showed the frame's
 * one sheet, not the twelve of the page under it, and the key reached the
 * text box that had it before). Judged after the dialog closed, cancelled
 * and printed to a file, by typing one letter and seeing where it landed,
 * with no script run in the page between the press and the letter.
 */
function printFrameWithoutFocus(view: Window) {
  view.print();
}
