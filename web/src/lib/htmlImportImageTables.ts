import { escapeImportMarkdown } from "./importMarkdownText";
import type { Block } from "./importMarkdownBlocks";
import { cellLines } from "./htmlImportCellLines";
import { oneLine, paragraphText, type HtmlContext } from "./htmlImportText";
import { longestLength } from "./longLists";

/**
 * A table holding a picture anywhere — a cell, its head, a link, bold, a
 * paragraph in a cell — in a document that is no export is an inline database
 * at its place, which the importer makes of the table the mark
 * [](leafen-table:database) opens, as it makes one of a Markdown file's own
 * (workspace_import_markdown_picture_tables.go): what its columns are named,
 * their types, its title and its rows are decided there. Here its cells'
 * words are read as any table's, the pictures' places left as the spaces
 * around them were, and each row's pictures, in its cells' order, go in a
 * last column. A table of more than one row names the columns by its first,
 * whose pictures stand as pictures right before the database, so none is
 * lost. A picture is the file the import uploaded for it, or else the address
 * written. A table of a single column is its cells' blocks
 * (columnTableBlocks).
 */
export function holdsImageTable(table: Element, context: HtmlContext) {
  return context.breaks && Boolean(table.querySelector("img"));
}

type DatabaseCell = { words: string; files: string[]; pictures: string[] };

export function imageTableBlocks(table: Element, indent: number, blocks: Block[], context: HtmlContext) {
  const rows = Array.from(table.querySelectorAll("tr")).map((row) => Array.from(row.children).map((cell) => databaseCell(cell, context)));
  if (!rows.length) return;
  const named = rows.length > 1;
  const width = longestLength(rows);
  if (named) for (const line of rows[0]!.flatMap((cell) => cell.pictures)) blocks.push({ prefix: line, text: "", indent });
  const lines = rows.map((cells, index) => [
    ...Array.from({ length: width }, (_, column) => cells[column]?.words ?? ""),
    named && !index ? "" : cells.flatMap((cell) => cell.files).join(" "),
  ]);
  blocks.push({ rows: lines, headers: { row: named, column: false }, database: true, indent });
}

/**
 * A cell's words on one line, and its pictures: as the files of its row,
 * and as the lines a picture of the first row stands as. The other files
 * its words link follow the database (drainInto).
 */
function databaseCell(cell: Element, context: HtmlContext): DatabaseCell {
  const before = context.trailing.length;
  const words = oneLine(cellLines(cell, context) ?? paragraphText(cell, context));
  const added = context.trailing.splice(before);
  const pictures = added.filter((line) => line.startsWith("!["));
  context.trailing.push(...added.filter((line) => !line.startsWith("![")));
  const files = Array.from(cell.querySelectorAll("img")).map((image) => databaseFile(image, context)).filter(Boolean);
  return { words, files, pictures };
}

/** A picture as a file of its row: the import's upload of it, else the address written, which the importer names it by. */
function databaseFile(image: Element, context: HtmlContext) {
  const source = (image.getAttribute("src") ?? "").replace(/[\t\n\r]/g, "").trim();
  if (!source) return "";
  const reference = context.references.get(source);
  // A cell holds no place for a file that didn't come in; it is reported with the page's.
  if (reference?.kind !== "page" && reference?.missing) return "";
  if (reference && reference.kind !== "page") return `![${escapeImportMarkdown(reference.name)}](leafen-file:${reference.fileId})`;
  return `![](<${source.replace(/[\\<>&]/g, "\\$&")}>)`;
}
