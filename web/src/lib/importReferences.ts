import { composedWords } from "./composedPastes";
import { markdownLines } from "./importMarkdownLines";
import { escapeImportMarkdown, importParagraphText } from "./importMarkdownText";

/**
 * References between documents imported together. A document's relative
 * link to another imported document becomes a page mention, and its
 * relative image or file becomes an uploaded workspace file: the importer
 * reads [text](leafen-page:<page ID>) as a mention, ![alt](leafen-file:<file ID>)
 * as an image wherever it stands (workspace_import_markdown_pictures.go), a
 * line holding only [name](leafen-file:<file ID>) as a file block, and a line
 * holding only [title](leafen-subpage:<page ID>) as
 * the place of the document's own sub-page. A file that couldn't be uploaded
 * keeps its place: ![alt](leafen-file-missing:<its name>) or
 * [name](leafen-file-missing:<its name>) is an empty image or file block
 * naming it, which the file can be added into again.
 */

export type ImportReference =
  // `sub`: the document's own sub-page, which a line naming it alone puts there.
  | { kind: "page"; pageId: string; sub?: boolean }
  // `missing`: a file that couldn't be brought in, its fileId "", whose place stays.
  | { kind: "image" | "file"; fileId: string; name: string; missing?: true };

export type ImportReferenceMap = ReadonlyMap<string, ImportReference>;

export type ImportAssetUploader = (name: string, bytes: Uint8Array | Blob) => Promise<ImportReference | null>;

/** The names of a document's files that weren't brought in (not readable,
 * or refused on upload), for its import to report. */
export type ImportLeftOut = Set<string>;

const CONTENT_TYPES: Record<string, string> = {
  png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", gif: "image/gif", webp: "image/webp", bmp: "image/bmp",
  avif: "image/avif", heic: "image/heic", pdf: "application/pdf", mp4: "video/mp4", mov: "video/quicktime",
  webm: "video/webm", mp3: "audio/mpeg", wav: "audio/wav", m4a: "audio/mp4", zip: "application/zip",
  csv: "text/csv", txt: "text/plain", docx: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
  xlsx: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
  pptx: "application/vnd.openxmlformats-officedocument.presentationml.presentation",
};

export function importAssetContentType(name: string) {
  return CONTENT_TYPES[name.split(".").pop()?.toLowerCase() ?? ""] ?? "application/octet-stream";
}

/** A link written relative to the document, not a web, mail, data or in-page address. */
export function isRelativeImportHref(href: string) {
  const value = href.trim();
  return Boolean(value) && !/^[a-z][a-z0-9+.-]*:/i.test(value) && !value.startsWith("#") && !value.startsWith("//");
}

/** Resolves a relative link against a directory inside an archive, whose names are composed (zipArchiveReader.ts). */
export function resolveArchivePath(directory: string, href: string): string | null {
  let path = href.trim().split("#")[0]!.split("?")[0]!;
  try {
    path = decodeURIComponent(path);
  } catch {
    // A malformed escape is read as written.
  }
  path = composedWords(path);
  const parts = path.startsWith("/") ? [] : directory.split("/").filter(Boolean);
  for (const part of path.split("/")) {
    if (!part || part === ".") continue;
    if (part === "..") {
      if (parts.length === 0) return null;
      parts.pop();
    } else parts.push(part);
  }
  return parts.length ? parts.join("/") : null;
}

/** A page reference's address: a mention, or the place of the document's own sub-page. */
export function pageReference(reference: Extract<ImportReference, { kind: "page" }>) {
  return `${reference.sub ? "leafen-subpage" : "leafen-page"}:${reference.pageId}`;
}

/** A file that couldn't be brought in, an image or a file by its name's kind: its place stays, named. */
export function missingFileReference(name: string): Extract<ImportReference, { fileId: string }> {
  return { kind: importAssetContentType(name).startsWith("image/") ? "image" : "file", fileId: "", name, missing: true };
}

/** The importer's line for an uploaded image or file; an image's `words` show under it and are its alt text. */
export function importFileLine(reference: Extract<ImportReference, { fileId: string }>, text: string, words = "") {
  const label = escapeImportMarkdown(text.trim() || reference.name);
  if (reference.missing) {
    const place = `leafen-file-missing:${encodeURIComponent(reference.name).replace(/[()]/g, (mark) => (mark === "(" ? "%28" : "%29"))}`;
    return reference.kind === "image" ? `![${label}](${place})` : `[${label}](${place})`;
  }
  if (reference.kind !== "image") return `[${label}](leafen-file:${reference.fileId})`;
  const title = words.trim() ? ` "${words.trim().replace(/["\\]/g, "\\$&")}"` : "";
  return `![${label}](leafen-file:${reference.fileId}${title})`;
}

/**
 * A Markdown link or image: its words, and its address, which may hold
 * parentheses in pairs, as CommonMark reads it — an export names a second
 * page or database of a title "Name (1)" and writes its address with them as
 * they are (2026-11-13: such a link stayed as words and its database went
 * to the top of its page) — and in angle brackets spaces too
 * ("[Note](<Note 1.md>)"). Its words hold no bracket of their own, so of a
 * picture in a link ("[![](a.png)](address)") the picture is read. One whose
 * first bracket is escaped is letters.
 */
const LINK = String.raw`(?=!?\[)(?<!(?:^|[^\\])(?:\\\\)*\\)(!?)\[((?:\\.|[^[\]\\])*)\]\(\s*<?((?<=<)[^<>]+(?=>)|(?:[^()\s>]|\([^()\s>]*\))+)>?(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)`;

const LONE_REFERENCE = new RegExp(`^${LINK}$`);

const MARKDOWN_LINK = new RegExp(LINK, "g");

/** Inline code: from a run of backticks to the next of as many. */
const INLINE_CODE = String.raw`(?<!\`)(\`+)(?!\`).*?(?<!\`)\1(?!\`)`;

/** A line's inline code, whose links are its letters, or a link: its code's run, or its mark, words and address. */
const CODE_OR_LINK = new RegExp(`${INLINE_CODE}|${LINK}`, "g");

/** Each line of a Markdown document that is no code block, its inline code left out, and the links and pictures in it. */
export function markdownWords(markdown: string) {
  return markdownLines(markdown).filter(({ code }) => !code).map(({ line }) => {
    const words = line.replace(new RegExp(INLINE_CODE, "g"), " ");
    return { words, links: Array.from(words.matchAll(MARKDOWN_LINK), (match) => ({ image: match[1] === "!", href: match[3]! })) };
  });
}

/** The relative links and images a Markdown document refers to. */
export function markdownReferenceHrefs(markdown: string) {
  const hrefs = new Set<string>();
  for (const { line, code } of markdownLines(markdown)) {
    if (code) continue;
    for (const match of line.matchAll(CODE_OR_LINK)) {
      if (!match[1] && isRelativeImportHref(match[4]!)) hrefs.add(match[4]!);
    }
  }
  return [...hrefs];
}

/** A table's second line: cells of dashes, in a list item or a quote too. */
const TABLE_DELIMITER = /^[\s>]*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$/;

/** For each line of a table, its table's last line and what its lines start with. */
function markdownTables(lines: readonly { line: string; code: boolean }[]) {
  const tables = new Map<number, { last: number; lead: string }>();
  for (let index = 1; index < lines.length; index += 1) {
    const { line, code } = lines[index]!;
    const header = lines[index - 1]!;
    if (code || header.code || !line.includes("|") || !header.line.includes("|") || !TABLE_DELIMITER.test(line)) continue;
    let last = index;
    while (last + 1 < lines.length && !lines[last + 1]!.code && /[^\s>]/.test(lines[last + 1]!.line)) last += 1;
    const table = { last, lead: /^[\s>]*/.exec(line)?.[0] ?? "" };
    for (let row = index - 1; row <= last; row += 1) tables.set(row, table);
    index = last;
  }
  return tables;
}

/**
 * Rewrites a Markdown document's relative links: another document becomes a
 * page mention, an image stays where it stands, for the importer to place
 * as it places any picture, and a file moves to its own line after the
 * text, one in a table after the table, whose rows stay its rows.
 */
export function rewriteMarkdownReferences(markdown: string, references: ImportReferenceMap) {
  if (references.size === 0) return markdown;
  const lines = markdownLines(markdown);
  const tables = markdownTables(lines);
  let held: string[] = [];
  return lines.map(({ line, code }, index) => {
    if (code) return line;
    // A line holding one image or one file alone: an image keeps its words as a paragraph
    // above it and under it as its caption, and a file is one block named as
    // the file, its link's words left out.
    const lone = LONE_REFERENCE.exec(line.trim());
    const reference = lone ? references.get(lone[3]!) : undefined;
    if (lone && reference && reference.kind !== "page" && Boolean(lone[1]) === (reference.kind === "image")) {
      const leading = /^\s*/.exec(line)?.[0] ?? "";
      if (reference.kind === "file") return `${leading}${importFileLine(reference, "")}`;
      const words = lone[2]!.replace(/\\(.)/g, "$1").trim();
      const image = `${leading}${importFileLine(reference, words, words)}`;
      return words ? `${leading}${importParagraphText(words)}\n\n${image}` : image;
    }
    const after: string[] = [];
    const rewritten = line.replace(CODE_OR_LINK, (whole, code: string | undefined, image: string, text: string, href: string) => {
      const reference = code ? undefined : references.get(href);
      if (!reference) return whole;
      if (reference.kind === "page") return image ? whole : `[${text}](${pageReference(reference)})`;
      const file = importFileLine(reference, text.replace(/\\(.)/g, "$1"));
      if (image && reference.kind === "image") return file;
      after.push(file);
      return image ? "" : text;
    });
    const table = tables.get(index);
    if (table) {
      held.push(...after);
      if (index !== table.last) return rewritten;
      const files = held;
      held = [];
      return [rewritten, ...files.map((entry) => `${table.lead}${entry}`)].join(`\n${table.lead.trimEnd()}\n`);
    }
    if (after.length === 0) return rewritten;
    const leading = /^\s*/.exec(line)?.[0] ?? "";
    // A list item's files sit under the item.
    const indent = /^\s*(?:[-*+]|\d+[.)])\s/.test(line) ? `${leading}  ` : leading;
    const text = `${leading}${rewritten.slice(leading.length).replace(/ {2,}/g, " ")}`;
    return [text.trim() ? text : "", ...after.map((entry) => `${indent}${entry}`)]
      .filter((part, index) => index > 0 || part).join("\n\n");
  }).join("\n");
}
