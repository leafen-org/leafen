import { readText } from "../../../shared-web/src/readText";
import { listZipEntries } from "./zipArchiveReader";

/**
 * What a file given as a CSV really is, by its first bytes, wherever one is
 * read (the CSV window, a database's merge, files dropped to import, a ZIP's
 * entries): banks and shops hand out workbooks, some named ".csv", whose
 * bytes read as a table of broken letters. Null for a text, whatever its
 * letters and separators are.
 */
export type NotCsvKind = "excel" | "spreadsheet" | "other";

/** A file read as a CSV that is something else; its words say what to do. */
export class NotCsvError extends Error {
  constructor(readonly kind: NotCsvKind) {
    super(`The file is not a CSV (${kind}).`);
  }
}

/** Enough to tell a text from anything else. */
const START_BYTES = 4096;
// A ZIP's first entry, or the end of one with none; and the container Excel, Word and Hangul kept documents in before.
const ZIP = [[0x50, 0x4b, 0x03, 0x04], [0x50, 0x4b, 0x05, 0x06]];
const COMPOUND = [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1];
const PDF = [0x25, 0x50, 0x44, 0x46, 0x2d];

const begins = (bytes: Uint8Array, mark: readonly number[]) => mark.every((byte, index) => bytes[index] === byte);

export async function notCsvKind(file: Blob, name = ""): Promise<NotCsvKind | null> {
  const start = new Uint8Array(await file.slice(0, START_BYTES).arrayBuffer());
  if (ZIP.some((mark) => begins(start, mark))) return zipKind(file);
  if (begins(start, COMPOUND)) return /\.(docx?|pptx?|hwpx?)$/i.test(name) ? "other" : "excel";
  if (begins(start, PDF)) return "other";
  const told = readText(start, file.size > start.length);
  if (told?.letters.startsWith("utf-16")) return null;
  // Every letter's bytes in the ways a text is written are past the controls, which other files are full of.
  let controls = 0;
  for (const byte of start) if (byte < 0x20 && !(byte >= 0x09 && byte <= 0x0d) && byte !== 0x1b) controls += 1;
  if (controls * 50 > start.length) return "other";
  // A web page's table that a site hands out as ".xls", which Excel opens as one.
  return /^\s*(<!doctype html|<html|<table|<\?xml)[\s>]/i.test((told?.text ?? "").replace(/^\ufeff/, "")) ? /\.xls$/i.test(name) ? "excel" : "other" : null;
}

/** A ZIP by what is in it: Excel's workbook, another program's, or anything else. */
async function zipKind(file: Blob): Promise<NotCsvKind> {
  try {
    const entries = await listZipEntries(file), names = entries.map((entry) => entry.name);
    if (names.some((name) => name.startsWith("xl/"))) return "excel";
    if (names.some((name) => /^Index\/.*\.iwa$|^Index\.zip$/.test(name))) return "spreadsheet";
    const says = entries.find((entry) => entry.name === "mimetype");
    return says && /spreadsheet/.test(new TextDecoder().decode(await says.read())) ? "spreadsheet" : "other";
  } catch {
    return "other";
  }
}
