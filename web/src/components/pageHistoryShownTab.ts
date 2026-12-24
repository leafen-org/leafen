import { useMemo, useSyncExternalStore } from "react";
import { readDatabaseViewChoice, useDatabaseViewChoices, writeDatabaseViewChoice } from "@/lib/databaseViewChoice";
import { pageHistoryTableKey } from "@/lib/pageHistoryChanges";
import type { PageHistoryDatabase, PageHistoryDatabaseView } from "@/pageHistoryWire.generated";
import { useProductPages } from "./product/productPagesContext";

// The tab chosen in a version's preview is the person's view of that
// database, as a tab chosen on the database is (databaseViewChoice): the
// preview opens on it, and the database shows the one chosen there, which
// undo doesn't take back. Chosen in one version, it stays
// in the others and in the restore window's preview. Where no one is signed
// in, or for a view with no ID, the history keeps it alone, by block.
const chosenTabs = new Map<string, number>();
// The views its reader added to a version on a phone (addPageHistoryView), by block.
let addedViews: ReadonlyMap<string, readonly PageHistoryDatabaseView[]> = new Map();
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
};

function chooseTab(blockId: string, index: number, viewId: string | undefined, userId: string | undefined) {
  if (userId && viewId) {
    chosenTabs.delete(blockId);
    writeDatabaseViewChoice(userId, blockId, viewId);
  } else chosenTabs.set(blockId, index);
  changed();
}

function changed() {
  for (const listener of listeners) listener();
}

/**
 * Draws a version's database by another layout, as a view after its others,
 * the one shown: to look at what the version held, in that version alone. The
 * database keeps nothing of it, and it is gone once the version closes
 * (dropPageHistoryViews).
 */
export function addPageHistoryView(database: PageHistoryDatabase, view: PageHistoryDatabaseView) {
  addedViews = new Map(addedViews).set(database.blockId, [...(addedViews.get(database.blockId) ?? []), view]);
  chosenTabs.set(database.blockId, tabsOf(database).length);
  changed();
}

export function dropPageHistoryViews(blockId: string) {
  if (!addedViews.has(blockId)) return;
  const kept = new Map(addedViews);
  kept.delete(blockId);
  addedViews = kept;
  chosenTabs.delete(blockId);
  changed();
}

/** A version's databases, each with the views its reader added to it. */
export function usePageHistoryAddedViews(databases: readonly PageHistoryDatabase[]) {
  const added = useSyncExternalStore(subscribe, () => addedViews);
  return useMemo(() => added.size === 0 ? databases : databases.map((database) => {
    const views = added.get(database.blockId);
    return views ? { ...database, views: [...(database.views ?? []), ...views] } : database;
  }), [added, databases]);
}

function tabsOf(database: PageHistoryDatabase) {
  const sources = database.sources ?? [], first = database.dataSourceId ?? sources[0]?.dataSourceId, views = database.views ?? [];
  return sources.length > 1 ? views.filter((view) => sources.some((source) => source.dataSourceId === (view.dataSourceId || first))) : views;
}

/**
 * The tabs of a version's inline database, those of the sources it shows,
 * and the one chosen (chooseTab), else the first; with the source it shows
 * and that source's table then, drawn by the chosen view: the database's own
 * for its first source.
 */
export function useShownTab(database: PageHistoryDatabase) {
  const userId = useProductPages()?.session?.user.id;
  useDatabaseViewChoices();
  const kept = useSyncExternalStore(subscribe, () => chosenTabs.get(database.blockId));
  const sources = database.sources ?? [];
  const first = database.dataSourceId ?? sources[0]?.dataSourceId;
  const views = database.views ?? [];
  const tabs = tabsOf(database);
  const chosenId = readDatabaseViewChoice(userId, database.blockId);
  const chosen = kept ?? tabs.findIndex((view) => view.id && view.id === chosenId);
  const index = chosen >= 0 && chosen < tabs.length ? chosen : 0;
  const sourceId = tabs[index]?.dataSourceId || first;
  const source = sources.length > 1 ? sources.find((candidate) => candidate.dataSourceId === sourceId) ?? sources[0] : undefined;
  const shownViews = tabs[index] ? [tabs[index]] : [];
  const table = !source || source.dataSourceId === first ? { ...database, views: shownViews.length ? shownViews : views } : { ...source, views: shownViews };
  const choose = (at: number) => chooseTab(database.blockId, at, tabs[at]?.id, userId);
  return { tabs, index, source, table, choose, key: source && source.dataSourceId !== first ? pageHistoryTableKey(database.blockId, source.dataSourceId ?? "") : database.blockId };
}
