import { useMemo } from "react";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { pageMapOf } from "@/lib/pageIndex";
import { useQuickSearchComing } from "@/lib/quickSearchWindow";
import type { Page, Session } from "../../types";
import type { DatabaseVisit, LibraryPage, PageVisit } from "../../workspaceMembershipWire.generated";
import { libraryRowPage } from "../library/libraryModel";
import { useLibraryPages, usePageVisitsRead } from "../library/useLibraryData";
import { searchLeadHits } from "./searchLead";
import { SEARCH_COUNT_LIMIT, visitSectionKey, type SearchHit, type SearchSection, type VisitSectionKey } from "./searchModel";

/** A page the reader visited, as a result: when, and whether it is one of the workspace's listed pages the search may show. */
export type SearchVisit = { hit: SearchHit; visitedAt: string; listed: boolean };

/**
 * The pages the reader visited, newest first, as the server keeps them for
 * that person (page_visits.go): a listed page the search may show, or a
 * database row's page by what the library read of it (useLibraryPages), the
 * pages read again each time the window opens — and the databases of their
 * pages' bodies they opened alone (database_visits.go), as their search
 * results are (databaseVisitHit), a row's read again with them. None in the trash or under a page in it
 * (outOfTrash), as the server's search finds none; a page archived itself stays (visitedPageHit).
 */
export function useSearchVisits({ session, workspaceId, open, listShown, pagesById, searchable, outOfTrash }: {
  session: Session;
  workspaceId: string;
  open: boolean;
  listShown: boolean;
  pagesById: Readonly<Record<string, Page>>;
  searchable: (page: Page) => boolean;
  outOfTrash: (page: Page) => boolean;
}): SearchVisit[] {
  // Read again as the search opens, and as the command search window comes up with it held open (quickSearchWindow.ts).
  const coming = useQuickSearchComing();
  const read = usePageVisitsRead(session, workspaceId, open ? `open ${coming}` : null);
  const visits = read.list;
  const unlistedVisitIds = listShown ? visits.map((visit) => visit.pageId).filter((id) => !pagesById[id]) : [];
  // Read again with the visits, as the window opens: a row's page edited since — its title or its body — shows
  // when it was, not when the window first read it.
  const unlistedVisits = useLibraryPages(session, workspaceId, unlistedVisitIds, read.readAt).pages;
  return useMemo(() => [...visits.flatMap((visit) =>
    visitedPageHit(visit, unlistedVisits.get(visit.pageId), workspaceId, { pagesById, searchable, outOfTrash })),
  ...(read.databases ?? []).flatMap((visit) => {
    const holder = pagesById[visit.database.pageId];
    return holder && searchable(holder) && outOfTrash(holder) ? [{ hit: databaseVisitHit(visit, holder), visitedAt: visit.visitedAt, listed: true }] : [];
  })].sort((left, right) => Date.parse(right.visitedAt) - Date.parse(left.visitedAt)),
  [outOfTrash, pagesById, read.databases, searchable, unlistedVisits, visits, workspaceId]);
}

/**
 * A page the reader visited as the visits list it, or none: a listed page the
 * search may show; a database row's page by what the library read of it
 * (`detail`), but one archived, as the search leaves out an archived page;
 * and a listed page archived itself, which the visits keep, its archive box
 * after its title (SearchResults), as the sidebar's recent pages keep it — so
 * the person finds the page they just archived before they type, while a
 * search's words leave it out (it is no listed visit, which the lead takes).
 * None in the trash or under a page in it.
 */
export function visitedPageHit(visit: PageVisit, detail: LibraryPage | undefined, workspaceId: string, { pagesById, searchable, outOfTrash }: {
  pagesById: Readonly<Record<string, Page>>;
  searchable: (page: Page) => boolean;
  outOfTrash: (page: Page) => boolean;
}): SearchVisit[] {
  const listed = pagesById[visit.pageId];
  const shown = listed && searchable(listed) ? listed : null;
  const archived = !shown && listed?.archivedAt ? listed : null;
  const page = shown ?? archived ?? (detail ? libraryRowPage(detail, workspaceId) : null);
  if (!page || !outOfTrash(page)) return [];
  if (!shown && !archived && rowVisitArchived(page, pagesById, searchable)) return [];
  // A full-page database of several sources comes with them, which the lead lists it by (searchLeadHits).
  const hit: SearchHit = { match: "title", page, preview: "", score: 0,
    ...(visit.database && shown ? { database: visit.database } : {}),
    ...(detail?.row && !shown && !archived ? { row: { rowId: page.id, containerPageId: detail.row.containerPageId, dataSourceId: detail.row.dataSourceId,
      ...(detail.row.template ? { template: true } : {}) } } : {}) };
  return [{ hit, visitedAt: visit.visitedAt, listed: Boolean(shown) }];
}

/**
 * Whether a visited row's page reads archived, which the search leaves out
 * as it leaves out an archived page (searchable): archived itself, or with
 * the page holding its database.
 */
export function rowVisitArchived(page: Page, pagesById: Readonly<Record<string, Page>>, searchable: (page: Page) => boolean) {
  const holder = pagesById[page.parentId ?? ""];
  return Boolean(page.archivedAt) || Boolean(holder && !searchable(holder));
}

/**
 * A database opened alone from its page's body (database_visits.go) as its
 * search result names it: its own row by its name, its first source's icon,
 * under its page, its sources' rows where it holds several
 * (workspaceSearchDatabaseOf) — one without a name of its own called by
 * theirs before a search.
 */
function databaseVisitHit(visit: DatabaseVisit, holder: Page): SearchHit {
  const sources = visit.database.named ? [] : visit.database.sources ?? [];
  // A linked view goes by its source's name, "〈원본〉 보기", while it has none of its own (database_visits.go).
  const linkedView = sources.length > 0 && sources.every(({ linked }) => linked);
  const page = {
    ...(sources.length > 1 || linkedView ? { sourceTitles: sources.map(({ title, linked }) => linked ? { title, linked: true as const } : title) } : {}),
    // An untitled view block — a dashboard, a link waiting for its source — "제목 없음", as the sidebar names it.
    ...(visit.viewBlock ? { viewBlock: true } : {}),
    id: visit.database.containerId, workspaceId: holder.workspaceId, teamspaceId: holder.teamspaceId ?? "", title: visit.title,
    content: "", revision: 0, cursor: 0, parentId: holder.id, position: 0, isLocked: false, inTrash: false,
    icon: visit.icon ?? "", iconType: visit.iconType || "none", cover: "", coverPosition: 50, kind: "database",
    createdAt: holder.createdAt, updatedAt: holder.updatedAt, createdBy: holder.createdBy, lastEditedBy: holder.lastEditedBy,
  } as Page;
  return { match: "title", page, preview: "", score: 0, database: visit.database };
}

/**
 * Before a search, the pages the reader visited, newest first, under
 * 오늘·어제·지난 7일·지난 30일·이전, one line each: not the page on screen — a database opened alone, not the
 * page holding it (SearchResults).
 */
export function searchVisitSections(visited: readonly SearchVisit[], currentPageId: string | undefined,
  label: (key: VisitSectionKey) => string): SearchSection[] | null {
  const now = new Date();
  const grouped = new Map<VisitSectionKey, SearchHit[]>();
  const onScreen = inlineDatabaseOpenedAlone() ?? currentPageId;
  for (const { hit, visitedAt } of visited) {
    if (hit.page.id === onScreen) continue;
    const key = visitSectionKey(visitedAt, now);
    grouped.set(key, [...(grouped.get(key) ?? []), hit]);
  }
  const order: VisitSectionKey[] = ["today", "yesterday", "week", "month", "older"];
  const sections = order.filter((key) => grouped.has(key)).map((key) => ({ label: label(key), hits: grouped.get(key)!, compact: true }));
  return sections.length ? sections : null;
}

/**
 * The visited pages that lead a search (searchLead.ts), the page on screen
 * among them:
 * listed ones the search may show — out of the trash and from under any page
 * in it, as every visit (useSearchVisits) — and, while nothing narrows the
 * search, database rows whose databases' pages are listed.
 */
export function useSearchLead(visited: readonly SearchVisit[], query: string, { on, pages, rows }: {
  /** Whether results are sorted by how well they answer, the lead's only order. */
  on: boolean;
  pages: readonly Page[];
  /** Whether rows not in the page list may lead: no filter or content choice narrows the search. */
  rows: boolean;
}) {
  const candidates = useMemo(() => {
    if (!on) return [];
    const byId = pageMapOf(pages);
    return visited.filter(({ hit, listed }) => listed || (rows && Boolean(hit.row) && byId.has(hit.row!.containerPageId)))
      .map(({ hit }) => hit);
  }, [on, pages, rows, visited]);
  return useMemo(() => (query ? searchLeadHits(candidates, query) : []), [candidates, query]);
}

/**
 * The results with the lead over them, each row leading shown there alone,
 * and no other row of a page or database that leads: every row found of a
 * leading row's block is left out of the results,
 * a database of several sources leading by any one row losing its other
 * sources' rows too, which the head still counts (searchResultsCount). A
 * database's rows past the lead's three are so left out with it.
 */
export function withSearchLead(lead: readonly SearchHit[], rows: readonly SearchHit[]): SearchHit[] {
  if (!lead.length) return rows as SearchHit[];
  const leading = new Set(lead.map((hit) => hit.page.id));
  return [...lead, ...rows.filter((hit) => !leading.has(hit.page.id))];
}

/**
 * How many results the head counts: what the server
 * finds asked without the leading rows' pages and databases, or the leading
 * rows when it finds nothing else. A database's source
 * rows stay counted, leading or left out with a leading row of it
 * (withSearchLead), as the server still finds a leading database's sources;
 * its own row is not, whichever row of it leads.
 */
export function searchResultsCount(lead: readonly SearchHit[], found: readonly SearchHit[]) {
  const leading = new Set(lead.map((hit) => hit.page.id));
  return found.filter((hit) => hit.source || !leading.has(hit.page.id)).length || lead.length;
}

/**
 * The head's count, once the results are all read or past 100:
 * "검색 결과(31개)" over its first rows and "검색 결과(100개 이상)"; until
 * then it reads "검색 결과".
 */
export function searchHeadCount(lead: readonly SearchHit[], found: readonly SearchHit[], searching: boolean, nextCursor: string | null) {
  const count = searchResultsCount(lead, found);
  const countedPast = count > SEARCH_COUNT_LIMIT || (count === SEARCH_COUNT_LIMIT && Boolean(nextCursor));
  return { count, countedPast, counted: !searching && (!nextCursor || countedPast) };
}
