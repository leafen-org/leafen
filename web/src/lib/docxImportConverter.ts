import { importFileLine, missingFileReference, resolveArchivePath, type ImportAssetUploader, type ImportLeftOut, type ImportReference } from "./importReferences";
import { listZipEntries, ZipReadError } from "./zipArchiveReader";
import { escapeImportMarkdown } from "./importMarkdownText";
import { blocksToMarkdown, HEADER_ROW, wrapInline, type Block } from "./importMarkdownBlocks";
import { linkText } from "./htmlImportText";
import { PLAIN_TEXT, textStyleMark } from "./htmlImportColors";
import {
  docxAttribute as attribute, docxChild as child, docxChildren as children, docxPictureWidth, docxRunFlag, docxStyleNumbering,
  docxUnderline, readDocxStyles, type DocxStyle,
} from "./docxImportStyles";

/**
 * Turns a Word document into the block Markdown the workspace importer
 * reads (importMarkdownBlocks.ts): its title and headings (a fifth level and
 * below the fourth), paragraphs, bulleted and numbered lists by its
 * numbering, a paragraph's own or its style's (docxImportStyles.ts) at a
 * level its list defines — a paragraph numbered by none (numbering 0, a list
 * or level the document doesn't define) right after a list item goes on in
 * that item, as a paragraph inside it — quotes,
 * tables, and embedded pictures after their paragraph, at their own width
 * (docxPictureWidth); bold, italic, strikethrough and
 * web links as inline Markdown, and an underline as its mark, each a run's
 * own or its character style's.
 */

type DocxContext = {
  bulletLists: Set<string>;
  /** Each list's levels the document defines, as "numId:level". */
  listLevels: Set<string>;
  /** The level of the list item the last paragraph was or went on, null after anything else. */
  itemIndent: number | null;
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
      let text = Array.from(node.children).filter((part) => part.localName !== "rPr")
        .map((part) => docxRunText(part, context)).join("");
      const flag = (name: string) => docxRunFlag(properties, name, context.styles);
      if (flag("strike") || flag("dstrike")) text = wrapInline(text, "~~");
      if (flag("i")) text = wrapInline(text, "*");
      if (flag("b")) text = wrapInline(text, "**");
      if (text && docxUnderline(properties, context.styles)) {
        text = `${textStyleMark({ ...PLAIN_TEXT, underline: true })}${text}${textStyleMark(PLAIN_TEXT)}`;
      }
      return text;
    }
    case "tab":
      return "\t";
    case "br":
    case "cr":
      return "\n";
    case "hyperlink": {
      const inner = Array.from(node.children).map((part) => docxRunText(part, context)).join("");
      return linkText(inner, context.links.get(node.getAttribute("r:id") ?? "") ?? null);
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

/**
 * What a paragraph's style makes it, by the style's id or its name ("heading
 * 1" where Word in another language names its id otherwise): a heading of a
 * level, a quote, or none.
 */
function docxStyleKind(styleId: string, context: DocxContext) {
  for (const key of [styleId, context.styles.get(styleId)?.name ?? ""].map((value) => value.toLowerCase().replace(/\s+/g, ""))) {
    const heading = /^(title|heading(\d))$/.exec(key);
    if (heading) return { heading: heading[1] === "title" ? 1 : Math.min(Number(heading[2]) || 1, 4) };
    if (key === "quote" || key === "intensequote") return { quote: true };
  }
  return {};
}

function docxParagraph(paragraph: Element, context: DocxContext): Block | null {
  const properties = child(paragraph, "pPr");
  const styleId = attribute(child(properties, "pStyle"), "val");
  const kind = docxStyleKind(styleId, context);
  const text = Array.from(paragraph.children)
    .filter((part) => part.localName !== "pPr")
    .map((part) => docxRunText(part, context)).join("")
    .split("\n").map((line) => line.replace(/[ \t ]+/g, " ").trim()).filter(Boolean).join("\n");
  // A heading whose style numbers it stays a heading, as its writer meant it;
  // numbering of its own makes it a list item.
  const own = child(properties, "numPr");
  const numbering = docxStyleNumbering(own, styleId, context.styles);
  const listed = numbering && context.listLevels.has(`${numbering.numId}:${numbering.level}`) ? numbering : null;
  if (listed && (listed.own || !kind.heading)) {
    const bullet = context.bulletLists.has(`${listed.numId}:${listed.level}`);
    if (!text) return null;
    const indent = Math.min(listed.level, 8);
    context.itemIndent = indent;
    return { prefix: bullet ? "- " : "1. ", text: text.replace(/\n/g, " "), indent };
  }
  // Numbered by none of its own, right after a list item: a paragraph inside that item.
  if (own && !listed && !kind.heading && !kind.quote && context.itemIndent !== null) {
    return text ? { prefix: "", text, indent: Math.min(context.itemIndent + 1, 9) } : null;
  }
  if (text) context.itemIndent = null;
  if (kind.heading && text) {
    return { prefix: `${"#".repeat(kind.heading)} `, text: text.replace(/\n/g, " "), indent: 0 };
  }
  if (kind.quote && text) {
    return { prefix: "> ", text: text.replace(/\n/g, " "), indent: 0 };
  }
  return text ? { prefix: "", text, indent: 0 } : null;
}

function docxBody(body: Element, context: DocxContext, blocks: Block[]) {
  for (const part of Array.from(body.children)) {
    if (part.localName === "p") {
      const block = docxParagraph(part, context);
      if (block) blocks.push(block);
    } else if (part.localName === "tbl" && children(part, "tr").every((row) => children(row, "tc").length <= 1)) {
      docxColumnTable(children(part, "tr"), context, blocks);
      context.itemIndent = null;
    } else if (part.localName === "tbl") {
      const rows = children(part, "tr").map((row) => children(row, "tc").map((cell) => children(cell, "p")
        .map((paragraph) => docxParagraph(paragraph, context))
        .map((block) => (block && "text" in block ? block.text.replace(/\n/g, " ") : ""))
        .filter(Boolean).join(" "))).filter((cells) => cells.some(Boolean));
      if (rows.length) blocks.push({ rows, headers: HEADER_ROW, indent: 0 });
      context.itemIndent = null;
    } else if (part.localName === "sdt") {
      const content = child(part, "sdtContent");
      if (content) docxBody(content, context, blocks);
    }
    for (const line of context.trailing.splice(0)) blocks.push({ prefix: line, text: "", indent: 0 });
  }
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
export async function docxToImportMarkdown(file: Blob, uploadAsset?: ImportAssetUploader, leftOut?: ImportLeftOut) {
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
    bulletLists: new Set(), listLevels: new Set(), itemIndent: null, styles: readDocxStyles(parseXml(await read("word/styles.xml"))),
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
  const relationships = parseXml(await read("word/_rels/document.xml.rels"));
  for (const relationship of Array.from(relationships?.getElementsByTagName("*") ?? [])) {
    if (relationship.localName !== "Relationship") continue;
    const id = relationship.getAttribute("Id") ?? "";
    const target = relationship.getAttribute("Target") ?? "";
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
  const blocks: Block[] = [];
  docxBody(body, context, blocks);
  return blocksToMarkdown(blocks);
}
