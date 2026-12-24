import { titleWithClosedMentions } from "@/lib/closedMentions";
import { useRef } from "react";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { i18next } from "@/i18n";
import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { databaseOwnNamingSourceIds, databaseSourceInTrash } from "@/lib/nativeDataSourceManagement";
import { readDatabaseSprints } from "@/databaseToolbarConfigApi";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import type { Page, Session } from "@/types";
import { confirmAction, confirmActions } from "../ConfirmActionDialog";
import type { useOptionalProductToast } from "@/lib/productToast";
import type { EditorPageMenu, NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { editorBlockById } from "./editorBlockIndex";
import { childPageBlockPageId } from "./pageBlock";
import { insertBoxRemoval } from "./insertBoxRemoval";
import { confirmSyncedOriginalsRemoval, takeSyncedCopiesAgreed } from "./syncedBlockAsks";
import { pageMapOf } from "@/lib/pageIndex";
import { pageChangeLanded, sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import { databaseTrashRead, readDatabaseTrashAhead, useDatabaseTrashAhead } from "@/lib/databaseTrashAhead";

const DATABASE_BLOCKS = new Set(["inline_database", "child_database"]);

/**
 * The sources of its own a database block holds that the page shows: in all —
 * as it counts them for its name, one sent to the trash from 데이터 소스 관리
 * not among them (databaseOwnNamingSourceIds) — and those still out of the
 * trash, which go to the trash with it. One that only links others' sources
 * holds none and goes without asking, as a linked database does: nothing but
 * the view goes with it; so does one whose own
 * source the page doesn't hold ("데이터베이스를 사용할 수 없습니다",
 * InlineDatabaseBlock), which takes nothing but its block, and one whose
 * every source is in the trash already.
 */
function ownSources(block: GraphBlock, shown: ReadonlySet<string>): DatabaseSources {
  if (!DATABASE_BLOCKS.has(block.type)) return { all: 0, live: 0 };
  const own = databaseOwnNamingSourceIds(block).filter((id) => shown.has(id));
  return { all: own.length, live: own.filter((id) => !databaseSourceInTrash(block, { id })).length };
}

/** What a database going to the trash takes: its own sources in all, and those still out of the trash. */
type DatabaseSources = { all: number; live: number };

function shownSources(graph: Pick<ContentGraph, "dataSources">) {
  return new Set(graph.dataSources.map(({ id }) => id));
}

/** These blocks with what's inside them. */
function removedBlockIds(graph: Pick<ContentGraph, "blocks">, ids: readonly string[]) {
  const removing = new Set(ids);
  // Each pass takes in the children of what's already taken; a page's blocks nest only so deep.
  for (let grew = true; grew;) {
    grew = false;
    for (const block of graph.blocks) {
      if (!removing.has(block.id) && block.parentId && removing.has(block.parentId)) {
        removing.add(block.id);
        grew = true;
      }
    }
  }
  return removing;
}

/** The own sources of each database these blocks, with what's inside them, take along. */
function removedDatabaseSources(graph: Pick<ContentGraph, "blocks" | "dataSources">, ids: readonly string[]) {
  const removing = removedBlockIds(graph, ids);
  const shown = shownSources(graph);
  return graph.blocks.flatMap((block) => removing.has(block.id) ? [ownSources(block, shown)] : []);
}

/** Whether removing these blocks, with what's inside them, takes a database's own source along. */
export function removesDatabase(graph: Pick<ContentGraph, "blocks" | "dataSources">, ids: readonly string[]) {
  return removedDatabaseSources(graph, ids).some(({ live }) => live > 0);
}

/**
 * The pages whose lines these blocks, with what's inside them, take off the
 * page — sub-pages and full-page databases: they go to the trash with them.
 */
export function removedPages(graph: Pick<ContentGraph, "blocks">, ids: readonly string[], pages: readonly Page[]) {
  const removing = removedBlockIds(graph, ids);
  const byId = pageMapOf(pages);
  return graph.blocks.flatMap((block) => {
    if (!removing.has(block.id) || (block.type !== "child_page" && block.type !== "child_database")) return [];
    const page = byId.get(childPageBlockPageId(block));
    return page ? [page] : [];
  });
}

/** The full-page databases among them, which ask before they go (confirmBlockRemoval). */
export function removedDatabasePages(graph: Pick<ContentGraph, "blocks">, ids: readonly string[], pages: readonly Page[]) {
  return removedPages(graph, ids, pages).filter((page) => page.kind === "database");
}

/**
 * Pages whose lines were taken off the page went to the trash — sub-pages and
 * full-page databases alike: a notice says so with "복원하기", which brings
 * them back, each line last in the block it was in (the server's restore):
 * one or two from the block menu, with a line before or after them whatever
 * the row's name, the Delete key and ⌘X, each "휴지통으로 이동됨 ·
 * 복원하기"; ⌘Z meanwhile brings the line back in place and the notice
 * stays. The one place a page's line going announces it;
 * the sidebar, the page's "⋯" and a database's rows say their own.
 */
export function announcePagesTrashed(
  toast: ReturnType<typeof useOptionalProductToast>, pageMenu: EditorPageMenu | undefined, pages: readonly Page[],
) {
  if (!pages.length || !pageMenu || !toast) return;
  toast.notify(i18next.t("rowMenu:toast.movedToTrash"), "success", {
    label: i18next.t("rowMenu:trashDatabase.restore"),
    onClick: () => {
      void Promise.all(pages.map((page) => pageMenu.onPageMetadataChange(
        { ...page, inTrash: true }, { inTrash: false }, new AbortController().signal,
      ).then(pageChangeLanded)))
        .catch((error: unknown) => sayPageChangeFailure(toast.notify, error, i18next.t("rowMenu:toast.couldntRestorePage")));
    },
  });
}

/**
 * Takes chosen blocks off the page in one step (`run`) and says what went:
 * how many to a screen reader, and the pages among them to the trash
 * (announcePagesTrashed) — from the block menu, the Delete key and ⌘X alike.
 * A button's insert box keeps a block, emptied (insertBoxRemoval). A synced
 * original whose reader just agreed that its copies go takes them along
 * (takeSyncedCopiesAgreed). A block that left the page while its removal was
 * asked about — ⌘Z took back what made it, or someone else removed it — is
 * gone already: nothing is written or said for it.
 */
export function removeBlocksAnnounced(adapter: Pick<NativeEditorGraphAdapter, "graph" | "remove" | "moveContext">
  & Partial<Pick<NativeEditorGraphAdapter, "changeText" | "insertChild">>, asked: readonly string[],
  run: (step: () => void) => void, toast: ReturnType<typeof useOptionalProductToast>) {
  const ids = asked.filter((id) => editorBlockById(adapter.graph, id));
  if (!ids.length) return;
  const pages = removedPages(adapter.graph, ids, adapter.moveContext?.pages ?? []);
  const { remove, emptied, refilled } = insertBoxRemoval(adapter.graph, ids);
  const syncedCopiesGo = takeSyncedCopiesAgreed(ids);
  run(() => {
    adapter.remove(remove, syncedCopiesGo);
    for (const block of emptied) adapter.changeText?.(block, "");
    for (const rootId of refilled) adapter.insertChild?.(rootId);
  });
  announceBlocksDeleted(toast, ids.length);
  announcePagesTrashed(toast, adapter.moveContext?.pageMenu, pages);
}

/** Blocks gone from a page are said to a screen reader only, "1개 블록 삭제됨". */
export function announceBlocksDeleted(toast: ReturnType<typeof useOptionalProductToast>, count: number) {
  if (!toast || count < 1) return;
  toast.announce(count === 1 ? i18next.t("blockItem:deletedBlock") : i18next.t("blockItem:deletedBlocks", { count }));
}

/**
 * Moving databases to the trash asks first ("데이터베이스를 휴지통으로
 * 이동하시겠어요?", from an inline database's block menu, a full-page
 * database's line and its page's "⋯"): of a database of one source, that all its pages
 * go; of one of several, how many of its sources go with their pages — those
 * still out of the trash, "1" where one of two is in it already with its tabs
 * (one sent there from 데이터 소스 관리 leaves a database of one) — as several
 * databases at once say for their sources together (confirmDatabasePagesTrash).
 * Those with none left go at once.
 */
function confirmDatabasesTrash(databases: readonly DatabaseSources[]) {
  const going = databases.filter(({ live }) => live > 0);
  const count = going.reduce((sum, { live }) => sum + live, 0);
  if (count === 0) return Promise.resolve(true);
  const several = going.length > 1 || going.some(({ all }) => all > 1);
  return confirmAction({
    message: i18next.t("rowMenu:trashDatabase.title"),
    detail: several ? i18next.t("rowMenu:trashDatabase.detailSources", { count }) : i18next.t("rowMenu:trashDatabase.detail"),
    confirmLabel: i18next.t("rowMenu:actions.moveToTrash"), danger: "filled",
  });
}

/**
 * Removing database blocks asks first, an inline database's and a
 * full-page database's line, and so does removing a synced block's
 * original that has copies, on the page it is on (`pageId`;
 * confirmSyncedOriginalsRemoval); a linked database and other blocks go at
 * once.
 */
export async function confirmBlockRemoval(
  graph: Pick<ContentGraph, "blocks" | "dataSources">, ids: readonly string[],
  fullPage?: { session: Session | null; databases: readonly Page[]; pageId?: string },
) {
  const inline = removedDatabaseSources(graph, ids);
  const session = fullPage?.session;
  const pages = await Promise.all((fullPage?.databases ?? []).map((page) => session ? databasePageOwnSources(session, page.id) : ONE_SOURCE));
  if (!await confirmDatabasesTrash([...inline, ...pages])) return false;
  return fullPage?.pageId ? confirmSyncedOriginalsRemoval(graph, ids, session ?? null, fullPage.pageId) : true;
}

/**
 * Moving a full-page database to the trash asks the same, unless its page
 * only links other databases' sources, which goes at once. A page that
 * can't be read asks.
 */
export async function confirmDatabasePageTrash(session: Session, pageId: string) {
  return confirmDatabasesTrash([await databasePageOwnSources(session, pageId)]);
}

/** What a database that can't be read is taken to hold, so that it asks. */
const ONE_SOURCE: DatabaseSources = { all: 1, live: 1 };

/**
 * A full-page database's page as its question counts it, read whole without
 * its rows: its blocks and its sources, which a few windows hold however
 * many rows it has — read only to its first window, a database past a
 * window of rows was taken to hold one source.
 */
const readDatabasePageWhole = (session: Session, pageId: string) => () => collectContentGraphStructure(session, pageId);

/** A full-page database's page as its question counts it: as read ahead of the press (lib/databaseTrashAhead.ts), else read now. */
function readDatabasePage(session: Session, pageId: string) {
  return databaseTrashRead(session, "databasePage", pageId, readDatabasePageWhole(session, pageId));
}

/**
 * Reads a full-page database's page ahead of a press that may send it to
 * the trash — while its "⋯" is open, its row or its line chosen — so the
 * question shows in the press's frame; until the returned forget.
 */
export function readDatabasePageTrashAhead(session: Session, pageId: string) {
  return readDatabaseTrashAhead(session, "databasePage", pageId, readDatabasePageWhole(session, pageId));
}

/**
 * The full-page databases the chosen blocks would take off the page — their
 * lines, or a block holding one — read ahead while they stay chosen, for the
 * block menu's "삭제" and the Delete key to ask in the press's frame.
 */
export function useDatabaseLinesTrashAhead(adapter: Pick<NativeEditorGraphAdapter, "graph" | "moveContext" | "session">, chosen: ReadonlySet<string>) {
  const latest = useRef(adapter);
  latest.current = adapter;
  useDatabaseTrashAhead(() => {
    const { graph, moveContext, session } = latest.current;
    // On a page with no page's line, nothing more is looked at.
    if (!session || !moveContext || chosen.size === 0 || !graph.blocks.some((block) => block.type === "child_page" || block.type === "child_database")) return [];
    return removedDatabasePages(graph, [...chosen], moveContext.pages).map((page) => readDatabasePageTrashAhead(session, page.id));
  }, [chosen, adapter.session?.user?.id]);
}

/**
 * The sources of its own a full-page database's page holds, which go to the
 * trash with it: none where it only links others' sources.
 */
async function databasePageOwnSources(session: Session, pageId: string): Promise<DatabaseSources> {
  const graph = (await readDatabasePage(session, pageId).catch(() => null))?.graph;
  const blocks = graph?.blocks ?? [];
  if (!graph || !blocks.some((block) => DATABASE_BLOCKS.has(block.type))) return ONE_SOURCE;
  const shown = shownSources(graph);
  return blocks.reduce((sum, block) => {
    const { all, live } = ownSources(block, shown);
    return { all: sum.all + all, live: sum.live + live };
  }, { all: 0, live: 0 });
}

/**
 * Moving several full-page databases to the trash at once asks once, as
 * the library does: that N data
 * sources and all their pages go to the trash, for their sources,
 * a database's own question where they hold one between them, and nothing
 * where they only link others'.
 */
export async function confirmDatabasePagesTrash(session: Session, pageIds: readonly string[]) {
  return confirmDatabasesTrash(await Promise.all(pageIds.map((id) => databasePageOwnSources(session, id))));
}

/**
 * A full-page database to the trash from its row's or its page's menu:
 * asked first (confirmDatabasePageTrash), then, a task database with
 * sprints, whether they go with it: "{이름}만
 * 삭제", "{이름} 스프린트 삭제" or 취소 — its sprints read behind the first
 * question, so its answer goes on at once. The answer is the other pages to
 * send with it; null when cancelled.
 */
export async function confirmDatabasePageTrashWithSprints(session: Session, pageId: string, title: string): Promise<string[] | null> {
  const sprints = readDatabasePageSprints(session, pageId);
  if (!await confirmDatabasePageTrash(session, pageId)) return null;
  const enabled = (await sprints).find((state) => state?.enabled);
  if (!enabled) return [];
  return confirmDatabaseSprintsTrash(enabled, title);
}

/** The sprints of each of a full-page database's sources, one that can't be read none. */
async function readDatabasePageSprints(session: Session, pageId: string) {
  const read = await readDatabasePage(session, pageId).catch(() => null);
  const sources = read?.graph.dataSources ?? [];
  return Promise.all(sources.map((source) => readDatabaseSprints(session, pageId, source.id).catch(() => null)));
}

/** Whether a task database's sprints go with it: the pages to send too; null when cancelled. */
async function confirmDatabaseSprintsTrash(sprints: { sprintsPageId: string; boardPageId: string }, title: string): Promise<string[] | null> {
  const name = titleWithClosedMentions(title) || untitledPageDisplayTitle({ kind: "database", viewBlock: false });
  const answer = await confirmActions({
    message: i18next.t("rowMenu:trashDatabase.sprintsTitle", { name }), detail: i18next.t("rowMenu:trashDatabase.sprintsDetail", { name }),
    actions: [
      { value: "alone", label: i18next.t("rowMenu:trashDatabase.sprintsAlone", { name }), danger: true },
      { value: "both", label: i18next.t("rowMenu:trashDatabase.sprintsBoth", { name }) },
    ],
  });
  if (!answer) return null;
  return answer === "both" ? [sprints.sprintsPageId, sprints.boardPageId].filter(Boolean) : [];
}
