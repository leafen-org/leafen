import { useMemo } from "react";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { pageMapOf } from "@/lib/pageIndex";
import { useQuickSearchComing } from "@/lib/quickSearchWindow";
import type { Page, Session } from "../../types";
import type { DatabaseVisit } from "../../workspaceMembershipWire.generated";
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
 * results are (databaseVisitHit). None in the trash or under a page in it
 * (outOfTrash), as the server's search finds none.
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
  const unlistedVisits = useLibraryPages(session, workspaceId, unlistedVisitIds).pages;
  return useMemo(() => [...visits.flatMap((visit) => {
    const detail = unlistedVisits.get(visit.pageId);
    const listed = pagesById[visit.pageId];
    const shown = listed && searchable(listed) ? listed : null;
    const page = shown ?? (detail ? libraryRowPage(detail, workspaceId) : null);
    if (!page || !outOfTrash(page)) return [];
    // A full-page database of several sources comes with them, which the lead lists it by (searchLeadHits).
    const hit: SearchHit = { match: "title", page, preview: "", score: 0,
      ...(visit.database && shown ? { database: visit.database } : {}),
      ...(detail?.row && !shown ? { row: { rowId: page.id, containerPageId: detail.row.containerPageId, dataSourceId: detail.row.dataSourceId,
        ...(detail.row.template ? { template: true } : {}) } } : {}) };
    return [{ hit, visitedAt: visit.visitedAt, listed: Boolean(shown) }];
  }), ...(read.databases ?? []).flatMap((visit) => {
    const holder = pagesById[visit.database.pageId];
    return holder && searchable(holder) && outOfTrash(holder) ? [{ hit: databaseVisitHit(visit, holder), visitedAt: visit.visitedAt, listed: true }] : [];
  })].sort((left, right) => Date.parse(right.visitedAt) - Date.parse(left.visitedAt)),
  [outOfTrash, pagesById, read.databases, searchable, unlistedVisits, visits, workspaceId]);
}

/**
 * A database opened alone from its page's body (database_visits.go) as its
 * search result names it: its own row by its name, its first source's icon,
 * under its page, its sources' rows where it holds several
 * (workspaceSearchDatabaseOf) — one without a name of its own called by
 * theirs before a search, as Notion's lists it ("qzxmsa 및 qzxmsb — … /
 * qzxw8 hold d", seen 2026-12-08).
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
 * 오늘·어제·지난 7일·지난 30일·이전, one line each, as Notion's (seen
 * 2026-10-07): not the page on screen — a database opened alone, not the
 * page holding it, as Notion marks it (SearchResults).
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
 * among them as in Notion's (seen 2026-11-24 in two tabs, "현재 페이지"):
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
 * and no other row of a page or database that leads: Notion's window keeps
 * out of its results every row its server finds of a leading row's block,
 * a database of several sources leading by any one row losing its other
 * sources' rows too, which its head still counts (searchResultsCount; seen
 * 2026-12-08 in Chrome, two tabs: "qzxlarn" leading by its own row and two of its
 * three sources lists no row for the third, "검색 결과(2개)"; "qzxlarn
 * qzxrolk" leading by "/ 🗄 qzxrolk" lists none of its other two, "(4개)"
 * with the page holding it). A database's rows past the lead's three are so
 * left out with it.
 */
export function withSearchLead(lead: readonly SearchHit[], rows: readonly SearchHit[]): SearchHit[] {
  if (!lead.length) return rows as SearchHit[];
  const leading = new Set(lead.map((hit) => hit.page.id));
  return [...lead, ...rows.filter((hit) => !leading.has(hit.page.id))];
}

/**
 * How many results the head counts, as Notion's head counts what its server
 * finds asked without the leading rows' pages and databases, or the leading
 * rows when it finds nothing else (seen 2026-11-24, 2026-12-07 and 2026-12-08
 * in two tabs: "검색 결과(2개)" over three leading rows and two more, "(3개)"
 * over the three a near miss leads and nothing else). A database's source
 * rows stay counted, leading or left out with a leading row of it
 * (withSearchLead), as its server still finds a leading database's sources;
 * its own row is not, whichever row of it leads (seen 2026-12-08 in two
 * tabs: "(2개)" over "qzxpond / 🗄 qzxhulk" alone, its server finding
 * "qzxjirp" too; "(3개)" over "qzxlarn / 🗄 qzxtave" alone). Notion's line
 * that sends "템플릿" to its template marketplace counts there too; Leafen
 * has no marketplace and no such line.
 */
export function searchResultsCount(lead: readonly SearchHit[], found: readonly SearchHit[]) {
  const leading = new Set(lead.map((hit) => hit.page.id));
  return found.filter((hit) => hit.source || !leading.has(hit.page.id)).length || lead.length;
}

/**
 * The head's count, once the results are all read or past 100, as Notion's
 * "검색 결과(31개)" over its first rows and "검색 결과(100개 이상)"; until
 * then it reads "검색 결과", as Notion's while it searches (seen 2026-11-14).
 */
export function searchHeadCount(lead: readonly SearchHit[], found: readonly SearchHit[], searching: boolean, nextCursor: string | null) {
  const count = searchResultsCount(lead, found);
  const countedPast = count > SEARCH_COUNT_LIMIT || (count === SEARCH_COUNT_LIMIT && Boolean(nextCursor));
  return { count, countedPast, counted: !searching && (!nextCursor || countedPast) };
}
