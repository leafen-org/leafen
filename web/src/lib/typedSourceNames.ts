/*
 * The names typed here for data sources, before they are saved, for the one
 * owner of the names this screen shows (pageNameRecords.ts): a source's name
 * typed — in an inline database's name, its page opened alone, its sidebar
 * row's rename box — is shown wherever the source is named as one of the
 * names it was typed over this time, and in the sidebar rows of the
 * databases it alone names (by their IDs), at each key, before the list or a
 * view's database is read again with it. So is the name of its own a
 * database of several sources keeps on its block, typed on its page opened
 * alone, in its sidebar rows: Notion's row follows each key typed there.
 *
 * A name typed stands until what names the source holds it: once its save
 * lands and the workspace's list has it — each listed database it names, each
 * linked page named after it — or at once where nothing listed names the
 * source (the database it was typed in took it as typed). From then on the
 * source is named as read, so a name another person or an agent gives it
 * afterwards shows even where it is one of the names typed over here, as
 * Notion names a source as its last change names it. Refused, it goes at
 * once.
 */

/** A name typed: the name now, the names it was typed over this time, the source and the databases it names, and whether its save landed. */
type Typing = { title: string; over: Set<string>; source?: string; databases: readonly string[]; saved: boolean };

/** What the owner of names does with these. */
type Owner = {
  /** The places naming the source and the databases are told; at once where a key typed must show in its own frame. */
  changed(source: string | undefined, databases: readonly string[], now: boolean): void;
  /** Whether each listed page named after the source (its made name) holds it named `title`. */
  madeNamesHold(source: string, title: string): boolean;
};

// The names typed, by the source and by each database it names.
const typings = new Map<string, Typing>();
// The workspace's inline databases as its list has them now.
let listedDatabases: readonly { containerId: string; title: string }[] = [];
let owner: Owner = { changed: () => undefined, madeNamesHold: () => true };

/** The owner of names takes these in. */
export function ownTypedSourceNames(given: Owner) {
  owner = given;
}

/**
 * A name typed for a source over its name `over` (a graph's own change of
 * it): shown wherever the source is named as one of the names it was typed
 * over this time, until that is the name typed — and wherever one of the
 * `databases` it alone names is, by its ID (a sidebar row's).
 */
export function showTypedSourceName(sourceId: string, title: string, over: string, databases: readonly string[] = []) {
  show(sourceId, databases, title, over);
}

/** A database's name of its own typed over its name `over` (one of several sources'): shown in its sidebar rows, by its ID. */
export function showTypedDatabaseName(databaseId: string, title: string, over: string) {
  show(undefined, [databaseId], title, over);
}

function show(source: string | undefined, databases: readonly string[], title: string, over: string) {
  const was = typings.get(source ?? databases[0] ?? "");
  if (was?.title === title) return;
  const names = was?.over ?? new Set<string>();
  if (was) names.add(was.title);
  names.add(over);
  // The last names typed over are enough: a place names a source as it was a few keys ago at most.
  if (names.size > 64) names.delete(names.values().next().value as string);
  const typing: Typing = { title, over: names, source, databases, saved: false };
  for (const id of keysOf(typing)) typings.set(id, typing);
  owner.changed(source, databases, true);
}

/** A name the server refused, by the source or database it names: wherever it is named it is named as held again. */
export function dropTypedName(id: string) {
  const was = typings.get(id);
  if (was) letGo(was, true);
}

/** A name typed as `title`, by the source or database it names, is saved: it goes once the list has it (typedNamesListed). */
export function typedNameSaved(id: string, title: string) {
  const typing = typings.get(id);
  if (!typing || typing.title !== title || typing.saved) return;
  typing.saved = true;
  if (listedHas(typing)) letGo(typing, true);
}

/** The name typed for the source or database `id` where a place holds it named `held`; undefined where the place's own stands. */
export function typedSourceName(id: string, held: string): string | undefined {
  const typing = typings.get(id);
  return typing?.over.has(held) ? typing.title : undefined;
}

/** The workspace's inline databases as its list has them now. */
export function setListedDatabases(databases: readonly { containerId: string; title: string }[] | undefined) {
  if (databases) listedDatabases = databases;
}

/**
 * The list is drawn: each name saved it has now goes, the places naming it
 * told with it — once every place drawn from the list holds it, as a sidebar
 * row's list is handed to it as it is drawn, not before.
 */
export function typedNamesListed() {
  for (const typing of new Set(typings.values())) if (typing.saved && listedHas(typing)) letGo(typing, false);
}

/** Whether what the list holds naming the source has its name typed. */
function listedHas(typing: Typing) {
  if (typing.source && !owner.madeNamesHold(typing.source, typing.title)) return false;
  if (!typing.databases.length) return true;
  const ids = new Set(typing.databases);
  return listedDatabases.every((database) => !ids.has(database.containerId) || database.title === typing.title);
}

function letGo(typing: Typing, now: boolean) {
  for (const id of keysOf(typing)) if (typings.get(id) === typing) typings.delete(id);
  owner.changed(typing.source, typing.databases, now);
}

function keysOf(typing: Typing) {
  return typing.source ? [typing.source, ...typing.databases] : typing.databases;
}
