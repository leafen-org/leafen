// A database's settings — its templates and its task settings — live outside
// its page's graph: once they change in another tab, by another person or an
// agent, the server tells the page's room their revision
// (database_settings_room_word.go), and a template's own room the same,
// naming the database's page. Each reader of those settings then reads them
// again (databaseToolbarConfigService.ts): a template's open editor shows a
// value set elsewhere, the part being written here left as it is, and the
// "새로 만들기 ⌄" menu a template renamed or added elsewhere — before, both
// kept what they read as they opened until their own person saved or the page
// was reloaded.

const DATABASE_SETTINGS_REVISION_EVENT = "leafen:database-settings-revision";

/** Whose settings changed: the page the database is on, and its data source where told. */
export type DatabaseSettingsChange = { pageId: string; dataSourceId?: string };

const text = (value: unknown) => typeof value === "string" && value ? value : undefined;

/** The settings' revision the server's own awareness state tells a room, with the database it names, if it tells one. */
export function announcedDatabaseSettings(state: unknown): { revision: number; pageId?: string; dataSourceId?: string } | null {
  const said = (state as { leafenDatabaseSettings?: { revision?: unknown; pageId?: unknown; dataSourceId?: unknown } } | null)?.leafenDatabaseSettings;
  const revision = said?.revision;
  if (typeof revision !== "number" || !Number.isSafeInteger(revision) || revision <= 0) return null;
  return { revision, pageId: text(said?.pageId), dataSourceId: text(said?.dataSourceId) };
}

/** Tells the readers of a database's settings that they changed. */
export function announceDatabaseSettingsRevision(change: DatabaseSettingsChange) {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new CustomEvent<DatabaseSettingsChange>(DATABASE_SETTINGS_REVISION_EVENT, { detail: change }));
}

/** Follows the changes told of any database's settings. */
export function onDatabaseSettingsRevision(listener: (change: DatabaseSettingsChange) => void): () => void {
  if (typeof window === "undefined") return () => {};
  const handle = (event: Event) => {
    const change = (event as CustomEvent<DatabaseSettingsChange>).detail;
    if (change?.pageId) listener(change);
  };
  window.addEventListener(DATABASE_SETTINGS_REVISION_EVENT, handle);
  return () => window.removeEventListener(DATABASE_SETTINGS_REVISION_EVENT, handle);
}
