import type { ContentGraph } from "@/contentGraph";
import { confirmBlockRemoval, readDatabasePageTrashAhead } from "@/components/editor/databaseBlockRemoval";
import { removeEditorBlocks } from "@/components/editor/editorGraphModel";
import { databaseArchiveOperations } from "@/components/sidebar/sidebarDatabaseBlock";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { databaseTrashRead, readDatabaseTrashAhead, useDatabaseTrashAhead } from "@/lib/databaseTrashAhead";
import { databaseHeadOf, showDatabaseHead } from "@/lib/renameShownAtPress";
import type { Page, Session } from "@/types";
import { announcePageVisitsChanged } from "./useLibraryData";
import type { InlineDatabaseProjection, LibraryPage } from "@/workspaceMembershipWire.generated";

/**
 * A database a page's body holds that the reader opened alone, which the
 * library lists by its own ID (database_visits.go): that ID and its page's.
 */
export type DatabaseAlone = { containerId: string; pageId: string };

/**
 * The database alone a library row's detail names, if it names one (not a
 * row's page, nor People's), on the page it is on now (useLibraryPages).
 */
export function databaseAloneOf(detail: LibraryPage | undefined): DatabaseAlone | null {
  if (!detail?.database || detail.row || detail.peopleDatabase) return null;
  return { containerId: detail.pageId, pageId: detail.database.containerPageId };
}

/** A page holding a database, without its databases' rows. */
const readHolder = (session: Session, pageId: string) => () => collectContentGraphStructure(session, pageId);

/**
 * The pages holding these databases, each read once, without their
 * databases' rows — for the trash, as read ahead of its press while they
 * stay chosen (useLibraryTrashAhead) — one that can't be read left out.
 */
async function readHolders(session: Session, databases: readonly DatabaseAlone[], { ahead = false } = {}) {
  const graphs = new Map<string, ContentGraph>();
  const pageIds = [...new Set(databases.map((database) => database.pageId))];
  const reads = await Promise.all(pageIds.map((pageId) => (ahead
    ? databaseTrashRead(session, "holder", pageId, readHolder(session, pageId)) : readHolder(session, pageId)()).catch(() => null)));
  pageIds.forEach((pageId, index) => {
    const read = reads[index];
    if (read) graphs.set(pageId, read.graph);
  });
  return graphs;
}

/**
 * What "휴지통으로 이동" asks about the rows chosen in the library — the
 * pages holding the databases opened alone among them, the full-page
 * databases' own pages — read ahead while they stay chosen, so its
 * question shows in the press's frame (lib/databaseTrashAhead.ts).
 */
export function useLibraryTrashAhead(session: Session, databases: readonly DatabaseAlone[], fullPage: readonly Page[]) {
  const holders = [...new Set(databases.map((database) => database.pageId))].sort();
  const pages = fullPage.filter((page) => page.kind === "database").map((page) => page.id).sort();
  useDatabaseTrashAhead(() => [
    ...holders.map((pageId) => readDatabaseTrashAhead(session, "holder", pageId, readHolder(session, pageId))),
    ...pages.map((pageId) => readDatabasePageTrashAhead(session, pageId)),
  ], [session.user.id, holders.join(" "), pages.join(" ")]);
}

/**
 * "보관" or "보관 취소" on databases chosen in the library: each one's block
 * marked as its sidebar row's menu marks it (databaseArchiveOperations),
 * shown so from the press wherever its rows draw it, as listed (`listed`),
 * until the list says so; refused, it goes back (showDatabaseHead).
 */
export async function archiveDatabasesAlone(session: Session, databases: readonly DatabaseAlone[], archived: boolean,
  listed: readonly InlineDatabaseProjection[] | undefined) {
  const shown = databases.flatMap(({ containerId }) => {
    const item = listed?.find((database) => database.containerId === containerId);
    return item ? [showDatabaseHead(containerId, { archived }, databaseHeadOf(item))] : [];
  });
  const saving = (async () => {
    const graphs = await readHolders(session, databases);
    for (const { containerId, pageId } of databases) {
      const block = graphs.get(pageId)?.blocks.find((candidate) => candidate.id === containerId && candidate.type === "inline_database");
      if (block) await sendContentGraphChange(session, pageId, databaseArchiveOperations(block, archived));
    }
  })();
  for (const settle of shown) settle(saving);
  await saving;
}

/**
 * "휴지통으로 이동" on databases chosen in the library, with the full-page
 * databases chosen beside them: asked once for all their sources, as a
 * database's removal asks (confirmBlockRemoval), from their pages as read
 * ahead while they were chosen (useLibraryTrashAhead), then each block leaves its
 * page as its sidebar row's menu takes it (trashSidebarDatabase), its pages
 * going to the trash with it. False when the question was cancelled.
 */
export async function trashDatabasesAlone(session: Session, databases: readonly DatabaseAlone[], fullPage: readonly Page[]) {
  const graphs = await readHolders(session, databases, { ahead: true });
  const held = [...graphs.values()];
  const all = { blocks: held.flatMap((graph) => graph.blocks), dataSources: held.flatMap((graph) => graph.dataSources) };
  if (!await confirmBlockRemoval(all, databases.map((database) => database.containerId), { session, databases: fullPage })) return false;
  for (const [pageId, graph] of graphs) {
    // One no longer on its page (gone already) is left out.
    const ids = databases.flatMap((database) => (database.pageId === pageId && graph.blocks.some((block) => block.id === database.containerId)
      ? [database.containerId] : []));
    if (ids.length > 0) await sendContentGraphChange(session, pageId, removeEditorBlocks(graph, ids).operations);
  }
  // Gone, they leave the recent pages, as Notion's (seen 2026-12-08).
  announcePageVisitsChanged();
  return true;
}
