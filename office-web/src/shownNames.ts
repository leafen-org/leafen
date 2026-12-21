// The files the drive's answers tell the office's screens of, each named as
// its name shows (shared-web fileNames.ts): a name kept before the rule every
// file name is kept by, or one the person's own computer gave, may still hold
// a right-to-left override — "invoice\u202Efdp.exe" read as "invoiceexe.pdf" —
// and the home's lists, an editor's head and tab, a published file's page and
// every line that names a file show and say it by that rule; the drive keeps
// the name as it is.
import { readShowingFileNames } from "@leafen/shared-web/fileNames";

/**
 * An answer's JSON, each file it tells of named as its name shows: a file,
 * a folder, a version or a published file — any object with a MIME type —,
 * the editor's host's facts of the file it opens (WOPI's BaseFileName) and
 * the copy it saved beside it (its Name).
 */
export function readOfficeAnswer(text: string): unknown {
  return readShowingFileNames(text, isFile, FILE_NAMES);
}
const isFile = (one: Record<string, unknown>) =>
  typeof one.mimeType === "string" || typeof one.BaseFileName === "string" || (typeof one.Name === "string" && typeof one.Url === "string");
const FILE_NAMES = ["name", "originalFilename", "BaseFileName", "Name"] as const;

/** A response's JSON read so (readOfficeAnswer). */
export const officeJson = async <T>(response: Response): Promise<T> => readOfficeAnswer(await response.text()) as T;
