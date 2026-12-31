import { useCallback, useLayoutEffect, useMemo, useReducer, useRef, useSyncExternalStore } from "react";
import type { Page } from "@/types";
import type { Page as ModelPage } from "./modelTypes/page";
import type { TextSpan } from "@/lib/types";
import { keepingMade } from "./keepingMade";
import { databaseDisplayTitle, listedPageDisplayTitle, pageDisplayTitle } from "./pageTitle";
import {
  flushPageNames, followPageName, followPageNames, newerPageName, notePageName, pageNameChangesSince, pageNameVersion,
  pageNamesVersion, sameName, setListedPages, sourceNameShown, typedForPage, typedPageTitle,
  type HeldPageName, type PageNameFields,
} from "./pageNameRecords";
import { dropTypedName, setListedDatabases, showTypedDatabaseName, showTypedSourceName, typedNameSaved, typedNamesListed } from "./typedSourceNames";

/*
 * How a place names a page: by the owner of pages' names (pageNameRecords.ts),
 * never by what it holds of the page alone — a page held as it was read names
 * it as it was then. A place drawn names its pages through a hook, which draws
 * it again when one is renamed or given a new icon (useNamedPage, usePageName,
 * usePageNames); what is worked out once, at a press or for a copy, through
 * pageNamesNow. scripts/check-page-names.mjs keeps every place to these.
 */

export { dropTypedPageTitle, knownPageName, showTypedPageTitle, typedPageTitle, typingPageTitle, followPageName, type HeldPageName } from "./pageNameRecords";
export { dropTypedName } from "./typedSourceNames";
// What an untitled page of a kind is called, with no page to name.
export { untitledPageDisplayTitle } from "./pageTitle";

/** A page as its name is worked out: what pageDisplayTitle reads. */
type NamedPage = NonNullable<Parameters<typeof pageDisplayTitle>[0]>;

// The copy named anew given for each object held, while the name it was given stands.
const namedCopies = new WeakMap<object, { name: PageNameFields; copy: object }>();

/**
 * The page as a place holds it, with the newest name and icon known of it:
 * the same object where the place's own stands, else a copy (the same one
 * while that name stands).
 */
function namedNow<T extends HeldPageName>(held: T): T {
  const name = newerPageName(held);
  if (!name) return held;
  const kept = namedCopies.get(held);
  if (kept && (kept.name === name || sameName(kept.name, name))) return kept.copy as T;
  const copy = {
    ...held,
    title: name.title,
    titleSpans: name.titleSpans as TextSpan[] | undefined,
    ...(name.iconType !== undefined ? { icon: name.icon ?? "", iconType: name.iconType } : {}),
  } as T;
  namedCopies.set(held, { name, copy });
  return copy;
}

/** Names pages: each read through it is named as the owner knows it now. */
export type PageNameReader = {
  /** The page with its newest name and icon. */
  named<T extends HeldPageName>(page: T): T;
  /** The page's name as every place shows it (pageDisplayTitle), "" for none. */
  title(page: NamedPage | null | undefined): string;
  /** A page named where the reader's page list may not hold it (listedPageDisplayTitle). */
  listed(...args: Parameters<typeof listedPageDisplayTitle>): string;
  /** A database by its page, a linked one by what it links (databaseDisplayTitle). */
  database(page: Parameters<typeof databaseDisplayTitle>[0]): string;
};

function readerOf(read: (id: string) => void): PageNameReader {
  const named = <T extends HeldPageName>(page: T): T => {
    if (page.id) read(page.id);
    return namedNow(page);
  };
  return {
    named,
    title: (page) => (page ? pageDisplayTitle(named(page)) : ""),
    listed: (page, ...rest) => listedPageDisplayTitle(page ? named(page) : page, ...rest),
    database: (page) => databaseDisplayTitle(page ? named(page as HeldPageName & NamedPage) : page),
  };
}

/**
 * Names as they are now, for what isn't drawn again as a name changes: a
 * press's notice, a copy, a file, an order or a search worked out at once.
 */
export const pageNamesNow: PageNameReader = readerOf(() => undefined);

/** The page with its newest name and icon, drawn again as they change. */
export function useNamedPage<T extends HeldPageName>(held: T): T;
export function useNamedPage<T extends HeldPageName>(held: T | null | undefined): T | null | undefined;
export function useNamedPage<T extends HeldPageName>(held: T | null | undefined): T | null | undefined {
  const id = held?.id;
  const follow = useCallback((listener: () => void) => (id ? followPageName(id, listener) : () => undefined), [id]);
  useSyncExternalStore(follow, () => (id ? pageNameVersion(id) : 0), () => 0);
  return held ? namedNow(held) : held;
}

/**
 * The title being typed for the page over its name `over` — in its title, a
 * row's table cell or head, a sidebar rename — drawn again at each key, a
 * syllable still composing too; undefined while none is.
 */
export function useTypedPageTitle(id: string | null | undefined, over: string): string | undefined {
  const follow = useCallback((listener: () => void) => (id ? followPageName(id, listener) : () => undefined), [id]);
  return useSyncExternalStore(follow, () => (id ? typedPageTitle(id, over) : undefined), () => undefined);
}

/**
 * A data source's name where a place holds it — a view's "↗ 〈원본〉" — as
 * the screen names it now: a full-page database page's whose title it is, a
 * name typed there or in an inline database's name at each key
 * (sourceNameShown); else as held. Drawn again as it changes, the place alone.
 */
export function useSourceName(source: { id: string; title: string }): string {
  useSourceNamesFollowed([source.id]);
  return sourceNameNow(source);
}

/**
 * A data source as the screen names it now (useSourceName): a name typed for
 * it in another copy of it in this tab — an inline database's name on its
 * page and in its peek — shows here at each key (a letter typed in a side
 * peek's database name is in the page's same name at once), plain until its
 * own copy holds it with its formatting.
 */
export function useNamedSource<T extends { id: string; title: string; titleSpans?: unknown }>(source: T): T {
  const title = useSourceName(source);
  return title === source.title ? source : { ...source, title, titleSpans: undefined } as T;
}

/** A data source's name as the screen names it now (sourceNameShown), else as held: at a press, or where useSourceNamesFollowed draws it. */
export function sourceNameNow(source: { id: string; title: string }): string {
  return sourceNameShown(source.id, source.title) ?? source.title;
}

/** Draws the place again as a source whose name it reads (sourceNameNow) is renamed or typed. */
export function useSourceNamesFollowed(ids: readonly string[]) {
  const key = [...new Set(ids)].join(" ");
  const follow = useCallback((listener: () => void) => {
    const stops = key ? key.split(" ").map((id) => followPageName(id, listener)) : [];
    return () => { for (const stop of stops) stop(); };
  }, [key]);
  useSyncExternalStore(follow, () => (key ? key.split(" ").reduce((sum, id) => sum + pageNameVersion(id), 0) : 0), () => 0);
}

/**
 * A source's name typed — a graph's own change of it, which `save` writes —
 * named so at once wherever the screen names the source (showTypedSourceName),
 * the sidebar rows of the `databases` it alone names too, until the list has
 * it once saved, and as held again if the server refuses it. A `save` that
 * answers nothing (the rename box writing its words itself) counts as saved.
 */
export function typeSourceName(source: { id: string; title: string }, title: string, save: () => void | Promise<boolean>, databases: readonly string[] = []) {
  if (keepingMade()) return save();
  showTypedSourceName(source.id, title, source.title, databases);
  return savedTyped(source.id, title, save);
}

/**
 * A database's name of its own typed — one of several sources', its block's
 * (pageTitleSpans), which `save` writes — named so at once in its sidebar
 * rows (showTypedDatabaseName), as its page's window and path name it from
 * its block, until the list has it once saved; as held again if refused.
 */
export function typeDatabaseName(block: { id: string; content: Record<string, unknown> }, spans: readonly { text: string }[] | undefined, save: () => void | Promise<boolean>) {
  if (keepingMade()) return save();
  const spelled = (given: unknown) => (Array.isArray(given) ? given as { text?: unknown }[] : []).map(({ text }) => (typeof text === "string" ? text : "")).join("");
  const title = spelled(spans);
  showTypedDatabaseName(block.id, title, spelled(block.content.pageTitleSpans));
  return savedTyped(block.id, title, save);
}

/** The name typed for `id` saved: it goes once the list has it, at once if refused. */
function savedTyped(id: string, title: string, save: () => void | Promise<boolean>) {
  const saved = save();
  const drop = () => dropTypedName(id);
  if (saved instanceof Promise) void saved.then((written) => (written ? typedNameSaved(id, title) : drop()), drop);
  else typedNameSaved(id, title);
  return saved;
}

/** The page's name as every place shows it (pageDisplayTitle), drawn again as it changes; "" for none. */
export function usePageName(held: NamedPage | null | undefined): string {
  const named = useNamedPage(held as (NamedPage & HeldPageName) | null | undefined);
  return named ? pageDisplayTitle(named) : "";
}

/**
 * Names the pages a place lists: each page named through it is followed, and
 * the place drawn again — with a new reader, which what it worked out of the
 * names depends on — when one is renamed or given a new icon.
 */
export function usePageNames(): PageNameReader {
  const [drawn, redraw] = useReducer((count: number) => count + 1, 0);
  const own = useRef<{ read: Set<string>; at: number } | null>(null);
  const state = (own.current ??= { read: new Set(), at: 0 });
  state.at = pageNamesVersion();
  // eslint-disable-next-line react-hooks/exhaustive-deps -- a new reader for each name change heard
  const reader = useMemo(() => readerOf((id) => state.read.add(id)), [drawn, state]);
  // A name it read changed between the drawing and now.
  useLayoutEffect(() => {
    const missed = pageNameChangesSince(state.at);
    if (missed === null ? state.read.size > 0 : missed.some((id) => state.read.has(id))) redraw();
  });
  // One listener for all it named, however many: a search names every page of a workspace.
  useLayoutEffect(() => followPageNames((ids) => {
    // The fewer of the two looked through: a whole list read names every page.
    const [few, many] = ids.size <= state.read.size ? [ids, state.read] : [state.read, ids];
    for (const id of few) if (many.has(id)) return redraw();
  }), [state]);
  return reader;
}

/**
 * The names of the pages a title or text mentions, followed: the place
 * drawing them is drawn again as one is renamed or typed (the mention reads
 * the name, peopleDirectory.ts withCurrentMentionName).
 */
export function useMentionedPageNames(spans: readonly { mention?: string; pageId?: string }[] | null | undefined) {
  const ids = useMemo(() => [...new Set((spans ?? []).flatMap((span) => span.mention === "page" && span.pageId ? [span.pageId] : []))].join(" "), [spans]);
  const follow = useCallback((listener: () => void) => {
    const stops = ids ? ids.split(" ").map((id) => followPageName(id, listener)) : [];
    return () => { for (const stop of stops) stop(); };
  }, [ids]);
  return useSyncExternalStore(follow, () => (ids ? ids.split(" ").reduce((sum, id) => sum + pageNameVersion(id), 0) : 0), () => 0);
}

/**
 * Names the workspace's pages as its list draws them: noted as it draws,
 * before what it draws reads them, and the places naming them told once it
 * is drawn. A list made from the last one by new records of a few pages has
 * only those noted again (listEditsOf), as a 44,000-page workspace's list
 * changes at each title saved. A source's name typed and saved goes once
 * the list drawn has it, its inline databases' names too (typedSourceNames.ts):
 * after the sidebar's rows are handed the list, as they are drawn before this.
 */
export function useListedPageNames(pages: readonly Page[], databases?: readonly { containerId: string; title: string }[]) {
  useMemo(() => setListedPages(pages), [pages]);
  useMemo(() => setListedDatabases(databases), [databases]);
  useLayoutEffect(() => {
    typedNamesListed();
    flushPageNames();
  }, [pages, databases]);
}

/**
 * Names a page as the place that writes its name holds it — a row's page,
 * its title and icon written in its head — so every other place naming it
 * follows at once: the name it opened with only as a read (older names don't
 * stand over newer), each change after as this screen's own.
 */
export function useOwnPageName(id: string | null | undefined, name: HeldPageName | null) {
  const opened = useRef<string | null>(null);
  const title = name?.title ?? "", spans = name?.titleSpans, icon = name?.icon, iconType = name?.iconType, updatedAt = name?.updatedAt;
  const spansKey = spans?.length ? JSON.stringify(spans) : "";
  useLayoutEffect(() => {
    // A name held only as a title is typed for the page (drawn over its name
    // wherever it is named) is not its own, held a step behind the keys or
    // their taking back either: noted, it would stand over the name typed
    // over, and the typing go on unseen. On a slow screen a new row kept
    // "바로친" for its name as the letters after it came, and what was typed
    // went in after it: "바로친바로친글".
    if (!id || !name || typedForPage(id, title)) return;
    const first = opened.current !== id;
    opened.current = id;
    // A change after it is this screen's own, newer than any read: its page's last edit as opened says nothing of it.
    notePageName(id, { title, titleSpans: spans, icon, iconType, updatedAt: first ? updatedAt : undefined }, first ? "read" : "local");
    flushPageNames();
  // The spans by their words: a new list at each drawing.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id, title, spansKey, icon, iconType, updatedAt, Boolean(name)]);
}

/** A page's icon as its places draw it (PageIconGlyph), with its ID: the icon follows the page's wherever it changes. */
export function pageIconSource(page: Pick<ModelPage, "id" | "icon" | "iconType" | "workspaceId" | "kind" | "notionIcon" | "hasContent">) {
  return {
    id: page.id,
    icon: page.icon ?? "",
    iconType: page.iconType,
    workspaceId: page.workspaceId,
    kind: page.kind,
    notionIcon: page.notionIcon,
    hasContent: page.hasContent,
  };
}
