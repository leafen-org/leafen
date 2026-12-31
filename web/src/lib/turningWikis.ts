import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { ContentGraph } from "@/contentGraph";
import type { Bootstrap, Page } from "@/types";
import type { WikiMutationOutcome } from "@/wikiApi";

/*
 * A page being turned into a wiki is drawn as the wiki from the press. The
 * server makes a wiki in steps — its database on the page, then the pages
 * under it, then the page itself — and the page's graph, read live, told the
 * first of them up to a second before the page list told the last: the page
 * stood as it was with a table of its own name under it, then turned (NAS
 * condition, 2026-12-29: the table at 0.4 s, the wiki at 1.4 s). So the one
 * who asked sees the wiki at once, laid over the page list until the list
 * itself has it (withTurningWikis), and any other screen turns once, as the
 * wiki's database reaches the page's graph (wikiByItsGraph).
 */

/** The database of a wiki the server hasn't made yet, whose pages and views no one can ask for. */
const TURNING_WIKI_SOURCE_ID = "wiki-source-turning";

type TurningWiki = { made: Promise<WikiMutationOutcome>; settled: boolean };
const turning = new Map<string, TurningWiki>();
// The pages turned here so far, whose records a change made meanwhile may have kept as shown.
const turnedHere = new Set<string>();
const listeners = new Set<() => void>();
let version = 0;

function changed() {
  version += 1;
  for (const listener of [...listeners]) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function letGo(pageId: string, held: TurningWiki | undefined) {
  if (!held || turning.get(pageId) !== held) return;
  turning.delete(pageId);
  changed();
}

/** Draws the page as the wiki `made` makes of it: until the list has that wiki, or as the page again if refused. */
export function showTurningWiki(pageId: string, made: Promise<WikiMutationOutcome>) {
  const held: TurningWiki = { made, settled: false };
  turning.set(pageId, held);
  turnedHere.add(pageId);
  made.then(() => { held.settled = true; }, () => letGo(pageId, held));
  changed();
}

/** What the wiki the page is being turned into will be, for what must follow it; none once the list has it. */
export function turningWikiMade(pageId: string): Promise<WikiMutationOutcome> | undefined {
  return turning.get(pageId)?.made;
}

/** The page is a page again: its wiki, just made, was undone. */
export function forgetTurningWiki(pageId: string) {
  letGo(pageId, turning.get(pageId));
}

/**
 * Takes a page list whose read begins now: a wiki made before it that the
 * list doesn't have was undone since, elsewhere. One it has is let go as the
 * list is drawn (useTurningWikis).
 */
export function turnedWikisRead(): (list: Bootstrap | null) => void {
  const settled = [...turning].filter(([, held]) => held.settled);
  return (list) => {
    if (!list) return;
    for (const [pageId, held] of settled) if (!list.pages.some((page) => page.id === pageId && listedWiki(page))) letGo(pageId, held);
  };
}

/** Whether the page is drawn as a wiki whose database the server hasn't told yet. */
export function wikiStillTurning(page: Pick<Page, "isWiki" | "wikiDataSourceId">) {
  return Boolean(page.isWiki) && page.wikiDataSourceId === TURNING_WIKI_SOURCE_ID;
}

function listedWiki(page: Page) {
  return Boolean(page.isWiki && page.wikiDataSourceId && page.wikiDataSourceId !== TURNING_WIKI_SOURCE_ID);
}

function withTurningWikis(list: Bootstrap): Bootstrap {
  if (!turnedHere.size) return list;
  let same = true;
  const pages = list.pages.map((page) => {
    if (!turnedHere.has(page.id) || listedWiki(page)) return page;
    if (turning.has(page.id)) {
      same = false;
      return { ...page, isWiki: true, wikiRootId: page.id, wikiDataSourceId: TURNING_WIKI_SOURCE_ID };
    }
    // Refused or undone, a record kept as the wiki it was drawn as is the page again.
    if (!wikiStillTurning(page)) return page;
    same = false;
    return { ...page, isWiki: false, wikiRootId: undefined, wikiDataSourceId: undefined };
  });
  return same ? list : { ...list, pages };
}

/** The page list with the pages being turned into wikis here as those wikis. */
export function useTurningWikis(list: Bootstrap): Bootstrap {
  const now = useSyncExternalStore(subscribe, () => version);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const shown = useMemo(() => withTurningWikis(list), [list, now]);
  // Once the list has the wiki it is the list's.
  useEffect(() => {
    if (!turning.size) return;
    for (const page of list.pages) if (listedWiki(page) && turning.get(page.id)?.settled) letGo(page.id, turning.get(page.id));
  }, [list, now]);
  return shown;
}

/**
 * The data source of a wiki's own database on its page, by its block: a wiki's is made with this ID (wiki_database.go).
 * The database an undone wiki left keeps the ID, and is an ordinary one where the trash gave it back: once the data
 * source is read, it says whether it is a wiki's.
 */
function wikiSourceMade(graph: ContentGraph): string | undefined {
  for (const { id, type, parentId, content } of graph.blocks) {
    if (type !== "inline_database" || parentId || !id.startsWith("wiki-block-") || content.linkedDatabaseSource === true) continue;
    const source = graph.dataSources.find((candidate) => candidate.id === content.dataSourceId);
    if (typeof content.dataSourceId === "string" && (!source || source.wikiDatabase)) return content.dataSourceId;
  }
  return undefined;
}

/**
 * The page as the wiki its own graph says it is, where its record doesn't
 * yet: the graph holds a wiki's database from the first step of the page's
 * turning, the record is the wiki's after the last.
 */
export function wikiByItsGraph<P extends Pick<Page, "id" | "kind" | "isWiki" | "wikiRootId" | "wikiDataSourceId">>(page: P, graph: ContentGraph): P {
  if (page.kind === "database" || (page.isWiki ? !wikiStillTurning(page) : Boolean(page.wikiRootId || page.wikiDataSourceId))) return page;
  const source = wikiSourceMade(graph);
  return source ? { ...page, isWiki: true, wikiRootId: page.id, wikiDataSourceId: source } : page;
}
