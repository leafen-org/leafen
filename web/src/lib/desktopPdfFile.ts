import type { PrintPaperFormat } from "./printExportDocument";
import { prepareWebKitSheets } from "./webKitPrintSheets";

// The Mac app's window saves a PDF export straight to a file, as a person
// saving a file expects: a save dialog asks where, and the printable export
// is printed there by the app's web view, from the export's print frame, with
// no print window (desktop/print_file_darwin.go). The browser keeps its
// print window.

async function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName(`main.PdfFile.${method}`, ...args) as T;
}

/** Asks where to save the PDF, suggesting name; whether a place was chosen. */
export function choosePdfFile(name: string): Promise<boolean> {
  return call<boolean>("Choose", name);
}

/**
 * Saves a loaded printable export's frame to the place chosen, on paper:
 * the Mac app's web view prints it there when the frame's print() asks, its
 * sheets' feet and tables set (webKitPrintSheets.ts). Throws what failed.
 */
export async function savePrintedFrame(frame: HTMLIFrameElement, view: Window, printed: Document, paper: PrintPaperFormat) {
  const sheets = prepareWebKitSheets(frame, printed, paper);
  await call("Save", { paper, ...sheets });
  let failure = "";
  try {
    view.print();
  } finally {
    failure = await call<string>("Finished");
  }
  if (failure) throw new Error(failure);
}
