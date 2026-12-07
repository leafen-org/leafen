import type { ContentGraph } from "@/contentGraph";

/**
 * Whether a database of a page read here takes this reader's edits where the page around it doesn't: one shared with
 * them on its own to edit, which the server marks among the page's databases (editableAlone) by the one decision on a
 * database's own shares, as Notion's — someone who reads the page and edits its database edits that database alone.
 */
export function databaseEditableAlone(graph: Pick<ContentGraph, "databaseContainers"> | null | undefined, of: { blockId: string } | { dataSourceId: string }) {
  return Boolean(graph?.databaseContainers.some((container) => container.editableAlone === true
    && ("blockId" in of ? container.blockId === of.blockId : container.dataSourceIds.includes(of.dataSourceId))));
}

/** Whether a read page's database takes this reader's rows: the page's content does, or the database alone does. */
export function graphEditsDatabase(read: { graph: Pick<ContentGraph, "databaseContainers">; canEdit?: boolean }, dataSourceId: string) {
  return read.canEdit === true || databaseEditableAlone(read.graph, { dataSourceId });
}

/**
 * Whether a database edited alone (databaseEditableAlone) is shared with this reader to edit its content only, as
 * Notion's "내용 편집 허용": its rows and their values take edits, its views, properties and name don't.
 */
export function databaseEditsContentOnly(graph: Pick<ContentGraph, "databaseContainers"> | null | undefined, blockId: string) {
  return Boolean(graph?.databaseContainers.some((container) => container.blockId === blockId && container.editableContentOnly === true));
}
