import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { api } from "@/api";
import type { LibraryViewId } from "@/lib/router";
import type { Session } from "@/types";
import {
  workspaceMembershipBounds,
  type DatabaseVisit,
  type InlineDatabaseProjection,
  type LibraryPage,
  type PageVisit,
} from "@/workspaceMembershipWire.generated";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { isLibraryFilterColumn, type LibraryQuickFilter } from "./libraryFilters";
import { isLibraryGroupColumn, type LibraryGroupColumn } from "./libraryGrouping";
import { parseStored, personValue, storePersonValue } from "@/lib/browserStorage";
import { isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import { noteRowsBackHere, useRowsTrashedHere, type RowsTrashedHere } from "@/lib/rowsTrashedHere";
import { useRowsNamedAlone } from "@/lib/rowsNamedAlone";
import { subscribeVisitsHere, visitsHereNow, withVisitsHere } from "@/lib/pageVisitsHere";
import { LIBRARY_VIEW_ORDER_KEY, readLibraryViewOrder } from "./libraryViewOrder";
import type { FilterGroup } from "@/lib/types";
import { DEFAULT_LIBRARY_COLUMNS, LIBRARY_COLUMNS, type LibraryColumn, type LibrarySort } from "./libraryModel";

const PAGE_VISITS_CHANGED = "leafen:page-visits-changed";

/** Has every list of the reader's visits read them again, as after "최근 항목에서 제거". */
export function announcePageVisitsChanged() {
  window.dispatchEvent(new Event(PAGE_VISITS_CHANGED));
}

/**
 * The reader's visits as read: `ready` once the server gave them (an empty
 * list then means there are none), `loading` before its first answer,
 * `offline` while it doesn't answer and none were read this visit, `failed`
 * when it refused and none were read. `readAt` is when the list shown was
 * asked for (0 before any), and `answerAt` when the server was asked for the
 * answer it gave: then, or a moment before, where another part's read served
 * it (workspaceMembershipApi.ts readPageVisits). `databases` are the databases
 * held in pages' bodies they opened alone, read apart from the pages, which
 * the search window and the lists of recent pages read (searchVisits.ts, withDatabaseVisits).
 */
export type PageVisitsRead = {
  state: "loading" | "ready" | "offline" | "failed"; list: PageVisit[]; databases?: DatabaseVisit[]; readAt: number; answerAt: number;
};
type VisitsLastRead = Pick<PageVisitsRead, "list" | "databases" | "readAt" | "answerAt">;

// The visits last read by each reader in each workspace this visit, shown
// while the server doesn't answer, as Home's "최근 편집" (HomeRecents.tsx).
const visitsLastRead = new Map<string, VisitsLastRead>();
const NOT_READ = { list: [], readAt: 0, answerAt: 0 };

/**
 * The reader's latest visits in the workspace, newest first, read again
 * when the refresh key (such as the page open) changes or the visits do,
 * with whether they were read: a list not read isn't an empty one
 * (2026-11-14: a guest's Home, reloaded offline, said no page was visited).
 */
export function usePageVisitsRead(session: Session | null, workspaceId: string, refreshKey: string | null = null): PageVisitsRead {
  // Without a reader nothing is read (a menu with no page behind it, mentionLead.ts).
  const key = `${session?.user.id ?? ""}\u0000${workspaceId}`;
  const [visits, setVisits] = useState<PageVisitsRead & { of: string }>(() => {
    const kept = visitsLastRead.get(key);
    return { of: key, state: kept ? "ready" : "loading", ...(kept ?? NOT_READ) };
  });
  const [changes, setChanges] = useState(0);
  // Its reads again while the server doesn't answer are tries in a row, each pause longer (serverReach.ts).
  const [tries] = useState(triesInRow);
  useEffect(() => {
    const changed = () => setChanges((count) => count + 1);
    window.addEventListener(PAGE_VISITS_CHANGED, changed);
    return () => window.removeEventListener(PAGE_VISITS_CHANGED, changed);
  }, []);
  useEffect(() => {
    if (!session) return undefined;
    const controller = new AbortController();
    let stopRetry: (() => void) | undefined;
    const readAt = Date.now();
    let answerAt = readAt;
    api.readPageVisits(session, workspaceId, controller.signal, (at) => { answerAt = at; })
      .then((read) => {
        const databases = read.databases ?? [];
        visitsLastRead.set(key, { list: read.visits, databases, readAt, answerAt });
        setVisits({ of: key, state: "ready", list: read.visits, databases, readAt, answerAt });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        // The visits read stay. Without the server they are read again once
        // it may answer (as Home's other lists, HomeMyTasks.tsx).
        const unreachable = isServerUnreachable(error);
        const kept = visitsLastRead.get(key);
        setVisits((current) => current.of === key && current.state === "ready" ? current
          : kept ? { of: key, state: "ready", ...kept }
            : { of: key, state: unreachable ? "offline" : "failed", ...NOT_READ });
        if (unreachable) stopRetry = retryWhenServerMayAnswer(() => setChanges((count) => count + 1), tries);
      });
    return () => {
      controller.abort();
      stopRetry?.();
    };
  }, [changes, key, refreshKey, session, tries, workspaceId]);
  if (visits.of === key) return visits;
  const kept = visitsLastRead.get(key);
  return { state: kept ? "ready" : "loading", ...(kept ?? NOT_READ) };
}

/** A visit the lists of recent pages list: a page's, or a database's a page's body holds that the reader opened alone. */
export type RecentVisit = PageVisit & { openedAlone?: DatabaseVisit };

/**
 * The visits the lists of recent pages show — the sidebar's "최근 항목" and
 * the library's "최근" — newest first: the pages', in their order, and among
 * them by when they were opened the databases pages' bodies hold that the
 * reader opened alone, each by its own ID.
 */
export function withDatabaseVisits(list: readonly PageVisit[], databases: readonly DatabaseVisit[] | undefined): RecentVisit[] {
  if (!databases?.length) return list as RecentVisit[];
  const merged: RecentVisit[] = [];
  let next = 0;
  for (const visit of list) {
    for (; next < databases.length && Date.parse(databases[next].visitedAt) > Date.parse(visit.visitedAt); next += 1) {
      merged.push(openedAloneVisit(databases[next]));
    }
    merged.push(visit);
  }
  return [...merged, ...databases.slice(next).map(openedAloneVisit)];
}

const openedAloneVisit = (visit: DatabaseVisit): RecentVisit => ({ pageId: visit.database.containerId, visitedAt: visit.visitedAt, openedAlone: visit });

/** The reader's visits as the library's "최근" lists them (withDatabaseVisits). */
export function useRecentVisits(session: Session | null, workspaceId: string): RecentVisit[] {
  const { list, databases } = usePageVisitsRead(session, workspaceId);
  return useMemo(() => withDatabaseVisits(list, databases), [databases, list]);
}

/** The reader's latest visits in the workspace as read so far (usePageVisitsRead). */
export function usePageVisits(session: Session | null, workspaceId: string, refreshKey: string | null = null) {
  return usePageVisitsRead(session, workspaceId, refreshKey).list;
}

/**
 * The reader's visits as usePageVisitsRead reads them, with the visits made
 * on this device that the server hadn't kept when they were read first
 * (lib/pageVisitsHere.ts): a page opened a moment ago is visited at once, as
 * Home lists it and the move window suggests it. Lists that don't take it so
 * at once read usePageVisitsRead.
 */
export function usePageVisitsReadNow(session: Session | null, workspaceId: string, refreshKey: string | null = null): PageVisitsRead {
  const read = usePageVisitsRead(session, workspaceId, refreshKey);
  const here = useSyncExternalStore(subscribeVisitsHere, visitsHereNow, visitsHereNow);
  const userId = session?.user.id;
  const list = useMemo(() => userId ? withVisitsHere(read.list, read.answerAt, userId, workspaceId, here) : read.list,
    [here, read.list, read.answerAt, userId, workspaceId]);
  return list === read.list ? read : { ...read, list };
}

/** The reader's visits as they are now (usePageVisitsReadNow). */
export function usePageVisitsNow(session: Session | null, workspaceId: string, refreshKey: string | null = null) {
  return usePageVisitsReadNow(session, workspaceId, refreshKey).list;
}

/**
 * What was read of databases pages' bodies hold, opened alone, on the page
 * the workspace's list has each on now: read once, a database moved since
 * names its new page at once.
 */
function onListedPages(read: ReadonlyMap<string, LibraryPage>, listed: readonly InlineDatabaseProjection[] | undefined): ReadonlyMap<string, LibraryPage> {
  let moved: Map<string, LibraryPage> | null = null;
  for (const database of listed ?? []) {
    const detail = read.get(database.containerId);
    if (!detail?.database || detail.row || detail.database.containerPageId === database.pageId) continue;
    moved ??= new Map(read);
    moved.set(database.containerId, { ...detail, database: { ...detail.database, containerPageId: database.pageId } });
  }
  return moved ?? read;
}

/**
 * Who made the pages shown and when the reader last visited them, read for
 * the pages not read yet, as many at once as the server takes. A database
 * opened alone shows on the page it is on now (onListedPages) and is read
 * again once the workspace's list holds it anew — its page changed: archived,
 * moved, edited — so its row's edit and editor follow. With
 * `readAgain`, every page given is read again whenever it changes: a list that
 * stays up as the person works — the search window's visited pages, read
 * again as it opens — keeps a row's edit time and editor as they are now, a
 * row's page edited since (its title or body) among them, which the
 * workspace's list doesn't hold. A page the server gave nothing of is asked
 * about anew once the list, having let it go, names it again, or the server
 * names it on its own (rowsNamedAlone.ts), and a row this device sent to the
 * trash once the server has answered for that (rowsTrashedHere.ts): given
 * back, it is out of the trash.
 */
export function useLibraryPages(session: Session | null, workspaceId: string, pageIds: readonly string[], readAgain?: unknown) {
  const [read, setRead] = useState<{ workspaceId: string; pages: Map<string, LibraryPage>; listedAs: Map<string, InlineDatabaseProjection>;
    readWith: Map<string, unknown>; nothing: PagesWithNothing }>(
    () => ({ workspaceId, pages: new Map(), listedAs: new Map(), readWith: new Map(), nothing: NOTHING }),
  );
  const [failed, setFailed] = useState(false);
  const listed = useProductPagesSelect((product) => product?.inlineDatabases);
  const listedById = useMemo(() => new Map((listed ?? []).map((database) => [database.containerId, database])), [listed]);
  const known = read.workspaceId === workspaceId ? read.pages : null;
  const stale = (id: string) => {
    const now = listedById.get(id);
    return Boolean(now && known?.get(id)?.database && read.listedAs.get(id) !== now);
  };
  const readBefore = (id: string) => readAgain !== undefined && read.readWith.get(id) !== readAgain;
  const trashed = useRowsTrashedHere(), named = useRowsNamedAlone();
  const nothing = known ? read.nothing : NOTHING;
  if (nothing.size) {
    const left = withoutUnnamed(nothing, pageIds);
    if (left !== nothing) setRead({ ...read, nothing: left, pages: new Map([...read.pages].filter(([id, page]) => !nothing.has(id) || left.has(id) || page.row)) });
  }
  const namedSince = (id: string) => nothing.has(id) && nothing.get(id) !== named.get(id);
  const unread = (id: string) => {
    const trash = trashed.get(id);
    if (trash) return trash.state === "answered" && (!nothing.has(id) || namedSince(id) || readBefore(id));
    return !known?.has(id) || namedSince(id) || stale(id) || readBefore(id);
  };
  const missing = pageIds.filter(unread).slice(0, workspaceMembershipBounds.libraryPagesLimit);
  const missingKey = `${missing.map((id) => `${id}\u0002${named.get(id) ?? ""}`).join("\u0000")}\u0001${String(readAgain ?? "")}`;
  useEffect(() => {
    if (missing.length === 0 || !session) return undefined;
    const controller = new AbortController();
    const listedAs = missing.flatMap((id) => { const now = listedById.get(id); return now ? [[id, now] as const] : []; });
    const readWith = readAgain;
    api.readLibraryPages(session, workspaceId, missing, controller.signal)
      .then((result) => {
        setFailed(false);
        const given = new Set(result.pages.map((page) => page.pageId));
        noteRowsBackHere(result.pages.flatMap((page) => page.row ? [page.pageId] : []), trashed);
        setRead((current) => {
          const same = current.workspaceId === workspaceId;
          const pages = new Map(same ? current.pages : []);
          // A page the server doesn't give back is remembered as read, with nothing to show; a row this device sent to the trash
          // stays as read before, to stand again at once as it takes it back.
          for (const id of missing) if (!given.has(id) && !trashed.has(id)) pages.set(id, { pageId: id, creatorName: "", lastEditorName: "", visitedAt: "" });
          for (const page of result.pages) pages.set(page.pageId, page);
          const readAt = new Map(same ? current.readWith : []);
          for (const id of missing) readAt.set(id, readWith);
          const nothing = new Map([...(same ? current.nothing : []), ...missing.map((id) => [id, named.get(id)] as const)].filter(([id]) => !given.has(id)));
          return { workspaceId, pages, listedAs: new Map([...(same ? current.listedAs : []), ...listedAs]), readWith: readAt, nothing };
        });
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
    // The pages to read are the ones missingKey names, a database's as the list holds it then.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [missingKey, session, workspaceId]);
  const pages = useMemo(() => withoutTrashedRows(onListedPages(known ?? NO_LIBRARY_PAGES, listed), trashed), [known, listed, trashed]);
  return { pages, failed };
}

// A row this device sent to the trash since it was read shows as one the server doesn't give back.
function withoutTrashedRows(read: ReadonlyMap<string, LibraryPage>, trashed: RowsTrashedHere) {
  const going = [...trashed.keys()].filter((id) => read.get(id)?.row);
  if (!going.length) return read;
  const left = new Map(read);
  for (const id of going) left.set(id, { ...left.get(id)!, row: undefined });
  return left;
}

/** The pages the server gave nothing of, each with how many times it had named it on its own when it was asked. */
type PagesWithNothing = ReadonlyMap<string, number | undefined>;

// Those of them that the list still names; the same when it names them all.
function withoutUnnamed(nothing: PagesWithNothing, pageIds: readonly string[]) {
  const listed = new Set(pageIds), left = [...nothing].filter(([id]) => listed.has(id));
  return left.length === nothing.size ? nothing : new Map(left);
}

const NO_LIBRARY_PAGES: ReadonlyMap<string, LibraryPage> = new Map();
const NOTHING: PagesWithNothing = new Map();

/**
 * A library view's sort, wrapped columns, shown columns in their order,
 * filters and grouping, as its column menus, "속성 표시 여부" and filter bar
 * set them.
 */
export type LibraryViewSettings = {
  sort: LibrarySort | null;
  /** The sorts after the first, which settle what it leaves even. */
  moreSorts?: LibrarySort[];
  wrap: LibraryColumn[];
  columns: LibraryColumn[];
  /** The columns hidden since the view opened first, the last one hidden first (libraryHiddenColumns). */
  hidden?: LibraryColumn[];
  filters: LibraryQuickFilter[];
  /** The advanced filter's group of rules and groups, applied with the quick filters. */
  filterGroup: FilterGroup | null;
  groupBy: LibraryGroupColumn | null;
  /** "보관된 페이지 포함": the archived pages listed too, where the view offers it (librarySettingsItems). */
  includeArchived?: boolean;
  /** Kept since the view's sort became one with its sidebar section's (useLibrarySectionSort). */
  section?: boolean;
};

const defaultSettings = (columns: readonly LibraryColumn[]): LibraryViewSettings => ({
  sort: null, wrap: [], columns: [...columns], filters: [], filterGroup: null, groupBy: null,
});

/** A stored filter on a column a filter reads; a group from elsewhere is left out. */
function storedFilters(list: unknown): LibraryQuickFilter[] {
  if (!Array.isArray(list)) return [];
  return list.filter((filter): filter is LibraryQuickFilter => typeof filter === "object" && filter !== null
    && typeof (filter as { propertyId?: unknown }).propertyId === "string"
    && isLibraryFilterColumn((filter as { propertyId: string }).propertyId)
    && typeof (filter as { operator?: unknown }).operator === "string");
}

const LIBRARY_VIEW_KEY = "leafen:library-view:v1";

function readLibraryViewSettings(userId: string, place: string, columnsAtFirst: readonly LibraryColumn[],
  sortAtFirst: LibrarySort | null): LibraryViewSettings {
  try {
    const stored = parseStored(personValue(LIBRARY_VIEW_KEY, {
      userId, part: place, previous: [`${LIBRARY_VIEW_KEY}:${userId}:${place}`],
    })) as Partial<LibraryViewSettings> | null;
    const sortable = LIBRARY_COLUMNS.filter((column) => column !== "source") as readonly string[];
    const valid = (one: LibrarySort | null | undefined) => Boolean(one && sortable.includes(one.column)
      && (one.direction === "ascending" || one.direction === "descending"));
    // A view never sorted here has its own sort; one whose sort was taken off keeps none.
    const sort = stored && "sort" in stored ? valid(stored.sort) ? stored.sort! : null : sortAtFirst;
    const moreSorts = Array.isArray(stored?.moreSorts) ? stored.moreSorts.filter(valid) : [];
    const known = (list: unknown) => Array.isArray(list)
      ? [...new Set(list.filter((column): column is LibraryColumn => LIBRARY_COLUMNS.includes(column)))] : null;
    const wrap = known(stored?.wrap) ?? [];
    // The page name always shows, first.
    const shown = known(stored?.columns);
    const columns: LibraryColumn[] = shown ? ["name", ...shown.filter((column) => column !== "name")] : [...columnsAtFirst];
    const hidden = known(stored?.hidden)?.filter((column) => !columns.includes(column)) ?? [];
    const groupBy = typeof stored?.groupBy === "string" && isLibraryGroupColumn(stored.groupBy) ? stored.groupBy : null;
    const group = stored?.filterGroup;
    const filterGroup = group && typeof group === "object" && Array.isArray(group.filters) ? group : null;
    return { sort, moreSorts, wrap, columns, hidden, filters: storedFilters(stored?.filters), filterGroup, groupBy,
      includeArchived: stored?.includeArchived === true, ...(stored?.section === true ? { section: true } : {}) };
  } catch {
    return { ...defaultSettings(columnsAtFirst), sort: sortAtFirst };
  }
}

/**
 * A library view's settings for this person in this browser, kept for the
 * next visit.
 */
export function useLibraryViewSettings(userId: string, place: string, columnsAtFirst: readonly LibraryColumn[] = DEFAULT_LIBRARY_COLUMNS,
  sortAtFirst: LibrarySort | null = null) {
  const key = `${userId}:${place}`;
  const [state, setState] = useState(() => ({ key, settings: readLibraryViewSettings(userId, place, columnsAtFirst, sortAtFirst) }));
  const settings = state.key === key ? state.settings : readLibraryViewSettings(userId, place, columnsAtFirst, sortAtFirst);
  function change(next: LibraryViewSettings) {
    setState({ key, settings: next });
    // Without storage the setting lasts while the library is open.
    storePersonValue(LIBRARY_VIEW_KEY, JSON.stringify(next), { userId, part: place });
  }
  return [settings, change] as const;
}

/**
 * The reader's order of the library's views in a workspace, as the list of
 * views' handles set it, kept for this
 * person in this browser as the views' settings are.
 */
export function useLibraryViewOrder(userId: string, workspaceId: string, views: readonly LibraryViewId[]) {
  const key = `${userId}:${workspaceId}:${views.join(",")}`;
  const [state, setState] = useState(() => ({ key, order: readLibraryViewOrder(userId, workspaceId, views) }));
  const order = state.key === key ? state.order : readLibraryViewOrder(userId, workspaceId, views);
  function move(view: LibraryViewId, target: LibraryViewId, after: boolean) {
    if (view === target) return;
    const without = order.filter((entry) => entry !== view);
    const at = without.indexOf(target);
    if (at < 0) return;
    const next = [...without.slice(0, at + (after ? 1 : 0)), view, ...without.slice(at + (after ? 1 : 0))];
    setState({ key, order: next });
    storePersonValue(LIBRARY_VIEW_ORDER_KEY, JSON.stringify(next), { userId, part: workspaceId });
  }
  return [order, move] as const;
}
