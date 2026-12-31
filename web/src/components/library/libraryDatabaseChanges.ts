import { useEffect, useState } from "react";
import type { ContentGraph } from "@/contentGraph";
import { confirmBlockRemoval, readDatabasePageTrashAhead } from "@/components/editor/databaseBlockRemoval";
import { databaseArchiveOperations, removeBlocksOfPage } from "@/components/sidebar/sidebarDatabaseBlock";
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
type HolderRead = Awaited<ReturnType<typeof collectContentGraphStructure>>;
const readHolder = (session: Session, pageId: string) => (): Promise<HolderRead> => collectContentGraphStructure(session, pageId);

/**
 * The pages holding these databases, each read once, without their
 * databases' rows: as read ahead of the press while they stay chosen
 * (useLibraryTrashAhead) for the trash; read at the press for the archive,
 * as read ahead when the server can't be reached then, so the change waits
 * on the device to be sent. One that can't be read is left out.
 */
async function readHolders(session: Session, databases: readonly DatabaseAlone[], { ahead = false } = {}) {
  const graphs = new Map<string, ContentGraph>();
  const pageIds = [...new Set(databases.map((database) => database.pageId))];
  const reads = await Promise.all(pageIds.map((pageId) => (ahead
    ? databaseTrashRead(session, "holder", pageId, readHolder(session, pageId))
    : readHolder(session, pageId)().catch(() => databaseTrashRead<HolderRead>(session, "holder", pageId, async () => null))).catch(() => null)));
  pageIds.forEach((pageId, index) => {
    const read = reads[index];
    if (read) graphs.set(pageId, read.graph);
  });
  return graphs;
}

/** A database's block on the page holding it, as read. */
function databaseBlockIn(graphs: ReadonlyMap<string, ContentGraph>, { containerId, pageId }: DatabaseAlone) {
  return graphs.get(pageId)?.blocks.find((candidate) => candidate.id === containerId && candidate.type === "inline_database");
}

/**
 * A database a change chosen in the library couldn't reach: its page
 * couldn't be read, or no longer holds it. The change is not made for it,
 * and says it failed, rather than leaving it out unsaid.
 */
export class DatabaseHolderUnread extends Error {
  constructor() {
    super("A page holding a chosen database couldn't be read, or no longer holds it.");
    this.name = "DatabaseHolderUnread";
  }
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

const NONE_LOCKED: ReadonlySet<string> = new Set();

/**
 * Those of the databases chosen that are locked, by their own ID, as the
 * pages holding them were read ahead (useLibraryTrashAhead, called before
 * this): a locked one's sidebar row's menu neither moves it nor throws it
 * away, unlocked for the reader or not.
 */
export function useDatabasesLocked(session: Session, databases: readonly DatabaseAlone[]): ReadonlySet<string> {
  const [locked, setLocked] = useState(NONE_LOCKED);
  const key = databases.map((database) => `${database.containerId} ${database.pageId}`).sort().join("\n");
  useEffect(() => {
    setLocked(NONE_LOCKED);
    if (!key) return undefined;
    let left = false;
    void databasesLocked(session, databases).then((read) => { if (!left && read.size > 0) setLocked(read); });
    return () => { left = true; };
  }, [session.user.id, key]); // eslint-disable-line react-hooks/exhaustive-deps -- the key names the databases
  return locked;
}

/** The same, read for a press that may come before they were. */
export async function databasesLocked(session: Session, databases: readonly DatabaseAlone[]): Promise<ReadonlySet<string>> {
  const graphs = await readHolders(session, databases, { ahead: true });
  return new Set(databases.flatMap((database) => (databaseBlockIn(graphs, database)?.content.locked === true ? [database.containerId] : [])));
}

/**
 * "보관" or "보관 취소" on databases chosen in the library: each one's block
 * marked as its sidebar row's menu marks it (databaseArchiveOperations),
 * shown so from the press wherever its rows draw it, as listed (`listed`),
 * until the list says so; refused, it goes back (showDatabaseHead).
 */
export async function archiveDatabasesAlone(session: Session, databases: readonly DatabaseAlone[], archived: boolean,
  listed: readonly InlineDatabaseProjection[] | undefined) {
  const shown = databases.map(({ containerId }) => {
    const item = listed?.find((database) => database.containerId === containerId);
    return item ? showDatabaseHead(containerId, { archived }, databaseHeadOf(item)) : null;
  });
  const reading = readHolders(session, databases);
  // Each sent after the one before, each its own: one whose page couldn't
  // be read or no longer holds it goes back where its rows draw it, and the
  // whole says it failed (DatabaseHolderUnread).
  let before: Promise<unknown> = reading;
  const saving = databases.map((database) => {
    const step = before.then(async () => {
      const block = databaseBlockIn(await reading, database);
      if (!block) throw new DatabaseHolderUnread();
      await sendContentGraphChange(session, database.pageId, databaseArchiveOperations(block, archived));
    });
    before = step.catch(() => undefined);
    return step;
  });
  shown.forEach((settle, index) => settle?.(saving[index]!));
  const failed = (await Promise.allSettled(saving)).find((result) => result.status === "rejected");
  if (failed) throw failed.reason;
}

/**
 * "휴지통으로 이동" on databases chosen in the library, with the full-page
 * databases chosen beside them: asked once for all their sources, as a
 * database's removal asks (confirmBlockRemoval), from their pages as read
 * ahead while they were chosen (useLibraryTrashAhead), then each block leaves its
 * page as its sidebar row's menu takes it (trashSidebarDatabase), its pages
 * going to the trash with it. False when the question was cancelled.
 */
export async function trashDatabasesAlone(session: Session, databases: readonly DatabaseAlone[], fullPage: readonly Page[], beside = 0) {
  const graphs = await readHolders(session, databases, { ahead: true });
  // One whose page couldn't be read, or that left it, would go unasked and
  // stay: nothing goes, and the press says it failed.
  if (databases.some((database) => !databaseBlockIn(graphs, database))) throw new DatabaseHolderUnread();
  const held = [...graphs.values()];
  const all = { blocks: held.flatMap((graph) => graph.blocks), dataSources: held.flatMap((graph) => graph.dataSources) };
  if (!await confirmBlockRemoval(all, databases.map((database) => database.containerId), {
    session, databases: fullPage, beside, pageOf: (blockId) => [...graphs].find(([, graph]) => graph.blocks.some((block) => block.id === blockId))?.[0],
  })) return false;
  for (const [pageId, graph] of graphs) {
    const ids = databases.flatMap((database) => (database.pageId === pageId ? [database.containerId] : []));
    if (ids.length > 0) await removeBlocksOfPage(session, pageId, graph, ids);
  }
  // Gone, they leave the recent pages.
  announcePageVisitsChanged();
  return true;
}
