import type { BlockContent, TextSpan } from "@/lib/types";
import type { PastedBlock } from "./markdownPasteTypes";

const cellsOf = (row: PastedBlock): TextSpan[][] => {
  const cells = (row.content as { cells?: unknown } | undefined)?.cells;
  return Array.isArray(cells) ? cells as TextSpan[][] : [];
};

/**
 * Blocks with the table rows standing among them put back in a table: those
 * one after another in one, as wide as the widest, the shorter filled with
 * empty cells. A row stands in a table alone, and the server refuses one
 * outside it (content_graph_loose_table_rows.go); a copy made before Escape
 * over a table took the table itself carries its rows bare, and so does one of
 * a page such rows were left on.
 */
export function rowsBackInTables(blocks: PastedBlock[]): PastedBlock[] {
  if (!blocks.some((block) => block.type === "table_row")) return blocks;
  const held: PastedBlock[] = [];
  let rows: PastedBlock[] = [];
  const close = () => {
    if (rows.length === 0) return;
    const width = Math.max(1, ...rows.map((row) => cellsOf(row).length));
    held.push({
      type: "table",
      content: { tableWidth: width } as BlockContent,
      children: rows.map((row) => {
        const cells = cellsOf(row);
        return { ...row, content: { ...row.content, cells: Array.from({ length: width }, (_, at) => cells[at] ?? []) } as BlockContent };
      }),
    });
    rows = [];
  };
  for (const block of blocks) {
    if (block.type === "table_row") rows.push(block);
    else {
      close();
      held.push(block);
    }
  }
  close();
  return held;
}
