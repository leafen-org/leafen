import type { ContentGraph, GraphBlock, GraphDataSource } from "@/contentGraph";
import type { RowPathDatabase, RowPathSource } from "@/components/database/RowPagePath";
import { dataSourceDisplayTitle, untitledDatabaseSourcesName } from "@/components/editor/databaseTitles";
import type { InlineDatabaseProjection } from "@/workspaceMembershipWire.generated";
import { inlineDatabaseFullPageHref, inlineDatabaseName } from "./inlineDatabaseFullPage";
import { localFirstProductCache } from "./localFirstProductCache";
import { databaseBlockMembers, databaseNamingSourceIds } from "./nativeDataSourceManagement";
import { serverIdentity } from "./serverOrigin";
import type { TextSpan } from "./types";

// The inline database each page holds a source in, as a piece of the path of
// the source's pages (RowPagePath.tsx), as this window last knew it: from
// the server's read of the page (useRowPathDatabase), or from the page as it
// was where a page of the database was just made here. A page made here
// that the server doesn't have yet draws its path from it at once, before
// the server can read either (2026-11-30: with the server out of reach a
// page made in a database stood with an empty bar).
const held = new Map<string, RowPathDatabase>();
const heldKey = (principalId: string, pageId: string, dataSourceId: string) => `${principalId}\u0000${pageId}\u0000${dataSourceId}`;

/** A page's blocks and sources, and its views where known, as far as they name a database of its. */
export type RowPathGraph = Pick<ContentGraph, "blocks" | "dataSources"> & Partial<Pick<ContentGraph, "views">>;

function sourcePiece(source: GraphDataSource, href: string): RowPathSource {
  return {
    id: source.id, title: dataSourceDisplayTitle(source.title, 2), titleSpans: source.titleSpans as TextSpan[] | undefined,
    icon: { icon: source.icon ?? "", iconType: source.iconType ?? "none" }, href,
    ...(source.title?.trim() ? {} : { unnamed: true }),
  };
}

/**
 * The database a page's graph holds the source in, as a piece of its pages'
 * path: its own database — named as the server's path names it, by its
 * source while it has one, by its own name or its sources' while it holds
 * several, its first source's mark — with the source's piece under it, drawn
 * while it holds several ("… / DB / 소스 / 행"). A linked view of it on
 * another page knows its block and the source alone: it is named as the
 * workspace's list names it (rowPathDatabaseListed). None where the graph
 * holds neither, as a full-page database's page, or another page's source.
 */
export function rowPathDatabaseIn(graph: RowPathGraph, pageId: string, dataSourceId: string): RowPathDatabase | undefined {
  const source = graph.dataSources.find(({ id }) => id === dataSourceId);
  if (!source || (source.pageId ?? pageId) !== pageId) return undefined;
  const block = graph.blocks.find((candidate) => candidate.type === "inline_database" && databaseBlockMembers(candidate).own.includes(dataSourceId));
  if (block) return ownRowPathDatabase(graph, block, source, pageId);
  // A linked view names the database it shows the source from by its block.
  const linking = graph.blocks.find((candidate) => candidate.type === "inline_database"
    && databaseBlockMembers(candidate).linked.some((member) => member.dataSourceId === dataSourceId && member.sourceContainerId));
  const blockId = linking && databaseBlockMembers(linking).linked.find((member) => member.dataSourceId === dataSourceId)?.sourceContainerId;
  if (!blockId) return undefined;
  const href = inlineDatabaseFullPageHref(pageId, blockId);
  return { blockId, title: "", icon: { icon: "", iconType: "none" }, href, source: sourcePiece(source, href), linked: true };
}

function ownRowPathDatabase(graph: RowPathGraph, block: GraphBlock, source: GraphDataSource, pageId: string): RowPathDatabase {
  const naming = databaseNamingSourceIds(block);
  const sources = naming.flatMap((id) => graph.dataSources.filter((candidate) => candidate.id === id));
  const several = naming.length > 1;
  const name = several ? inlineDatabaseName(block, sources) : { title: source.title, titleSpans: source.titleSpans, placeholder: undefined };
  const marked = several ? sources[0] ?? source : source;
  const viewId = typeof block.content.viewId === "string" ? block.content.viewId : undefined;
  // The source's own first view, where the graph has its views, as the server's path opens it (page_path_route.go pagePathView).
  const sourceView = graph.views?.filter((view) => view.dataSourceId === source.id && (!view.containerId || view.containerId === block.id))
    .sort((left, right) => left.position.localeCompare(right.position))[0]?.id;
  return {
    blockId: block.id, title: name.title?.trim() || name.placeholder || "", titleSpans: name.titleSpans as TextSpan[] | undefined,
    icon: { icon: marked.icon ?? "", iconType: marked.iconType ?? "none" }, href: inlineDatabaseFullPageHref(pageId, block.id, viewId),
    source: sourcePiece(source, inlineDatabaseFullPageHref(pageId, block.id, sourceView)),
    ...(several ? { several } : {}), ...(name.title?.trim() ? {} : { unnamed: true }),
  };
}

/**
 * A database read from a linked view of it, named as the workspace's list
 * of the databases its pages hold names it (the bootstrap's inline
 * databases, as the sidebar draws them): by its first source, or by its own
 * name or its sources' while it holds several, its first source's mark.
 * None while that list doesn't hold it; any other as it is.
 */
export function rowPathDatabaseListed(database: RowPathDatabase, listed: readonly InlineDatabaseProjection[] | undefined): RowPathDatabase | undefined {
  if (!database.linked) return database;
  const entry = listed?.find(({ containerId }) => containerId === database.blockId);
  if (!entry) return undefined;
  const titles = entry.sourceTitles ?? [];
  const several = titles.length > 1;
  return {
    blockId: database.blockId, title: entry.title || (several ? untitledDatabaseSourcesName(titles) : ""), titleSpans: entry.titleSpans,
    icon: { icon: entry.icon ?? "", iconType: entry.iconType ?? "none" }, href: database.href, source: database.source,
    ...(several ? { several } : {}), ...(entry.title ? {} : { unnamed: true }),
  };
}

/**
 * Holds the database the page's graph holds the source in, for its pages'
 * path; one read from a linked view stands in only where none read from the
 * page itself is held. A graph holding none changes nothing, unless it is
 * the page as the server read it (`read`): then none is held.
 */
export function holdRowPathDatabase(principalId: string, pageId: string, dataSourceId: string, graph: RowPathGraph, read = false) {
  const key = heldKey(principalId, pageId, dataSourceId), before = held.get(key);
  const database = rowPathDatabaseIn(graph, pageId, dataSourceId);
  if (database && !(database.linked && before && !before.linked)) held.set(key, database);
  else if (!database && read) held.delete(key);
  return database;
}

/** The database held for the page's source, if one is. */
export function heldRowPathDatabase(principalId: string, pageId: string, dataSourceId: string) {
  return held.get(heldKey(principalId, pageId, dataSourceId));
}

/** The database the page's copy on this device holds the source in, for a path drawn without the server. */
export async function keptRowPathDatabase(principalId: string, pageId: string, dataSourceId: string) {
  const kept = await localFirstProductCache.graph.readCache({ key: pageId, principalId, serverKey: serverIdentity() }).catch(() => null);
  return kept ? holdRowPathDatabase(principalId, pageId, dataSourceId, kept.value.graph) : undefined;
}

// The pages the server wouldn't give their reader, whose rows they have by
// themselves: a row shared alone out of a page closed to them.
const closed = new Set<string>();

/** Notes whether the page holding a row is closed to its reader, as the server last answered. */
export function notePageHoldingRows(principalId: string, pageId: string, isClosed: boolean) {
  if (isClosed) closed.add(`${principalId}\u0000${pageId}`);
  else closed.delete(`${principalId}\u0000${pageId}`);
}

/** Whether the page holding a row is closed to its reader. */
export function pageHoldingRowsClosed(principalId: string, pageId: string) {
  return closed.has(`${principalId}\u0000${pageId}`);
}
