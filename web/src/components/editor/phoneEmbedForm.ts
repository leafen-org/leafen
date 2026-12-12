import { embedDocumentKind } from "@/lib/documentKinds";
import { normalizedFileContentType } from "@/lib/fileSecurity";
import { sandboxedHtmlContentType } from "@/fileSecurityPolicy.generated";

/**
 * What a phone shows an uploaded embed as, where it isn't the frame a computer
 * draws it in, on an iPhone's Safari and an Android phone's Chrome alike: an
 * HTML, Word or PowerPoint file, the older
 * .doc and .ppt too, a card of its name and kind; a sheet (CSV, Excel) the
 * same card on an iPhone, and on another phone its frame with the file's row
 * in it ("row"). A picture, video, sound, PDF or text file stays as drawn.
 */
export function phoneEmbedForm(name: string, contentType: string, appleTouch: boolean): "card" | "row" | null {
  const type = normalizedFileContentType(contentType);
  if (type === sandboxedHtmlContentType) return "card";
  if (type === "application/msword" || type === "application/vnd.ms-powerpoint" || /\.(?:doc|ppt)$/iu.test(name.trim())) return "card";
  const drawn = embedDocumentKind(name, contentType);
  if (drawn === "docx" || drawn === "pptx") return "card";
  return drawn ? appleTouch ? "card" : "row" : null;
}

// The extensions a card's name leaves off; another file's stays in its words.
const NAMED_WITHOUT = /\.(?:html?|docx?|docm|dotx|pptx?)$/iu;

/**
 * A card's words: the file's name without its extension (a
 * sheet's keeps it), its dots, underscores and dashes as spaces, the first
 * letter raised ("qzx_plan-v2.docx" → "Qzx plan v2", "sheet.csv" → "Sheet
 * csv"); and its kind, the extension in capitals.
 */
export function phoneEmbedCardWords(name: string, contentType: string): { title: string; kind: string } {
  const trimmed = name.trim();
  const words = trimmed.replace(NAMED_WITHOUT, "").replace(/[._-]+/gu, " ").trim() || trimmed;
  const [first = "", ...rest] = Array.from(words);
  const extension = /\.([a-z0-9]+)$/iu.exec(trimmed)?.[1]
    ?? (normalizedFileContentType(contentType) === sandboxedHtmlContentType ? "html" : embedDocumentKind(name, contentType) ?? "");
  return { title: first.toLocaleUpperCase() + rest.join(""), kind: extension.toUpperCase() };
}
