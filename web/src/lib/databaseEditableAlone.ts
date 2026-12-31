import type { ContentGraph } from "@/contentGraph";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";

/**
 * Whether a database of a page read here takes this reader's edits where the page around it doesn't: one shared with
 * them on its own to edit, which the server marks among the page's databases (editableAlone) by the one decision on a
 * database's own shares — someone who reads the page and edits its database edits that database alone.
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
 * Whether a database edited alone (databaseEditableAlone) is shared with this reader to edit its content only
 * ("내용 편집 허용"): its rows and their values take edits, its views, properties and name don't.
 */
export function databaseEditsContentOnly(graph: Pick<ContentGraph, "databaseContainers"> | null | undefined, blockId: string) {
  return Boolean(graph?.databaseContainers.some((container) => container.blockId === blockId && container.editableContentOnly === true));
}

type MakingGraph = Pick<ContentGraph, "databaseContainers"> & { blocks?: ContentGraph["blocks"] };

/**
 * The sources of a read page's databases (of one of them, by its block) in which someone who only reads them may make
 * pages all the same, as a share with them lets its readers do ("Also allow creating pages"): their views offer a new
 * page, and of their rows those the reader made take edits (editableForMe) — the others, the views and the properties
 * don't. A source a database links from another is that other's to say.
 */
export function sourcesReadersMakePagesIn(graph: MakingGraph | null | undefined, blockId?: string): readonly string[] {
  return (graph?.databaseContainers ?? []).flatMap((container) => {
    if (container.makesPages !== true || blockId !== undefined && container.blockId !== blockId) return [];
    const block = graph?.blocks?.find(({ id }) => id === container.blockId);
    return block ? databaseBlockMembers(block).own : container.dataSourceIds;
  });
}

/** Whether a read page's database takes a new page from this reader: one they edit (graphEditsDatabase), or make pages in as its reader. */
export function graphTakesNewRows(read: { graph: MakingGraph; canEdit?: boolean }, dataSourceId: string) {
  return graphEditsDatabase(read, dataSourceId) || sourcesReadersMakePagesIn(read.graph).includes(dataSourceId);
}

/** What a row its database's reader makes there shows with from the first: it is theirs to edit, as the server's read of it says. */
export function madeByReader(graph: MakingGraph, dataSourceId: string): { editableForMe?: true } {
  return sourcesReadersMakePagesIn(graph).includes(dataSourceId) ? { editableForMe: true } : {};
}

/**
 * Whether a read page's databases take from this reader what the server now says they do (an access read's `databases`:
 * every change, content only, or pages of theirs): where they don't, the page is read again. A database the page holds
 * no sources of its own for — a link — is said by neither.
 */
export function databasesOpenAsShown(graph: Pick<ContentGraph, "databaseContainers">, now: Readonly<Record<string, string>> = {}) {
  const shown = new Map(graph.databaseContainers.flatMap(({ id, editableAlone, editableContentOnly, makesPages }) => {
    const open = editableAlone ? editableContentOnly ? "content" : "edit" : makesPages ? "make_pages" : null;
    return open ? [[id, open] as const] : [];
  }));
  const said = Object.entries(now);
  return said.length === shown.size && said.every(([id, open]) => shown.get(id) === open);
}
