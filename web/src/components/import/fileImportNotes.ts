import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { listed } from "@/lib/sentenceGap";
import type { TFunction } from "i18next";
import { BookReadError } from "@/lib/bookImport";
import { FileImportTooLargeError, type FileImportConversion } from "@/lib/fileImportSources";
import { PdfReadError } from "@/lib/pdfDocument";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { SpreadsheetReadError } from "@/lib/spreadsheetImport";
import { XlsReadError } from "@/lib/xlsWorkbook";
import { ZipEntryTooLargeError, ZipReadError } from "@/lib/zipArchiveReader";
import { workspaceImportBounds } from "@/workspaceImportWire.generated";

// What a converted file left out: parts of a PDF, and files it uses that
// weren't brought in — named, the first few in the note and all in `details`,
// one a line, which the import's end and its log page count and list
// (workspace_import_missing_files.go).
const NAMES_SHOWN = 5;
export function fileImportNotes(converted: FileImportConversion, t: TFunction): { message?: string; details?: string } {
  const notes: string[] = [];
  if (converted.omitted) notes.push(t("importDialog:batch.pdfOmitted", { count: converted.omitted }));
  const names = converted.leftOut ?? [];
  if (names.length) {
    const shown = listed(names.slice(0, NAMES_SHOWN).map(fileNameInLine));
    notes.push(t("importDialog:batch.filesLeftOut", {
      count: names.length,
      names: names.length > NAMES_SHOWN ? t("importDialog:batch.moreNames", { names: shown, count: names.length - NAMES_SHOWN }) : shown,
    }));
  }
  return notes.length ? { message: notes.join(" · "), ...(names.length ? { details: namesWithin(names) } : {}) } : {};
}

/** The names a line each, as many whole ones as the server keeps of a note. */
function namesWithin(names: readonly string[]) {
  const lines: string[] = [];
  let runes = 0;
  for (const name of names.map((each) => each.replace(/\s+/g, " ").trim()).filter(Boolean)) {
    const length = [...name].length + (lines.length ? 1 : 0);
    if (runes + length > workspaceImportBounds.batchNoteRunes) break;
    lines.push(name);
    runes += length;
  }
  return lines.join("\n");
}

/** Why a file couldn't be converted or imported, in the reader's words. */
export function fileImportFailure(caught: unknown, t: TFunction) {
  if (caught instanceof FileImportTooLargeError || caught instanceof ZipEntryTooLargeError) return t("importDialog:batch.tooLarge");
  // A PDF that can't be opened is said as any file that can't be read; one
  // that opens with no text on its pages, as a scan.
  if (caught instanceof PdfReadError) {
    return t(caught.reason === "encrypted" ? "importDialog:batch.pdfEncrypted"
      : caught.reason === "no_text" ? "importDialog:batch.pdfNoText"
      : caught.reason === "malformed" ? "importDialog:batch.unreadable" : "importDialog:batch.pdfUnreadable");
  }
  if (caught instanceof SpreadsheetReadError || caught instanceof BookReadError || caught instanceof XlsReadError || caught instanceof ZipReadError
    || (caught instanceof Error && /Word document/.test(caught.message))) return t("importDialog:batch.unreadable");
  return productErrorMessage(caught, "workspaceImport.start");
}
