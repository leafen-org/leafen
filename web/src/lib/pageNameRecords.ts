import type { TextSpan } from "@/lib/types";
import { inlineDatabasePlaceholderTitle, linkedDatabaseName } from "@/components/editor/databaseTitles";
import { afterNextPaint } from "./afterPress";
import { listEditsOf } from "./pageIndex";
import { ownTypedSourceNames, typedSourceName } from "./typedSourceNames";
import { typedWordsShown } from "./typedWordsShown";

/*
 * The one owner of the names and icons this screen shows of pages, with
 * pageNames.ts (its readers) and graphRowNames.ts (a page body's rows): every
 * place that names another page — a path, a sidebar row, a link, a mention, a
 * relation's chip, a filter's page, a search hit, a notice, a tab — takes the
 * name here, so a page renamed or given a new icon anywhere is named anew
 * everywhere at once (a page made from a template was once
 * titled, and the filter in its own body still named it "새 페이지" — the
 * body had read its row before the title was typed and held it).
 *
 * What it knows of a page comes from where the screen hears of pages: the
 * workspace's page list as it is drawn (setListedPages), the rows of each
 * page body drawn (graphRowNames.ts), this screen's own change of a page's
 * name (a row's title written in its page or a cell), the pages a read names
 * (a search, a page's preview), and a title being typed — shown wherever the
 * page is named at each key, without the list drawn again at each letter,
 * which drew the whole product, its sidebar, bar and page (2026-11-14:
 * 320–376 ms from a key to its frame in a 44,000-page workspace under the NAS
 * condition at CPU ×2); the list takes the title once saved, and a title
 * typed over the name known stands only while that name stands, and goes
 * once the list has it — a name another person gives the page afterwards
 * shows, the one it was typed over too.
 *
 * Which is newer: the list keeps its own order (its reads, this screen's own
 * changes over them) and stands for its pages, read where it is, not copied
 * (a 44,000-page list changes at each title saved); a name noted otherwise
 * stands over the list's until the list's page changes, unless it is the
 * newer by the page's last edit; this screen's own change stands over a name
 * as old or older; a read stands only over an older one, so a body read
 * before a title was saved doesn't name the page as it was.
 *
 * A data source is named here as its name is now (sourceNameShown): a
 * full-page database's one source that alone names it (namingSource) as that
 * page is named, an inline database's as typed in its name (a graph's own
 * change, typedSourceNames.ts, until the list has it) — wherever a view of it
 * names it ("↗ 〈원본〉"), a linked database's own page going by the name it
 * was made with ("〈원본〉 보기", madeNameShown) and the sidebar rows of the
 * database it alone names (by the database's ID) — at each key, before it is
 * saved (a full-page source renamed in its sidebar row's rename box or in
 * its large title: the linked page's sidebar row, path, window and head
 * follow in the key's own frame).
 */

/** What names a page where it is shown: its title, the spans spelling it, its icon. */
export type PageNameFields = {
  title: string;
  titleSpans?: readonly TextSpan[];
  icon?: string;
  iconType?: string;
};

/** A page as a place holds it: its ID and what it was named by when the place took it. */
export type HeldPageName = {
  id?: string;
  title?: string | null;
  titleSpans?: readonly TextSpan[] | null;
  icon?: string | null;
  iconType?: string | null;
  updatedAt?: string | null;
};

/** Where a name comes from apart from the list: this screen's own change, or a read of the server. */
export type PageNameSource = "local" | "read";

/**
 * A listed page: a linked database's own one with the name it goes by and the
 * source it is named after (madeNameSource); a full-page database's with the
 * source its title names (namingSource).
 */
type Listed = HeldPageName & { id: string; madeName?: string; madeNameSource?: string; namingSource?: string };
type Noted = { name: PageNameFields; at?: number };
type Typing = { title: string; over: string };

// The list's pages by ID, as it was last drawn.
let listed: readonly Listed[] | null = null;
const listIndex = new Map<string, Listed>();
// Names noted apart from the list, newer than its own.
const noted = new Map<string, Noted>();
const typed = new Map<string, Typing>();
// Every title typed for a page over the name it has still, the ones typed past too (typedForPage); none typed now, till that is drawn (`stay`, called off by typing on).
const typedOver = new Map<string, { over: string; words: ReturnType<typeof typedWordsShown>; stay?: () => void }>();
// The listed linked databases' own pages named after each source (madeNameSource), by that source.
const madeNamesOf = new Map<string, Set<string>>();
// The listed full-page database pages each source names (namingSource), by that source.
const pagesNamedBy = new Map<string, string>();
// The page's version when each object a name was noted from was noted: a
// place holding that very object holds the name as it was then.
const notedAt = new WeakMap<object, number>();
// Each page's name changes, which its places read to know they are drawn anew.
const versions = new Map<string, number>();
let version = 0;
// The last changes, by version: a place drawn before them and told after
// learns which pages they named.
const LOGGED = 512;
let log: string[] = [];

const listeners = new Map<string, Set<() => void>>();
const anyListeners = new Set<(ids: ReadonlySet<string>, by: unknown) => void>();
let pending = new Set<string>();
let pendingBy: unknown = null;
let flushQueued = false;

// A source's name typed here is named anew wherever it is, and goes once the
// list's linked pages named after it have it (typedSourceNames.ts).
ownTypedSourceNames({
  changed(source, databases, now) {
    if (source) sourceChanged(source, undefined);
    for (const id of databases) noteChange(id, undefined);
    if (now) flushPageNames();
  },
  madeNamesHold: (source, title) => [...madeNamesOf.get(source) ?? []].every((id) => {
    const held = madeSourceName(listIndex.get(id));
    return held === undefined || held === title || (!title && held === inlineDatabasePlaceholderTitle());
  }),
});

/** The time of a page's last edit, as a number to compare. */
export function editedAt(updatedAt: string | null | undefined): number | undefined {
  if (!updatedAt) return undefined;
  const at = Date.parse(updatedAt);
  return Number.isNaN(at) ? undefined : at;
}

function sameSpans(left: readonly TextSpan[] | null | undefined, right: readonly TextSpan[] | null | undefined) {
  if (left === right) return true;
  if (!left?.length || !right?.length) return !left?.length && !right?.length;
  return JSON.stringify(left) === JSON.stringify(right);
}

/** Whether two names say the same. */
export function sameName(left: HeldPageName, right: HeldPageName) {
  return (left.title ?? "") === (right.title ?? "") && sameSpans(left.titleSpans, right.titleSpans)
    && (left.icon ?? "") === (right.icon ?? "") && (left.iconType ?? "none") === (right.iconType ?? "none");
}

function fieldsOf(name: HeldPageName): PageNameFields {
  return {
    title: name.title ?? "",
    ...(name.titleSpans?.length ? { titleSpans: name.titleSpans } : {}),
    ...(name.icon !== undefined && name.icon !== null ? { icon: name.icon } : {}),
    ...(name.iconType ? { iconType: name.iconType } : {}),
  };
}

/** The newest name known of the page: one noted apart from the list where it stands, else the list's. */
function newest(id: string): { name: HeldPageName; at: number | undefined; listed: boolean } | undefined {
  const own = noted.get(id), page = listIndex.get(id);
  if (own) return { name: own.name, at: own.at, listed: false };
  return page ? { name: page, at: editedAt(page.updatedAt), listed: true } : undefined;
}

function changed(id: string, by: unknown) {
  noteChange(id, by);
  // The source it names is named anew with it (sourceNameShown).
  const source = listIndex.get(id)?.namingSource;
  if (source && pagesNamedBy.get(source) === id) sourceChanged(source, by);
}

/** A source's name changed: wherever it is named, with the linked pages named after it (madeNameShown), it is named anew. */
function sourceChanged(id: string, by: unknown) {
  noteChange(id, by);
  for (const linked of madeNamesOf.get(id) ?? []) noteChange(linked, by);
}

function noteChange(id: string, by: unknown) {
  version += 1;
  versions.set(id, version);
  log.push(id);
  if (log.length > LOGGED * 2) log = log.slice(-LOGGED);
  if (pending.size && pendingBy !== by) pendingBy = undefined;
  else pendingBy = by;
  pending.add(id);
  if (!flushQueued) {
    flushQueued = true;
    queueMicrotask(flushPageNames);
  }
}

/** Tells every place naming the pages whose names changed; done at once where a change must show in its own frame. */
export function flushPageNames() {
  flushQueued = false;
  if (!pending.size) return;
  const ids = pending, by = pendingBy;
  pending = new Set();
  pendingBy = null;
  for (const id of ids) for (const listener of [...listeners.get(id) ?? []]) listener();
  for (const listener of [...anyListeners]) listener(ids, by);
}

/**
 * The list's page took the place of what was known of it: a name noted
 * apart from it goes unless it is the newer by the page's last edit.
 */
function listChanged(id: string, was: Listed | undefined, now: Listed | undefined, first = false) {
  const own = noted.get(id);
  if (own && now) {
    const at = editedAt(now.updatedAt);
    if (own.at !== undefined && at !== undefined && own.at > at) return;
    noted.delete(id);
    if (!sameName(own.name, now)) changed(id, undefined);
    return;
  }
  // The first list names pages nothing named before.
  if (own || first) return;
  if (!was || !now || !sameName(was, now)) changed(id, undefined);
}

/**
 * The workspace's pages as its list is drawn now. A list made from the last
 * one by new records of a few pages has only those taken again
 * (listEditsOf), as a 44,000-page workspace's list changes at each title
 * saved.
 */
export function setListedPages(pages: readonly Listed[]) {
  if (pages === listed) return;
  const before = listed, edits = listEditsOf(before, pages);
  const take = (page: Listed) => {
    const was = listIndex.get(page.id);
    if (was === page) return;
    listIndex.set(page.id, page);
    // A title typed the list has is the page's own from here on (it shows nothing over it now).
    if (typed.get(page.id)?.title === (page.title ?? "")) {
      typed.delete(page.id);
      typedOver.delete(page.id);
    }
    namedAfter(page.id, was?.madeNameSource, page.madeNameSource);
    namesSource(page.id, was?.namingSource, page.namingSource);
    listChanged(page.id, was, page, !before);
  };
  if (before && edits) {
    for (const [, now] of edits.replaced) take(pages[now]);
    for (const page of edits.removed) {
      if (listIndex.get(page.id) !== page) continue;
      listIndex.delete(page.id);
      namedAfter(page.id, page.madeNameSource, undefined);
      namesSource(page.id, page.namingSource, undefined);
      listChanged(page.id, page, undefined);
    }
    for (const now of edits.added) take(pages[now]);
  } else {
    const ids = new Set<string>();
    for (const page of pages) {
      ids.add(page.id);
      take(page);
    }
    for (const [id, page] of listIndex) {
      if (ids.has(id)) continue;
      listIndex.delete(id);
      namedAfter(id, page.madeNameSource, undefined);
      namesSource(id, page.namingSource, undefined);
      listChanged(id, page, undefined);
    }
  }
  listed = pages;
}

/**
 * Notes what a page is named by apart from the list, from where (`from`):
 * this screen's own change stands over a name as old or older; a read only
 * over an older one, or as the first name known. `held` is the object it
 * was read from, which a place holding it holds as named then; `by` who
 * notes it, whose own notes it isn't told of. True when the name was taken.
 */
export function notePageName(id: string, given: HeldPageName, from: PageNameSource, held?: object, by?: unknown) {
  const at = editedAt(given.updatedAt);
  const was = newest(id);
  // A name given without its icon keeps the icon known.
  const name = given.iconType === undefined || given.iconType === null
    ? { ...given, icon: was?.name.icon, iconType: was?.name.iconType } : given;
  if (was && sameName(was.name, name)) {
    const own = noted.get(id);
    if (own && at !== undefined && (own.at === undefined || at > own.at)) own.at = at;
    if (held) notedAt.set(held, versions.get(id) ?? 0);
    return false;
  }
  if (was) {
    if (from === "local" && at !== undefined && was.at !== undefined && at < was.at) return false;
    if (from === "read" && (at === undefined || was.at === undefined || at <= was.at)) return false;
  }
  noted.set(id, { name: fieldsOf(name), at: at ?? was?.at });
  changed(id, by);
  if (held) notedAt.set(held, versions.get(id) ?? 0);
  return true;
}

/**
 * The name to show for a page a place holds, where one newer than the
 * place's is known — the name known since that very object was noted, else
 * one of the same last edit or later — and the title being typed for it
 * over that name; undefined where the place's own stands.
 */
export function newerPageName(held: HeldPageName): PageNameFields | undefined {
  const own = ownNewerName(held);
  const made = held.id ? madeNameShown(held.id, own ?? held) : undefined;
  if (made === undefined) return own;
  const { titleSpans: _spans, ...fields } = own ?? fieldsOf(held);
  return { ...fields, title: made };
}

/** Notes that the listed page `id` is named after the source `to`, no longer after `from` (madeNameSource). */
function namedAfter(id: string, from: string | undefined, to: string | undefined) {
  if (from === to) return;
  const was = from ? madeNamesOf.get(from) : undefined;
  if (from && was?.delete(id) && !was.size) madeNamesOf.delete(from);
  if (!to) return;
  let set = madeNamesOf.get(to);
  if (!set) madeNamesOf.set(to, set = new Set());
  set.add(id);
}

/** Notes that the listed page `id` is named by the source `to`, no longer by `from` (namingSource): where it is named, it is named anew. */
function namesSource(id: string, from: string | undefined, to: string | undefined) {
  if (from === to) return;
  if (from && pagesNamedBy.get(from) === id) {
    pagesNamedBy.delete(from);
    sourceChanged(from, undefined);
  }
  if (!to) return;
  pagesNamedBy.set(to, id);
  sourceChanged(to, undefined);
}

/**
 * The name a data source goes by where a place holds it named `held`: a
 * listed full-page database page's whose title it is (namingSource) as that
 * page is named here now — a name typed there before it is saved, or the
 * list's; else a name typed for it over `held` (typedSourceNames.ts);
 * undefined where the place's own stands.
 */
export function sourceNameShown(sourceId: string, held: string): string | undefined {
  const pageId = pagesNamedBy.get(sourceId), page = pageId ? listIndex.get(pageId) : undefined;
  const shown = page ? (ownNewerName(page) ?? page).title ?? "" : typedSourceName(sourceId, held);
  return shown === held ? undefined : shown;
}

// Marks where a made name's source's name goes, to read the words around it ("〈원본〉 보기").
const SOURCE_MARK = "\u0001";

/**
 * The name a listed linked database's own page goes by after the source it
 * is named after (madeNameSource) as that source is named here now
 * (sourceNameShown), while it goes by the name it was made with (named
 * `base` as the list has it: no name of its own typed or noted here) in the
 * words this screen reads ("〈원본〉 보기", linkedDatabaseName): undefined
 * where that is the name it has, or the server's stands — a source named as
 * the list has it, a made name in other words.
 */
function madeNameShown(id: string, base: HeldPageName): string | undefined {
  const page = listIndex.get(id), sourceId = page?.madeNameSource;
  const held = madeSourceName(page);
  if (!page || !sourceId || held === undefined || (base.title ?? "") !== page.madeName) return undefined;
  // An untitled source's name stands in for none.
  const shown = sourceNameShown(sourceId, held) ?? (held === inlineDatabasePlaceholderTitle() ? sourceNameShown(sourceId, "") : undefined);
  const now = shown === undefined ? undefined : linkedDatabaseName(undefined, shown);
  return now === page.madeName ? undefined : now;
}

/** The source's name a listed linked database's own page holds in the name it goes by, made with it ("〈원본〉 보기"); undefined where it goes by another. */
function madeSourceName(page: Listed | undefined): string | undefined {
  const made = page?.madeName;
  if (!page || made === undefined || (page.title ?? "") !== made) return undefined;
  const [before = "", after = ""] = linkedDatabaseName(undefined, SOURCE_MARK).split(SOURCE_MARK);
  if (made.length < before.length + after.length || !made.startsWith(before) || !made.endsWith(after)) return undefined;
  return made.slice(before.length, made.length - after.length);
}

/** The name newer than the place's own known of a page by itself (newerPageName), a linked page's made name aside. */
function ownNewerName(held: HeldPageName): PageNameFields | undefined {
  const id = held.id;
  if (!id) return undefined;
  const was = newest(id);
  let name: HeldPageName | undefined;
  if (was && was.name !== held && !sameName(was.name, held)) {
    const at = notedAt.get(held as object);
    const heldAt = editedAt(held.updatedAt);
    // Newer: named since that very object was noted; noted apart from the
    // list over the list's own page, which it stands over; else by the last edit.
    const newer = at !== undefined ? (versions.get(id) ?? 0) > at
      : !was.listed && listIndex.get(id) === held ? true
      : heldAt === undefined || was.at === undefined || was.at >= heldAt;
    if (newer) name = was.name;
  }
  const typing = typed.get(id), base = name ?? held;
  if (typing && typing.over === (base.title ?? "") && typing.title !== (base.title ?? "")) {
    // A name typed is plain words.
    return { title: typing.title, icon: base.icon ?? undefined, iconType: base.iconType ?? undefined };
  }
  return name ? fieldsOf(name) : undefined;
}

/** Whether any name of the page is known: the list's, or one noted apart from it. */
export function pageNameKnown(id: string) {
  return noted.has(id) || listIndex.has(id);
}

/** Whether the object was noted as a page's name (a place holding it holds a name the owner knew). */
export function notedPageName(held: object) {
  return notedAt.has(held);
}

/** The page's name as known — the list's, or one noted apart from it — where it is. */
export function knownPageName(id: string): (PageNameFields & { listed: boolean }) | undefined {
  const was = newest(id);
  return was ? { ...fieldsOf(was.name), listed: was.listed } : undefined;
}

/** How many times the page's name or its typed title changed: a place naming it draws again when this does. */
export function pageNameVersion(id: string) {
  return versions.get(id) ?? 0;
}

/** How many names changed in all. */
export function pageNamesVersion() {
  return version;
}

/** The pages whose names changed since `since` (pageNamesVersion), null where too many did to say. */
export function pageNameChangesSince(since: number): readonly string[] | null {
  if (since >= version) return [];
  return version - since > log.length ? null : log.slice(log.length - (version - since));
}

/** Hears the page's name, or the title typed for it, change. */
export function followPageName(id: string, listener: () => void): () => void {
  let set = listeners.get(id);
  if (!set) listeners.set(id, set = new Set());
  set.add(listener);
  return () => {
    set.delete(listener);
    if (!set.size) listeners.delete(id);
  };
}

/** Hears every change of names, the pages' IDs with who noted them where one did all. */
export function followPageNames(listener: (ids: ReadonlySet<string>, by: unknown) => void): () => void {
  anyListeners.add(listener);
  return () => { anyListeners.delete(listener); };
}

/** A title typed for a page whose name is now `over`; shown wherever the page is named. */
export function showTypedPageTitle(pageId: string, title: string, over: string) {
  const was = typed.get(pageId);
  let own = typedOver.get(pageId);
  if (own?.over !== over) typedOver.set(pageId, own = { over, words: typedWordsShown() });
  own.stay?.();
  if (title === over) {
    forgetOnceDrawn(pageId);
    if (!was) return;
    typed.delete(pageId);
  } else {
    own.words.note(title);
    if (was && was.title === title && was.over === over) return;
    typed.set(pageId, { title, over });
  }
  changed(pageId, undefined);
  flushPageNames();
}

/** A title the server refused, or one typed in its title's place that goes in there now: wherever the page is named it is named as it was again. */
export function dropTypedPageTitle(pageId: string) {
  if (!typed.delete(pageId)) return;
  forgetOnceDrawn(pageId);
  changed(pageId, undefined);
  flushPageNames();
}

/** No title is typed for the page now: once the next frame is drawn without them, those typed are names as any. */
function forgetOnceDrawn(pageId: string) {
  const own = typedOver.get(pageId);
  own?.stay?.();
  if (own) own.stay = afterNextPaint(() => { if (typedOver.get(pageId) === own) typedOver.delete(pageId); });
}

/**
 * Whether the title is one typed for the page over the name it has still:
 * the one being typed, or one typed past since, as a place drawn a step
 * behind the keys holds it — or behind the taking back of what was typed,
 * till the next frame is drawn.
 */
export function typedForPage(pageId: string, title: string): boolean {
  return typedOver.get(pageId)?.words.has(title) === true;
}

/** The title being typed for the page, whatever name it is typed over. */
export function typingPageTitle(pageId: string): string | undefined {
  return typed.get(pageId)?.title;
}

/** The title typed for the page over the name `over`, if one is being typed. */
export function typedPageTitle(pageId: string, over: string): string | undefined {
  const held = typed.get(pageId);
  return held && held.over === over ? held.title : undefined;
}
