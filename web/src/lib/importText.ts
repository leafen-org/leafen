import { readShownText } from "../../../shared-web/src/readText";

/**
 * A text file's characters as its writer saved them, the one way every import
 * reads a text file (Markdown, plain text, CSV and the like, HTML, OPML), as
 * every screen shows a text (shared-web/src/readText.ts): UTF-8, UTF-16 with
 * or without its mark, Korean CP949, Japanese Shift_JIS or Chinese GBK; a UTF-8
 * text with a few broken bytes — one saved cut short, logs joined — keeps its
 * words, each broken byte a "�"; else Windows-1252, so no character turns into "�".
 */
export async function readImportText(file: Pick<Blob, "arrayBuffer">) {
  return readShownText(new Uint8Array(await file.arrayBuffer())).text;
}
