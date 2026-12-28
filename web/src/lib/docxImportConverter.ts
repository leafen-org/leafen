import { importFileLine, missingFileReference, resolveArchivePath, type ImportAssetUploader, type ImportLeftOut, type ImportReference } from "./importReferences";
import { docxLeftOuts } from "./importDocumentLeftOut";
import type { ImportLeftOuts } from "./importLeftOut";
import { listZipEntries, ZipReadError } from "./zipArchiveReader";
import { escapeImportMarkdown } from "./importMarkdownText";
import { blocksToMarkdown, wrapInline, type Block } from "./importMarkdownBlocks";
import { linkText, oneLine } from "./htmlImportText";
import { PLAIN_TEXT, textStyleMark } from "./htmlImportColors";
import {
  docxAttribute as attribute, docxChild as child, docxChildren as children, docxPictureWidth, docxRunFlag, docxStyleNumbering,
  docxUnderline, readDocxStyles, type DocxStyle,
} from "./docxImportStyles";

/**
 * Turns a Word document into the block Markdown the workspace importer
 * reads (importMarkdownBlocks.ts): its headings (a fifth level and below the
 * fourth), paragraphs — the title block it may open with left out
 * (docxStyleKind) — bulleted and numbered lists by its numbering, a
 * paragraph's own or its style's (docxImportStyles.ts) at a level its list
 * defines — a paragraph numbered by none (numbering 0, a list or level the
 * document doesn't define) right after a list item goes on in that item, as
 * a paragraph inside it — quotes, by their style or by the paragraph's own
 * indent from the margin (docxQuote), tables, and embedded pictures after
 * their paragraph, at their own width (docxPictureWidth); bold, italic,
 * strikethrough and web links as inline Markdown, and an underline as its
 * mark, each a run's own or its character style's; a line break as the
 * formatting it stands in makes it (docxBreaks).
 */

type DocxContext = {
  bulletLists: Set<string>;
  /** Each list's levels the document defines, as "numId:level". */
  listLevels: Set<string>;
  /** The level of the list item the last paragraph was or went on, null after anything else. */
  itemIndent: number | null;
  /** Whether the last block written is a quote's, which a quote paragraph next goes on in. */
  inQuote: boolean;
  /** Whether nothing of the body has been written yet, so a title block paragraph is still the document's opening one. */
  atStart: boolean;
  /** What each line break of the paragraph being read stands for (docxBreaks); one not in it is a line break. */
  breaks: Map<Element, string>;
  styles: Map<string, DocxStyle>;
  links: Map<string, string>;
  images: Map<string, ImportReference>;
  /** The width mark after each picture's line, "" for none. */
  imageWidths: Map<string, string>;
  trailing: string[];
};

function docxRunText(node: Element, context: DocxContext): string {
  switch (node.localName) {
    case "t":
      return escapeImportMarkdown(node.textContent ?? "");
    case "r": {
      const properties = child(node, "rPr");
      const flag = (name: string) => docxRunFlag(properties, name, context.styles);
      // Each part a paragraph break ends is formatted on its own.
      return Array.from(node.children).filter((part) => part.localName !== "rPr")
        .map((part) => docxRunText(part, context)).join("").split(PARAGRAPH_BREAK).map((words) => {
          let text = words;
          if (flag("strike") || flag("dstrike")) text = wrapInline(text, "~~");
          if (flag("i")) text = wrapInline(text, "*");
          if (flag("b")) text = wrapInline(text, "**");
          if (text && docxUnderline(properties, context.styles)) {
            text = `${textStyleMark({ ...PLAIN_TEXT, underline: true })}${text}${textStyleMark(PLAIN_TEXT)}`;
          }
          return text;
        }).join(PARAGRAPH_BREAK);
    }
    case "tab":
      return "\t";
    case "br":
      return context.breaks.get(node) ?? "\n";
    case "cr":
      // A carriage return breaks no line: the words on each side run on.
      return "";
    case "hyperlink": {
      const inner = Array.from(node.children).map((part) => docxRunText(part, context)).join("");
      const address = context.links.get(node.getAttribute("r:id") ?? "") ?? null;
      return inner.split(PARAGRAPH_BREAK).map((words) => linkText(words, address)).join(PARAGRAPH_BREAK);
    }
    case "drawing":
    case "pict": {
      // An embedded picture follows its paragraph as an uploaded image.
      for (const blip of Array.from(node.getElementsByTagName("*")).filter((part) => part.localName === "blip")) {
        const id = blip.getAttribute("r:embed") ?? "";
        const image = context.images.get(id);
        if (image && image.kind !== "page") context.trailing.push(`${importFileLine(image, "")}${context.imageWidths.get(id) ?? ""}`);
      }
      return "";
    }
    case "delText":
    case "instrText":
      return "";
    default:
      return Array.from(node.children).map((part) => docxRunText(part, context)).join("");
  }
}

/** Where a line break ends a paragraph's part: the words after it are a paragraph of their own. */
const PARAGRAPH_BREAK = "\u001e";

/** The formatting a run's words are written in (docxRunText), "" for none. */
function docxRunFormatting(properties: Element | undefined, styles: Map<string, DocxStyle>) {
  const flag = (name: string) => docxRunFlag(properties, name, styles);
  return [flag("b") && "b", flag("i") && "i", (flag("strike") || flag("dstrike")) && "s", docxUnderline(properties, styles) && "u"].filter(Boolean).join();
}

/**
 * What each line break (a text-wrapping, page or column break alike) of a
 * paragraph stands for, by the words around it. Runs one after another in
 * the same formatting — or in one link — read as one stretch of words: a
 * break in a plain stretch, or in a formatted one holding no words, ends the
 * paragraph's part there (PARAGRAPH_BREAK); a break in a formatted stretch
 * is a line break in its words, and none after its last word.
 */
function docxBreaks(paragraph: Element, styles: Map<string, DocxStyle>) {
  const stretches: { key: string; parts: Element[] }[] = [];
  const add = (key: string, parts: Element[]) => {
    const last = stretches[stretches.length - 1];
    if (last && last.key === key) last.parts.push(...parts);
    else stretches.push({ key, parts });
  };
  // A run's words and breaks; a link's, every run in it.
  const runParts = (node: Element): Element[] => node.localName === "r"
    ? Array.from(node.children).filter((part) => part.localName === "t" || part.localName === "br")
    : Array.from(node.children).flatMap(runParts);
  const read = (node: Element) => {
    for (const part of Array.from(node.children)) {
      if (part.localName === "r") add(docxRunFormatting(child(part, "rPr"), styles), runParts(part));
      else if (part.localName === "hyperlink") add(`link ${stretches.length}`, runParts(part));
      // A tracked deletion's runs are no words of the paragraph.
      else if (!["pPr", "del", "moveFrom"].includes(part.localName)) read(part);
    }
  };
  read(paragraph);
  const breaks = new Map<Element, string>();
  for (const { key, parts } of stretches) {
    let lastWord = -1;
    for (const [at, part] of parts.entries()) if (part.localName === "t" && part.textContent?.trim()) lastWord = at;
    for (const [at, part] of parts.entries()) {
      if (part.localName !== "br") continue;
      breaks.set(part, !key || lastWord < 0 ? PARAGRAPH_BREAK : at < lastWord ? "\n" : "");
    }
  }
  return breaks;
}

/**
 * What a paragraph's style makes it, by the style's id or its name ("heading
 * 1" where Word in another language names its id otherwise): a heading of a
 * level, a quote, a part of the title block a document may open with (its
 * title, subtitle, author, date or abstract — anywhere else a paragraph), or none.
 */
function docxStyleKind(styleId: string, context: DocxContext) {
  for (const key of [styleId, context.styles.get(styleId)?.name ?? ""].map((value) => value.toLowerCase().replace(/\s+/g, ""))) {
    const heading = /^heading(\d)$/.exec(key);
    if (heading) return { heading: Math.min(Number(heading[1]) || 1, 4) };
    if (key === "quote" || key === "intensequote") return { quote: true };
    if (/^(title|subtitle|author|date|abstract)$/.test(key)) return { titleBlock: true };
  }
  return {};
}

/**
 * Whether a paragraph's own indent sets it in from the margin: its start (left)
 * edge past where its first line hangs out to. Only its own indent counts —
 * one its style gives sets the whole style's text in and marks no passage —
 * and a first line or right edge set in alone doesn't.
 */
function docxIndented(properties: Element | undefined) {
  const indent = child(properties, "ind");
  const twips = (name: string) => Number(attribute(indent, name)) || 0;
  return (attribute(indent, "left") ? twips("left") : twips("start")) - twips("hanging") > 0;
}

/**
 * A quote's blocks: a paragraph opens a quote with its first part, and its
 * other parts are paragraphs inside it; one right after a quote — with
 * nothing but empty paragraphs between — goes on in that quote, each of its
 * parts a paragraph there, as a quoted passage of several paragraphs reads as one.
 */
function docxQuote(parts: string[], context: DocxContext): Block[] {
  const rest = [...parts];
  const blocks: Block[] = context.inQuote ? [] : [{ prefix: "> ", text: rest.shift()!, indent: 0 }];
  context.inQuote = true;
  return [...blocks, ...rest.map((text) => ({ prefix: "", text, indent: 1 }))];
}

/** Words' lines with their spaces gathered, empty lines left out. */
function docxLines(words: string) {
  return words.split("\n").map((line) => line.replace(/[ \t ]+/g, " ").trim()).filter(Boolean).join("\n");
}

function docxParagraph(paragraph: Element, context: DocxContext): Block[] {
  const properties = child(paragraph, "pPr");
  const styleId = attribute(child(properties, "pStyle"), "val");
  const kind = docxStyleKind(styleId, context);
  // The title block a document opens with, empty paragraphs among it, names
  // the document rather than being its words; it is left out, pictures and all.
  if (kind.titleBlock && context.atStart) return [];
  // The paragraph's parts between the line breaks that end one (docxBreaks).
  context.breaks = docxBreaks(paragraph, context.styles);
  const parts = Array.from(paragraph.children)
    .filter((part) => part.localName !== "pPr")
    .map((part) => docxRunText(part, context)).join("")
    .split(PARAGRAPH_BREAK).map(docxLines).filter(Boolean);
  context.breaks = new Map();
  // A heading whose style numbers it stays a heading, as its writer meant it;
  // numbering of its own makes it a list item.
  const own = child(properties, "numPr");
  const numbering = docxStyleNumbering(own, styleId, context.styles);
  const listed = numbering && context.listLevels.has(`${numbering.numId}:${numbering.level}`) ? numbering : null;
  if (!parts.length) return [];
  context.atStart = false;
  if (listed && (listed.own || !kind.heading)) {
    const bullet = context.bulletLists.has(`${listed.numId}:${listed.level}`);
    const indent = Math.min(listed.level, 8);
    context.itemIndent = indent;
    context.inQuote = false;
    // The item's words are its first part; its other parts are paragraphs inside it.
    return parts.map((text, at) => (at ? { prefix: "", text, indent: Math.min(indent + 1, 9) } : { prefix: bullet ? "- " : "1. ", text, indent }));
  }
  // Numbered by none of its own, right after a list item: paragraphs inside that item.
  if (own && !listed && !kind.heading && !kind.quote && context.itemIndent !== null) {
    const indent = Math.min(context.itemIndent + 1, 9);
    return parts.map((text) => ({ prefix: "", text, indent }));
  }
  context.itemIndent = null;
  // Numbering of its own, even none, keeps an indented paragraph a paragraph.
  if (kind.quote || !kind.heading && !own && docxIndented(properties)) return docxQuote(parts, context);
  context.inQuote = false;
  // A heading is one block: every line break in it a line of it.
  if (kind.heading) return [{ prefix: `${"#".repeat(kind.heading)} `, text: oneLine(parts.join("\n")), indent: 0 }];
  return parts.map((text) => ({ prefix: "", text, indent: 0 }));
}

function docxBody(body: Element, context: DocxContext, blocks: Block[]) {
  for (const part of Array.from(body.children)) {
    if (part.localName === "p") {
      blocks.push(...docxParagraph(part, context));
    } else if (part.localName === "tbl" && children(part, "tr").every((row) => children(row, "tc").length <= 1)) {
      context.atStart = false;
      docxColumnTable(children(part, "tr"), context, blocks);
      context.itemIndent = null;
      context.inQuote = false;
    } else if (part.localName === "tbl") {
      context.atStart = false;
      // The rows Word repeats as the table's head lead it.
      const all = children(part, "tr");
      const head = all.filter(docxHeadRow);
      // A cell's words are its paragraphs', each a line of it, as is each line break in them.
      const rows = [...head, ...all.filter((row) => !docxHeadRow(row))].map((row) => children(row, "tc").map((cell) => oneLine(children(cell, "p")
        .flatMap((paragraph) => docxParagraph(paragraph, context))
        .map((block) => ("text" in block ? block.text : ""))
        .filter(Boolean).join("\n")))).filter((cells) => cells.some(Boolean));
      if (rows.length) blocks.push({ rows, headers: { row: head.length > 0 || docxLooksFirstRow(part), column: false }, indent: 0 });
      context.itemIndent = null;
      context.inQuote = false;
    } else if (part.localName === "sdt") {
      const content = child(part, "sdtContent");
      if (content) docxBody(content, context, blocks);
    }
    // A picture's line ends the quote before it.
    for (const line of context.trailing.splice(0)) {
      blocks.push({ prefix: line, text: "", indent: 0 });
      context.inQuote = false;
      context.atStart = false;
    }
  }
}

/** Whether Word repeats a row at the top of each page as the table's head (w:tblHeader, whatever value it gives). */
function docxHeadRow(row: Element) {
  return child(child(row, "trPr"), "tblHeader") !== undefined;
}

/**
 * Whether a table's own look turns on its first row's formatting: a look
 * that names no first row does, one that names it does only as a number
 * above 0. A table without a look of its own has none, and a look's first
 * column makes no header column.
 */
function docxLooksFirstRow(table: Element) {
  const look = child(child(table, "tblPr"), "tblLook");
  if (!look) return false;
  const named = look.getAttribute("w:firstRow") ?? look.getAttribute("firstRow");
  return named === null || Number.parseInt(named, 10) > 0;
}

/**
 * A table of one column, read as the HTML import reads one
 * (importDocumentConverters.ts), since a one-column table is a layout rather
 * than a table: each row is its cell's paragraphs and a divider after them; the runs of a
 * paragraph in one formatting, and each link, are a paragraph of their own,
 * a line break between them none.
 */
function docxColumnTable(rows: Element[], context: DocxContext, blocks: Block[]) {
  const key = (part: Element) => {
    if (part.localName === "hyperlink") return part;
    const properties = child(part, "rPr");
    return part.localName === "r" ? [...["b", "i", "strike", "dstrike"].map((name) => (docxRunFlag(properties, name, context.styles) ? name : "")),
      docxUnderline(properties, context.styles) ? "u" : ""].join() : "";
  };
  for (const row of rows) {
    for (const paragraph of children(children(row, "tc")[0] ?? row, "p")) {
      const parts: Element[][] = [];
      for (const part of Array.from(paragraph.children).filter((node) => node.localName !== "pPr")) {
        const last = parts[parts.length - 1];
        if (last && key(last[0]!) === key(part)) last.push(part);
        else parts.push([part]);
      }
      for (const part of parts) {
        const lines = part.map((run) => docxRunText(run, context)).join("").split("\n");
        for (const line of lines.map((words) => words.replace(/[ \t ]+/g, " ").trim()).filter(Boolean)) blocks.push({ prefix: "", text: line, indent: 0 });
        for (const line of context.trailing.splice(0)) blocks.push({ prefix: line, text: "", indent: 0 });
      }
    }
    blocks.push({ prefix: "---", text: "", indent: 0 });
  }
}

function parseXml(bytes: Uint8Array | undefined) {
  if (!bytes) return null;
  const parsed = new DOMParser().parseFromString(new TextDecoder("utf-8").decode(bytes), "application/xml");
  return parsed.getElementsByTagName("parsererror").length > 0 ? null : parsed;
}

/**
 * Converts a Word .docx file; throws when it is not a Word document. Its
 * embedded pictures are uploaded through `uploadAsset` when one is given.
 */
export async function docxToImportMarkdown(file: Blob, uploadAsset?: ImportAssetUploader, leftOut?: ImportLeftOut, left?: ImportLeftOuts) {
  let entries;
  try {
    entries = await listZipEntries(file);
  } catch (error) {
    if (error instanceof ZipReadError) throw new Error("The file is not a Word document.");
    throw error;
  }
  const read = async (name: string) => entries.find((entry) => entry.name === name)?.read();
  const document = parseXml(await read("word/document.xml"));
  const body = document ? Array.from(document.getElementsByTagName("*")).find((node) => node.localName === "body") : undefined;
  if (!document || !body) throw new Error("The file is not a Word document.");
  const context: DocxContext = {
    bulletLists: new Set(), listLevels: new Set(), itemIndent: null, inQuote: false, atStart: true, breaks: new Map(),
    styles: readDocxStyles(parseXml(await read("word/styles.xml"))),
    links: new Map(), images: new Map(), imageWidths: new Map(), trailing: [],
  };
  const numbering = parseXml(await read("word/numbering.xml"));
  if (numbering) {
    const abstractLevels = new Map<string, { all: Set<number>; bullets: Set<number> }>();
    // A pattern that only names a list style takes the levels of the pattern that style is.
    const styleLinks = new Map<string, string>();
    const linked = new Map<string, string>();
    for (const abstract of Array.from(numbering.getElementsByTagName("*")).filter((node) => node.localName === "abstractNum")) {
      const id = attribute(abstract, "abstractNumId");
      const levels = { all: new Set<number>(), bullets: new Set<number>() };
      for (const level of children(abstract, "lvl")) {
        const at = Number(attribute(level, "ilvl") || 0);
        levels.all.add(at);
        if (attribute(child(level, "numFmt"), "val") === "bullet") levels.bullets.add(at);
      }
      abstractLevels.set(id, levels);
      if (child(abstract, "styleLink")) styleLinks.set(attribute(child(abstract, "styleLink"), "val"), id);
      if (child(abstract, "numStyleLink")) linked.set(id, attribute(child(abstract, "numStyleLink"), "val"));
    }
    const patternLevels = (id: string) => {
      const own = abstractLevels.get(id);
      const style = linked.get(id);
      return own?.all.size || style === undefined ? own : abstractLevels.get(styleLinks.get(style) ?? "");
    };
    for (const number of Array.from(numbering.getElementsByTagName("*")).filter((node) => node.localName === "num")) {
      const numId = attribute(number, "numId");
      const levels = patternLevels(attribute(child(number, "abstractNumId"), "val"));
      for (const level of levels?.all ?? []) context.listLevels.add(`${numId}:${level}`);
      for (const level of levels?.bullets ?? []) context.bulletLists.add(`${numId}:${level}`);
      // A level the list writes out over its pattern is one it defines too.
      for (const override of children(number, "lvlOverride")) {
        const level = child(override, "lvl");
        if (!level) continue;
        const at = Number(attribute(override, "ilvl") || 0);
        context.listLevels.add(`${numId}:${at}`);
        if (attribute(child(level, "numFmt"), "val") === "bullet") context.bulletLists.add(`${numId}:${at}`);
        else context.bulletLists.delete(`${numId}:${at}`);
      }
    }
  }
  const pictures = new Map<string, string>();
  const relationships = parseXml(await read("word/_rels/document.xml.rels"));
  for (const relationship of Array.from(relationships?.getElementsByTagName("*") ?? [])) {
    if (relationship.localName !== "Relationship") continue;
    const id = relationship.getAttribute("Id") ?? "";
    const target = relationship.getAttribute("Target") ?? "";
    if (/\/image$/.test(relationship.getAttribute("Type") ?? "")) pictures.set(id, target);
    if (relationship.getAttribute("TargetMode") === "External") {
      context.links.set(id, target);
    } else if (uploadAsset && /\/image$/.test(relationship.getAttribute("Type") ?? "")) {
      // Every picture, one after another; one that can't be read or
      // uploaded is named in the import's report.
      const path = resolveArchivePath("word", target);
      const entry = path ? entries.find((candidate) => candidate.name === path) : undefined;
      if (!entry) continue;
      const name = entry.name.split("/").pop() ?? "image";
      const picture = await entry.blob().catch(() => null);
      const reference = picture ? await uploadAsset(name, picture) : null;
      // Refused, its place stays after its paragraph, named, and it is reported.
      context.images.set(id, reference ?? missingFileReference(name));
      if (!reference) leftOut?.add(name);
      else context.imageWidths.set(id, await docxPictureWidth(picture!));
    }
  }
  if (left) await docxLeftOuts(entries, body, pictures, context.images, left);
  const blocks: Block[] = [];
  docxBody(body, context, blocks);
  return blocksToMarkdown(blocks);
}
