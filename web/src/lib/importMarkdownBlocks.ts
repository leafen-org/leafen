import { escapeImportHeadingEnd, escapeImportLineStarts } from "./importMarkdownText";
import { blockColorMark, TEXT_EDGE } from "./htmlImportColors";
import { longestLength } from "./longLists";

/**
 * The blocks an imported HTML or Word document is read into
 * (importDocumentConverters.ts, docxImportConverter.ts) and the block
 * Markdown the workspace importer reads, which blocksToMarkdown writes them
 * as: each block a line, or a table's or a code block's lines, a block's
 * blocks inside the list item or quote holding them.
 */

export type TableHeaders = { row: boolean; column: boolean };

export type Block =
  | { prefix: string; text: string; indent: number; color?: string }
  | { code: string; language: string; indent: number }
  // With "database", an inline database whose last column holds its rows' pictures (htmlImportImageTables.ts).
  | { rows: string[][]; headers: TableHeaders; database?: boolean; indent: number };

export const HEADER_ROW: TableHeaders = { row: true, column: false };

export function collapse(value: string) {
  return value.replace(/[\s ]+/g, " ").trim();
}

const WRAPPED = new RegExp(`^(${TEXT_EDGE})([\\s\\S]*?)(${TEXT_EDGE})$`);

/** Wraps formatted text in a marker, keeping edge spaces and color marks outside it. */
export function wrapInline(inner: string, marker: string) {
  const match = WRAPPED.exec(inner);
  return match && match[2] ? `${match[1]}${marker}${match[2]}${marker}${match[3]}` : inner;
}

/**
 * A table's lines; its first cell marks the headers it has when they are no
 * header row alone, and those of a table of one column, which Markdown's
 * importer otherwise reads as its cells' blocks (workspace_import_markdown_column_table.go),
 * and says when it is a database.
 */
function tableMarkdown(rows: string[][], headers: TableHeaders, database = false) {
  const width = longestLength(rows, 1);
  // A pipe inside a cell, even in inline code, is escaped so it stays in the cell.
  const cell = (value: string) => value.replace(/\\?\|/g, (pipe) => (pipe.length === 2 ? pipe : "\\|"));
  const line = (cells: string[]) => `| ${Array.from({ length: width }, (_, column) => cell(cells[column] ?? "")).join(" | ")} |`;
  const names = [database && "database", headers.row && "header-row", headers.column && "header-column"];
  const marked = headers.row && !headers.column && width > 1 && !database ? rows[0] ?? []
    : [`[](leafen-table:${names.filter(Boolean).join(",")})${rows[0]?.[0] ?? ""}`, ...(rows[0] ?? []).slice(1)];
  return [line(marked), `|${" --- |".repeat(width)}`, ...rows.slice(1).map(line)].join("\n");
}

/** The width of a list item's marker, which its blocks stand in by. */
function markerWidth(prefix: string) {
  const marker = /^([-*+]|\d+[.)]) /.exec(prefix);
  return marker ? marker[0].length : 0;
}

/**
 * A block's words as they read: a heading's own, and every other block's
 * with each line's start escaped where it would open a block of its own.
 */
function blockWords(block: Extract<Block, { prefix: string }>) {
  return /^#{1,6} $/.test(block.prefix) ? escapeImportHeadingEnd(block.text) : escapeImportLineStarts(block.text);
}

/** What a block's lines after its first stand in by: a quote's mark, or as far as a list item writes its words. */
function blockLead(block: Block) {
  return !("prefix" in block) ? "" : block.prefix === "> " ? "> " : " ".repeat(markerWidth(block.prefix));
}

/**
 * Whether a block opens the list item written right before it, on the item's
 * own line ("- ```", "- > a", "- 1. a", "- ![](a)"): the code, quote, list or
 * picture a list item without words opens with. On the lines after an empty
 * item's mark, a blank line or a list of another mark would leave it outside
 * the item; a picture on the item's line stands first inside it
 * (workspace_import_markdown_item_pictures.go). An item a mark opens — a
 * column list, a column, a toggle, a callout, a to-do's box — isn't empty:
 * its blocks stand on lines of their own. Written on the mark's line, a
 * column list's first column was read as its words, and gone, its blocks
 * left in the list beside the other columns.
 */
function opensEmptyItem(block: Block, before: Block | undefined) {
  const marker = before && "prefix" in before ? before.prefix : "";
  if (!before || !("prefix" in before) || !marker || markerWidth(marker) !== marker.length || before.text || blockColorMark(before.color)) return false;
  if (block.indent !== before.indent + 1 || "rows" in block) return false;
  return "code" in block || block.prefix === "> " || markerWidth(block.prefix) > 0 || block.prefix.startsWith("![") && !block.text;
}

export function blocksToMarkdown(blocks: Block[]) {
  // Each level's blocks stand inside the list items and quotes holding them.
  const leads: string[] = [];
  const out: string[] = [];
  blocks.forEach((block, index) => {
    const lead = Array.from({ length: block.indent }, (_, level) => leads[level] ?? "  ").join("");
    leads.length = block.indent;
    leads[block.indent] = blockLead(block);
    const lines = "rows" in block ? tableMarkdown(block.rows, block.headers, block.database)
      : "code" in block ? `\`\`\`${block.language}\n${block.code.replace(/\n$/, "").replace(/^```/gm, "\\`\\`\\`")}\n\`\`\``
      : `${block.prefix}${blockColorMark(block.color)}${blockWords(block).replace(/\n/g, `\n${blockLead(block)}`)}`;
    const written = lines.split("\n").map((line) => (line ? `${lead}${line}` : lead.trimEnd())).join("\n");
    if (opensEmptyItem(block, blocks[index - 1])) out[out.length - 1] += written.slice(lead.length);
    else out.push(index ? `${lead.trimEnd()}\n${written}` : written);
  });
  return out.join("\n");
}
