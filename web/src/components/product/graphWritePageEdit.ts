import type { ContentGraph, GraphOperation } from "@/contentGraph";

/**
 * Whether a write edits its page as its last edited time counts it, as
 * the server notes it (content_graph_page_edit.go): blocks made, moved or
 * removed edit any page, and on a database's own
 * page so does a change to what the database is — its sources, views or
 * properties (a property added or renamed, a new option from a cell, a view
 * added or its settings saved for everyone) — or a row it adds. A value
 * written to a row already there edits that row's page alone, and an inline
 * database's changes leave the page that holds it as it was.
 */
export function graphWriteEditsPage(graph: ContentGraph, operations: readonly GraphOperation[], databasePage: boolean): boolean {
  let rowsWritten = false;
  for (const operation of operations) {
    switch (operation.kind) {
      case "upsertBlock":
        if (!onlyFillsBlock(operation)) return true;
        break;
      case "moveBlock":
      case "deleteBlock":
        return true;
      case "upsertDataSource":
      case "deleteDataSource":
      case "upsertView":
      case "updateView":
      case "deleteView":
      case "upsertProperty":
      case "deleteProperty":
        if (databasePage) return true;
        break;
      case "upsertRow":
        rowsWritten = true;
        break;
      default:
        break;
    }
  }
  if (!databasePage || !rowsWritten) return false;
  // A row the graph doesn't hold yet is one this write adds.
  return operations.some((operation) => operation.kind === "upsertRow" && !graph.rows.some(({ id }) => id === operation.row.id));
}

/**
 * What the editor reads once for a block and keeps on it — a bookmark's page,
 * a picture's pixel size, a streamed video's shape, the Maps page a short
 * Google Maps link leads to — by type, which keeping is
 * no edit of the page, as the server keeps it (content_graph_block_fills.go):
 * opening a page Notion moved, or one an agent wrote, leaves its edit time.
 */
const BLOCK_FILL_KEYS: Partial<Record<string, readonly string[]>> = {
  bookmark: ["title", "description", "iconUrl", "imageUrl", "provider", "metadataUrl"],
  image: ["pixelWidth", "pixelHeight"],
  video: ["videoWidth", "videoHeight", "metadataUrl"],
  embed: ["mapUrl", "metadataUrl"],
};

function onlyFillsBlock(operation: Extract<GraphOperation, { kind: "upsertBlock" }>): boolean {
  const { block } = operation;
  const keys = BLOCK_FILL_KEYS[block.type], base = block.baseContent;
  if (!keys || !base || block.afterId) return false;
  return [...new Set([...Object.keys(base), ...Object.keys(block.content)])]
    .every((key) => keys.includes(key) || JSON.stringify(base[key]) === JSON.stringify(block.content[key]));
}
