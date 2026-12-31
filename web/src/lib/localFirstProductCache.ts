import type { Bootstrap } from "@/types";
import type { ContentGraph, GraphView } from "@/contentGraph";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import type { DatabaseToolbarConfigMetadataResponse } from "@/databaseToolbarConfigWire.generated";
import type { PageVerification } from "@/wikiWire.generated";
import type { DatabasePageLayoutAnswer } from "./databasePageLayout";
import type { PagePathPieceWire } from "./pagePathPieces";
import type { PageReach } from "./usePageOnlyReader";
import type {
  LocalFirstSnapshot,
  LocalFirstSnapshotIdentity,
} from "./localFirstSnapshotLifecycle";
import type { RecordCacheFacade } from "./recordCache";
import type { RecordCacheTablePage } from "./recordCacheStorageModel";
import { createBootstrapPartsKeeping, type BootstrapHead } from "./bootstrapCacheParts";
import {
  browserRecordCache,
  carryBrowserRecordCacheUnderCustody,
  type RecordCacheCustodyKey,
} from "./recordCacheBrowserFacade";
import { recordCacheMeta, recordCacheTables } from "./recordCacheKeys";
import {
  cacheWorkspaceFilesForOffline,
  clearOfflineWorkspaceFileCache,
  evictCachedWorkspaceFiles,
  hasCachedWorkspaceFiles,
} from "./offlineFiles";
import { serverIdentity } from "./serverOrigin";
import { managedFileValueLocator, nativeWorkspaceFileIdFromLocator } from "./workspaceFileTransport";
import { viewsRead } from "./viewConfigRead";

// The key the workspace list's copy is kept under (useAuthenticatedBootstrap.ts).
const BOOTSTRAP_CACHE_KEY = "default";

const GRAPH_SNAPSHOT_ID = "__leafen_complete_content_graph_v1__";
// A graph's blocks and its rows are kept a thousand to a record, each part
// sealed in its own turn, and a part whose items are all as last kept is the
// same record again, sealed once (recordCacheSealedStorage.ts) and not
// written again (recordCacheIndexedDbStorage.ts): a table of 100,000 rows in
// one record held the main thread a quarter second to seal and again to
// size, each time a value changed, and split into parts it was cut and
// written whole again, some 30 ms each time (2026-11-11). Only the parts
// whose items changed are cut anew. Kept a block to a record, a page's copy
// was written whole for any change of it, and 30,000 lines just pasted made
// 30,000 writes the browser answered one by one on the page's busy thread:
// the device's store was held 5 s at CPU x1 and 15 s at x4, the changes
// waiting to be sent behind it, and again once the server had them all
// (2026-12-10). A copy kept a block to a record before is read as it is.
const GRAPH_ROWS_ID = "__leafen_content_graph_rows_v1__:";
const GRAPH_BLOCKS_ID = "__leafen_content_graph_blocks_v1__:";
const ITEMS_PER_RECORD = 1_000;
const KEPT_PART_TABLES = 8;
const READ_STEP = 100;
const KEPT_PAGES_STEP = 500;

type GraphRest = Omit<ContentGraph, "blocks" | "rows"> & { rows?: ContentGraph["rows"] };
type StoredGraphRows = { readonly rows: readonly ContentGraph["rows"][number][] };
type StoredGraphBlocks = { readonly blocks: readonly ContentGraph["blocks"][number][] };
type Part<T> = Readonly<Record<string, readonly T[]>>;
// The parts each graph table's rows and blocks were last kept with.
const keptRowParts = new Map<string, Part<unknown>[]>();
const keptBlockParts = new Map<string, Part<unknown>[]>();

/** `items` kept a thousand to a record under `name`, each part as last kept where its items are the very same ones. */
function partRecords<T>(kept: Map<string, Part<unknown>[]>, prefix: string, name: string, table: string, items: readonly T[]) {
  const before = (kept.get(table) ?? []) as Part<T>[];
  const parts: Part<T>[] = [];
  for (let start = 0; start < items.length; start += ITEMS_PER_RECORD) {
    const end = Math.min(items.length, start + ITEMS_PER_RECORD);
    const was = before[parts.length];
    parts.push(was && sameItems(was[name], items, start, end)
      ? was : Object.freeze({ [name]: Object.freeze(items.slice(start, end)) }));
  }
  // The pages kept last are the ones kept again; older ones let their parts go.
  kept.delete(table);
  kept.set(table, parts);
  if (kept.size > KEPT_PART_TABLES) kept.delete(kept.keys().next().value!);
  return parts.map((value, index) => ({ id: `${prefix}${String(index).padStart(6, "0")}`, value }));
}
/** Whether `part` holds the items from `start` to `end` of `items`, the very same ones. */
function sameItems<T>(part: readonly T[] | undefined, items: readonly T[], start: number, end: number) {
  if (!part || part.length !== end - start) return false;
  for (let at = 0; at < part.length; at += 1) {
    if (part[at] !== items[start + at]) return false;
  }
  return true;
}
/** The items of the parts kept under `prefix`, in their order. */
function itemsOfParts<T>(records: readonly { id: string; value: unknown }[], prefix: string, name: string): T[] {
  return records.filter(({ id }) => id.startsWith(prefix)).sort((left, right) => left.id < right.id ? -1 : 1)
    .flatMap(({ value }) => [...(((value as Part<T>)[name]) ?? [])]);
}
type StoredBootstrap = Omit<Bootstrap, "pageFavorites"> & {
  pageFavorites?: Bootstrap["pageFavorites"];
};
type StoredBootstrapSnapshot = Omit<LocalFirstSnapshot<Bootstrap>, "value"> & {
  value: StoredBootstrap;
};
export interface CachedContentGraph {
  bootstrapRevision: number;
  graphRevision: number;
  graph: ContentGraph;
  /** Whether the reader may change the page; a cache without it allows it. */
  canEdit?: boolean;
  /** Whether the reader may suggest edits; a cache without it does not allow it. */
  canSuggest?: boolean;
  /** The operation holding the page when it was read from the server; not kept in the cache. */
  busy?: string;
  /**
   * The changes kept for the server that the copy already shows: the ids of
   * the writes a tab had made of the page when it kept what it showed. What
   * the outbox keeps shows on top of a copy only where the copy lacks it.
   */
  shown?: string[];
}
/**
 * A page's own reads as last answered: a database page's page, its
 * database's layout and its verification, and any page's reach, which its
 * top bar shows by "공유", and the path above it the server named, which its
 * top bar draws (usePagePathsAbove.ts).
 */
export interface KeptRowPage {
  page?: DatabaseRowPageSnapshot;
  layout?: DatabasePageLayoutAnswer;
  verification?: PageVerification;
  reach?: PageReach;
  path?: PagePathPieceWire[];
  /** The toolbar settings of the databases it shows, their templates among them, by data source (databaseToolbarConfigService.ts). */
  toolbarSettings?: Readonly<Record<string, DatabaseToolbarConfigMetadataResponse | undefined>>;
  /** Of "내 작업" in a workspace, its person's views (myTaskViewsKept.ts). */
  taskViews?: readonly GraphView[];
}
type StoredGraphSnapshot = {
  bootstrapRevision: number;
  graphRevision: number;
  canEdit?: boolean;
  canSuggest?: boolean;
  shown?: string[];
  identity: Omit<LocalFirstSnapshot<CachedContentGraph>, "value">;
  rest: GraphRest;
};

function bootstrapMetaKey(identity: LocalFirstSnapshotIdentity): string {
  return recordCacheMeta.bootstrap(identity.key);
}

function graphTable(identity: LocalFirstSnapshotIdentity): string {
  return recordCacheTables.blocks(identity.key);
}

async function readAll<Value>(
  cache: RecordCacheFacade,
  userId: string,
  table: string,
) {
  // A page's offline copy is read to its end, however many blocks it has
  // (2026-10-13: past 1,000 it was neither kept nor read).
  const records: Array<{ id: string; value: Value }> = [];
  let afterId: string | null = null;
  for (;;) {
    const page: RecordCacheTablePage<Value> = await cache.listTablePage<Value>(userId, {
      afterId,
      limit: READ_STEP,
      table,
    });
    records.push(...page.records);
    if (page.nextAfterId === null) return records;
    if (page.nextAfterId === afterId || page.records.length === 0) return [];
    afterId = page.nextAfterId;
  }
}

// A page's copy is replaced only by one at least as new, judged by the
// revision kept beside it (the stamp that goes with the page's table) and
// checked and written under one lock across tabs: a tab behind the others
// (hidden, or one whose read answered before a change it then missed) kept
// an older copy over the newer one another tab had kept, and the page opened
// offline with the change before the last (2026-11-11). A tab that waits past
// this for another's write is refused, and keeps again later.
const GRAPH_KEEP_LOCK_WAIT_MS = 10_000;

async function underGraphKeepLock(identity: LocalFirstSnapshotIdentity, work: () => Promise<void>): Promise<void> {
  const locks = globalThis.navigator?.locks;
  if (typeof locks?.request !== "function") return work();
  await locks.request(
    `leafen-graph-keep:${identity.principalId}:${identity.key}`,
    { signal: AbortSignal.timeout(GRAPH_KEEP_LOCK_WAIT_MS) },
    work,
  );
}

type PagePictures = { icon?: string; iconType?: string; cover?: string };

// An uploaded picture's file, from the ID or the address a page keeps for it;
// none for an emoji, a built-in icon, a gallery cover (kept by the app's
// worker as it is shown, public/sw.js) or a linked picture.
function storedFileId(value: unknown) {
  return typeof value === "string" ? nativeWorkspaceFileIdFromLocator(managedFileValueLocator(value)) : "";
}

// A page kept for offline use keeps the files it shows: its own icon and
// cover, its body's files, pictures and uploaded callout icons, and its
// rows' icons, covers and files (2026-11-11: offline a pinned page showed no
// cover, as neither covers nor icons were kept).
function managedFileKeys(graph: ContentGraph, page: PagePictures | null): string[] {
  const keys = new Set<string>();
  const addPictures = (pictures: PagePictures) => {
    for (const candidate of [pictures.iconType === "image" ? storedFileId(pictures.icon) : "", storedFileId(pictures.cover)]) {
      if (candidate) keys.add(candidate);
    }
  };
  if (page) addPictures(page);
  for (const block of graph.blocks) {
    const candidate = block.content.fileId;
    if (typeof candidate === "string" && candidate) keys.add(candidate);
    if (block.content.iconType === "image") addPictures({ icon: String(block.content.icon ?? ""), iconType: "image" });
  }
  for (const row of graph.rows) {
    addPictures(row);
    for (const value of Object.values(row.values)) {
      if (value.type !== "files" || !Array.isArray(value.value)) continue;
      for (const file of value.value) {
        if (!file || typeof file !== "object") continue;
        const candidate = Reflect.get(file, "fileId") ?? Reflect.get(file, "key");
        if (typeof candidate === "string" && candidate) keys.add(candidate);
      }
    }
  }
  return Array.from(keys);
}

export function createLocalFirstProductCache(
  cache: RecordCacheFacade = browserRecordCache,
) {
  // A long list is kept in runs (bootstrapCacheParts.ts).
  const listParts = createBootstrapPartsKeeping(cache);
  const readBootstrap = async (
    identity: LocalFirstSnapshotIdentity,
  ): Promise<LocalFirstSnapshot<Bootstrap> | null> => {
    const stored = await cache.getMeta<StoredBootstrapSnapshot>(
      identity.principalId,
      bootstrapMetaKey(identity),
    );
    if (!stored || !stored.value || typeof stored.value !== "object") return null;
    const { pageParts: marks, ...head } = stored.value as BootstrapHead;
    if (Array.isArray(marks)) {
      const pages = await listParts.readPages(identity.principalId, bootstrapMetaKey(identity), marks);
      return pages ? { ...stored, complete: true, value: { ...head, pages } } as LocalFirstSnapshot<Bootstrap> : null;
    }
    if ("pageFavorites" in stored.value) {
      return Array.isArray(stored.value.pageFavorites)
        ? stored as LocalFirstSnapshot<Bootstrap>
        : null;
    }
    const upgraded = {
      ...stored,
      value: { ...stored.value, pageFavorites: [] },
    } satisfies LocalFirstSnapshot<Bootstrap>;
    await cache.mutations.setMeta(
      identity.principalId,
      bootstrapMetaKey(identity),
      upgraded,
      { propagateFailure: true },
    );
    return upgraded;
  };

  const writeBootstrap = (snapshot: LocalFirstSnapshot<Bootstrap>) => listParts.write(snapshot, bootstrapMetaKey(snapshot));

  const dropBootstrap = async (identity: LocalFirstSnapshotIdentity) => {
    await cache.clear(identity.principalId);
    await clearOfflineWorkspaceFileCache();
  };

  const readGraph = async (
    identity: LocalFirstSnapshotIdentity,
  ): Promise<LocalFirstSnapshot<CachedContentGraph> | null> => {
    const records = await readAll<ContentGraph["blocks"][number] | StoredGraphSnapshot | StoredGraphRows | StoredGraphBlocks>(
      cache,
      identity.principalId,
      graphTable(identity),
    );
    const stored = records.find(({ id }) => id === GRAPH_SNAPSHOT_ID)?.value as StoredGraphSnapshot | undefined;
    if (!stored || typeof stored !== "object" || !("identity" in stored) || !("rest" in stored) ||
      !Number.isSafeInteger(stored.graphRevision) || stored.graphRevision < 0) {
      return null;
    }
    // Blocks and rows kept in parts, in their order; a copy kept before keeps
    // its blocks a block to a record, and its rows with the rest.
    const blocks = [
      ...records
        .filter(({ id }) => id !== GRAPH_SNAPSHOT_ID && !id.startsWith(GRAPH_ROWS_ID) && !id.startsWith(GRAPH_BLOCKS_ID))
        .map(({ value }) => value as ContentGraph["blocks"][number]),
      ...itemsOfParts<ContentGraph["blocks"][number]>(records, GRAPH_BLOCKS_ID, "blocks"),
    ];
    const rows = stored.rest.rows ?? itemsOfParts<ContentGraph["rows"][number]>(records, GRAPH_ROWS_ID, "rows");
    return {
      ...stored.identity,
      value: {
        bootstrapRevision: stored.bootstrapRevision,
        graphRevision: stored.graphRevision,
        // A copy kept by an older build keeps its views' settings as written (viewConfigRead).
        graph: { blocks, ...stored.rest, ...(stored.rest.views ? { views: viewsRead(stored.rest.views) } : {}), rows },
        ...(typeof stored.canEdit === "boolean" ? { canEdit: stored.canEdit } : {}),
        ...(typeof stored.canSuggest === "boolean" ? { canSuggest: stored.canSuggest } : {}),
        ...(Array.isArray(stored.shown) && stored.shown.every((id) => typeof id === "string") ? { shown: stored.shown } : {}),
      },
    };
  };

  const writeGraph = (
    snapshot: LocalFirstSnapshot<CachedContentGraph>,
  ): Promise<void> => underGraphKeepLock(snapshot, async () => {
    const stampKey = recordCacheMeta.blocksStamp(snapshot.key);
    const stamp = await cache.getMeta<{ graphRevision?: unknown }>(snapshot.principalId, stampKey);
    const keptRevision = stamp?.graphRevision;
    if (typeof keptRevision === "number" && keptRevision > snapshot.value.graphRevision) return;
    const { blocks, rows, ...rest } = snapshot.value.graph;
    const records: Array<{
      id: string;
      value: StoredGraphBlocks | StoredGraphSnapshot | StoredGraphRows;
    }> = [
      ...partRecords(keptBlockParts, GRAPH_BLOCKS_ID, "blocks", graphTable(snapshot), blocks) as Array<{ id: string; value: StoredGraphBlocks }>,
      ...partRecords(keptRowParts, GRAPH_ROWS_ID, "rows", graphTable(snapshot), rows) as Array<{ id: string; value: StoredGraphRows }>,
      {
        id: GRAPH_SNAPSHOT_ID,
        value: {
          bootstrapRevision: snapshot.value.bootstrapRevision,
          graphRevision: snapshot.value.graphRevision,
          ...(typeof snapshot.value.canEdit === "boolean" ? { canEdit: snapshot.value.canEdit } : {}),
          ...(typeof snapshot.value.canSuggest === "boolean" ? { canSuggest: snapshot.value.canSuggest } : {}),
          ...(snapshot.value.shown?.length ? { shown: snapshot.value.shown } : {}),
          identity: {
            complete: true,
            key: snapshot.key,
            principalId: snapshot.principalId,
            serverKey: snapshot.serverKey,
            version: 1,
          },
          rest,
        },
      },
    ];
    // The copy, its stamp and its place among the copies kept, in one task (recordCache.ts keepBlockPage).
    await cache.keepBlockPage<StoredGraphBlocks | StoredGraphSnapshot | StoredGraphRows>(snapshot.principalId, snapshot.key, {
      metaKey: stampKey,
      metaValue: { graphRevision: snapshot.value.graphRevision },
      records,
      table: graphTable(snapshot),
    });
  });

  // A page its reader no longer gets to: its copy goes, and with it the files and pictures kept here of it — its icon
  // and cover as `last` shown, where the list kept here has let the page go already.
  const dropGraph = async (identity: LocalFirstSnapshotIdentity, last: PagePictures | null = null): Promise<void> => {
    const graph = await readGraph(identity);
    const pictures = last ?? await keptPagePictures(identity.principalId, identity.key).catch(() => null);
    const files = graph ? managedFileKeys(graph.value.graph, pictures) : [];
    // The text goes whether or not they could.
    if (files.length) await evictCachedWorkspaceFiles(files, identity.principalId).catch(() => undefined);
    await forgetGraph(identity, graph);
  };

  // A page's copy and all that is kept beside it — its stamp, its own reads (its title in them), its place among the
  // copies and its pin — but its files, which other pages may show.
  const forgetGraph = async (identity: LocalFirstSnapshotIdentity, read?: LocalFirstSnapshot<CachedContentGraph> | null): Promise<void> => {
    const graph = read === undefined ? await readGraph(identity).catch(() => null) : read;
    await cache.mutations.settleTerminalAbsence(identity.principalId, { pageIds: [identity.key] });
    await Promise.all((graph?.value.graph.dataSources ?? []).map(({ id }) => cache.setOfflinePin(identity.principalId, id, false)));
  };

  // The pages with a copy here, the last read first.
  const keptPageIds = async (userId: string): Promise<string[]> => {
    const ids: string[] = [];
    for (let cursorId: string | null = null; ;) {
      const step: { nextCursorId: string | null; pageIds: string[] } = await cache.listCachedBlockPageIds(userId, { cursorId, limit: KEPT_PAGES_STEP });
      ids.push(...step.pageIds);
      if (step.nextCursorId === null || !step.pageIds.length) return ids;
      cursorId = step.nextCursorId;
    }
  };

  const setPin = async (userId: string, pageId: string, pinned: boolean) => {
    const identity = { key: pageId, principalId: userId, serverKey: globalThis.location?.origin ?? "local" };
    const graph = await readGraph(identity);
    const databaseIds = graph?.value.graph.dataSources.map(({ id }) => id) ?? [];
    await cache.setOfflinePin(userId, pageId, pinned);
    await Promise.all(databaseIds.map((databaseId) => cache.setOfflinePin(
      userId,
      databaseId,
      pinned,
    )));
  };

  // The page's own icon and cover as last kept here: from the workspace's
  // page list, or a database page's own read.
  const keptPagePictures = async (userId: string, pageId: string): Promise<PagePictures | null> => {
    const listKey = recordCacheMeta.bootstrap(BOOTSTRAP_CACHE_KEY);
    const list = await cache.getMeta<StoredBootstrapSnapshot>(userId, listKey);
    const listed = await listParts.keptPage(userId, listKey, list?.value as BootstrapHead | undefined, pageId);
    if (listed) return listed;
    return (await rowPage.read({ key: pageId, principalId: userId, serverKey: serverIdentity() }))?.page?.row ?? null;
  };

  const warmPin = async (userId: string, pageId: string) => {
    const identity = { key: pageId, principalId: userId, serverKey: globalThis.location?.origin ?? "local" };
    const graph = await readGraph(identity);
    if (!graph) return { complete: false };
    const databaseIds = graph.value.graph.dataSources.map(({ id }) => id);
    await Promise.all(databaseIds.map((databaseId) => cache.touchDatabase(userId, databaseId)));
    const fileKeys = managedFileKeys(graph.value.graph, await keptPagePictures(userId, pageId));
    const filesCached = await cacheWorkspaceFilesForOffline(fileKeys);
    const filesComplete = filesCached && await hasCachedWorkspaceFiles(fileKeys);
    return { complete: filesComplete };
  };

  // A page's own reads, kept beside its body's blocks; they go with them
  // (recordCacheKeys `rowPage`, keptRowPage.ts).
  const rowPage = {
    read: async (identity: LocalFirstSnapshotIdentity) => {
      const stored = await cache.getMeta<LocalFirstSnapshot<KeptRowPage> | null>(
        identity.principalId, recordCacheMeta.rowPage(identity.key));
      return stored?.complete && stored.version === 1 && stored.key === identity.key
        && stored.principalId === identity.principalId && stored.serverKey === identity.serverKey ? stored.value : null;
    },
    /** Keeps these of the page's reads, the others as they were. */
    keep: (identity: LocalFirstSnapshotIdentity, reads: KeptRowPage) => cache.mutations.updateMeta<LocalFirstSnapshot<KeptRowPage> | null>(
      identity.principalId, recordCacheMeta.rowPage(identity.key), (current) => {
        const before = current?.serverKey === identity.serverKey ? current.value : {};
        return { complete: true, ...identity, version: 1, value: { ...before, ...reads,
          ...(reads.toolbarSettings ? { toolbarSettings: { ...before.toolbarSettings, ...reads.toolbarSettings } } : {}) } };
      }, { propagateFailure: true }),
    drop: (identity: LocalFirstSnapshotIdentity) => cache.mutations.setMeta(
      identity.principalId, recordCacheMeta.rowPage(identity.key), null, { propagateFailure: true }),
  };

  // The template changes written here the server may lack, kept until it
  // answers them (templateDraftSend.ts); they go with the person's copies.
  const templateDrafts = {
    read: (userId: string) => cache.getMeta<unknown>(userId, recordCacheMeta.templateDrafts()),
    /** Writes the record `change` makes of the one kept. */
    change: (userId: string, change: (stored: unknown) => unknown) => cache.mutations.updateMeta<unknown>(
      userId, recordCacheMeta.templateDrafts(), change, { propagateFailure: true }),
  };

  // What the server answered last, for one that takes its data over (answeredLately.ts); it goes with the person's copies.
  const answeredLately = {
    read: (userId: string, slot: number) => cache.getMeta<unknown>(userId, recordCacheMeta.answeredLately(slot)),
    change: (userId: string, slot: number, change: (stored: unknown) => unknown) => cache.mutations.updateMeta<unknown>(
      userId, recordCacheMeta.answeredLately(slot), change, { propagateFailure: true }),
  };

  return {
    answeredLately,
    bootstrap: { dropCache: dropBootstrap, readCache: readBootstrap, writeCache: writeBootstrap },
    rowPage,
    templateDrafts,
    clear: async (userId: string) => {
      await cache.clear(userId);
      await clearOfflineWorkspaceFileCache();
    },
    // A lock change keeps the page copies, sealed again for the next key;
    // the files kept for offline go, as they are kept in the clear and the
    // lock keeps none (offlineFiles.ts).
    carryUnderCustody: async (
      userId: string,
      change: { from: RecordCacheCustodyKey; to: RecordCacheCustodyKey },
    ) => {
      await carryBrowserRecordCacheUnderCustody(userId, change);
      await clearOfflineWorkspaceFileCache();
    },
    graph: {
      dropCache: dropGraph,
      forgetCopy: (identity: LocalFirstSnapshotIdentity) => forgetGraph(identity),
      keptPageIds,
      readCache: readGraph,
      writeCache: writeGraph,
      /** The revision of the page's copy kept here, read without the copy; null when none is kept. */
      keptRevision: async (identity: LocalFirstSnapshotIdentity) => {
        const stamp = await cache.getMeta<{ graphRevision?: unknown }>(
          identity.principalId, recordCacheMeta.blocksStamp(identity.key));
        return typeof stamp?.graphRevision === "number" ? stamp.graphRevision : null;
      },
    },
    pins: {
      getPins: (userId: string) => cache.getOfflinePins(userId),
      setPin,
      warm: warmPin,
    },
    resetRuntime: () => cache.resetRuntime(),
  };
}

export const localFirstProductCache = createLocalFirstProductCache();
