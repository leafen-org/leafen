import { packagedLinux } from "./desktopMenuCommands";

// What a hidden frame printed through WebKit's own print window needs that
// Chrome's doesn't: Safari, and the Linux app's window (WebKitGTK). The Mac
// app saves its exports with no print window (desktopPdfFile.ts).

/** A sheet to print on, in points, with its margin all round. */
export type PrintedSheet = { width: number; height: number; margin: number };

/** CSS pixels WebKit lays a printed sheet out in for each of its points (webKitPrintSheets.ts). */
const PIXELS_PER_POINT = 1.25;

/** Another browser's: 96 of the 72 points of an inch. */
const OTHERS_PIXELS_PER_POINT = 96 / 72;

function webKitPrints() {
  const agent = navigator.userAgent;
  return /AppleWebKit/u.test(agent) && !/Chrome|Chromium|CriOS|Edg|FxiOS|Android/u.test(agent);
}

/**
 * Gives the frame the size of the sheet it is printed on: WebKit counts a
 * printed page's vh and vw from the frame on screen, Chrome from the sheet,
 * so a picture no taller than a sheet (max-height: 100vh) printed from a
 * frame of no height was left out.
 */
export function sizeAsWebKitSheet(frame: HTMLIFrameElement, sheet: PrintedSheet) {
  if (!webKitPrints()) return;
  frame.style.width = `${(sheet.width - 2 * sheet.margin) * PIXELS_PER_POINT}px`;
  frame.style.height = `${(sheet.height - 2 * sheet.margin) * PIXELS_PER_POINT}px`;
}

/** How many CSS pixels wide this browser lays out what is printed on the sheet, between its margins. */
export function printedSheetWidth(sheet: PrintedSheet) {
  return (sheet.width - 2 * sheet.margin) * (webKitPrints() ? PIXELS_PER_POINT : OTHERS_PIXELS_PER_POINT);
}

/**
 * How long a printed frame stays where no afterprint says the print is over:
 * the page goes on under the Linux app's print window, which prints the frame
 * only once the person presses its button.
 */
export function printWindowWait() {
  return packagedLinux() ? 10 * 60_000 : 60_000;
}

/**
 * Has the Linux app's print window open on the sheet: WebKitGTK reads no
 * @page, and opens on the paper and the margins of the computer's language.
 * Anywhere else it does nothing.
 */
export async function openPrintWindowOn(sheet: PrintedSheet) {
  if (!packagedLinux()) return;
  const { Call } = await import("@wailsio/runtime");
  await Call.ByName("main.PrintSheet.Next", sheet.width, sheet.height, sheet.margin).catch(() => undefined);
}

/**
 * Hands a PDF to the Linux app to print, and says whether it was: its WebKit
 * shows a PDF but prints no frame of one, so the app prints itself the one
 * downloaded under this name (desktop/print_pdf_linux.c).
 */
export function appPrintsPdf(url: string, owner: Document): boolean {
  if (!packagedLinux()) return false;
  Object.assign(owner.createElement("a"), { href: url, download: "leafen-print.pdf" }).click();
  window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
  return true;
}
