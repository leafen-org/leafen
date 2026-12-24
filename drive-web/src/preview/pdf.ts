// pdf.js as every service's screens draw a PDF with it (shared-web pdfPages.ts),
// and what the drive's preview says of a document besides.
import type { OpenedPdf as Opened, PdfDocument as Plain } from "@leafen/shared-web/pdfPages";
import type { SeenCut, SeenSheet } from "../previewWire.generated";

export { drawPage, openPdf, pdfJs, type PdfPage, type PdfViewport } from "@leafen/shared-web/pdfPages";
/**
 * A workbook's sheet among the pages the server draws: its name, the page it starts at (from 1), how many are its,
 * the one it opened at, how much of them its columns' letters and its rows' numbers take, in pixels at 100%, and where
 * its pages show only the first part of it how many rows and columns it has (cut).
 */
export type { SeenSheet };

export type PdfDocument = Plain & {
  /** A workbook's sheets, where the server draws its pages (seen.ts): shown as tabs, not pages. */
  sheets?: SeenSheet[];
  /** How many pages the document has, or sheets the workbook has, where the pages drawn of it stop short of it. */
  cut?: SeenCut;
};
/** A PDF open to draw, or what the server draws of a file, taken as one. */
export type OpenedPdf = Omit<Opened, "document"> & { document: PdfDocument };
