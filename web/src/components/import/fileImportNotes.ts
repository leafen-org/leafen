import { fileNameInLine } from "../../../../shared-web/src/fileNames";
import { listed } from "@/lib/sentenceGap";
import type { TFunction } from "i18next";
import { BookReadError } from "@/lib/bookImport";
import { NotCsvError } from "@/lib/csvFileKind";
import { FileImportTooLargeError, type FileImportConversion } from "@/lib/fileImportSources";
import { PdfReadError } from "@/lib/pdfDocument";
import { productErrorMessage } from "@/lib/productErrorPresentation";
import { SpreadsheetReadError } from "@/lib/spreadsheetImport";
import { XlsReadError } from "@/lib/xlsWorkbook";
import { ZipEntryTooLargeError, ZipReadError } from "@/lib/zipArchiveReader";
import { workspaceImportBounds, type WorkspaceImportBatchDocumentInput } from "@/workspaceImportWire.generated";

// What a converted file left out: parts of a PDF and its pages with words
// that couldn't be read, and files it uses that
// weren't brought in — named, the first few in the note and all in `details`,
// one a line, which the import's end and its log page count and list
// (workspace_import_missing_files.go). Everything of it that couldn't come in
// as it was goes with it by kind (importLeftOut.ts), which they list too.
const NAMES_SHOWN = 5;
const RUNS_SHOWN = 10;
export function fileImportNotes(converted: FileImportConversion, t: TFunction): Pick<WorkspaceImportBatchDocumentInput, "message" | "details" | "leftOut"> {
  const notes: string[] = [];
  const unread = converted.unreadPages ?? [];
  const omitted = (converted.omitted ?? 0) - unread.length;
  if (omitted) notes.push(t("importDialog:batch.pdfOmitted", { count: omitted }));
  if (unread.length) notes.push(t("importDialog:batch.pdfUnreadPages", { count: unread.length, pages: pageRanges(unread) }));
  const names = converted.leftOut ?? [];
  if (names.length) {
    const shown = listed(names.slice(0, NAMES_SHOWN).map(fileNameInLine));
    notes.push(t("importDialog:batch.filesLeftOut", {
      count: names.length,
      names: names.length > NAMES_SHOWN ? t("importDialog:batch.moreNames", { names: shown, count: names.length - NAMES_SHOWN }) : shown,
    }));
  }
  return {
    ...(notes.length ? { message: notes.join(" · ") } : {}), ...(names.length ? { details: namesWithin(names) } : {}),
    ...(converted.lost ? { leftOut: converted.lost } : {}),
  };
}

/** Page numbers as a person writes them ("2, 5–7"), the first few runs of many. */
function pageRanges(pages: readonly number[]) {
  const runs: Array<[first: number, last: number]> = [];
  for (const page of pages) {
    const run = runs.at(-1);
    if (run && page === run[1] + 1) run[1] = page;
    else runs.push([page, page]);
  }
  const shown = runs.slice(0, RUNS_SHOWN).map(([first, last]) => (first === last ? `${first}` : `${first}–${last}`));
  return [...shown, ...(runs.length > RUNS_SHOWN ? ["…"] : [])].join(", ");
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
  if (caught instanceof NotCsvError) return t(`importDialog:csvWindow.notCsv.${caught.kind}`);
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
