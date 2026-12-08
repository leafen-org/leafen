import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { pageHref } from "@/lib/navigation";
import { foldSearchText } from "@/lib/textMatch";
import type { WorkspaceSearchTier } from "../../workspaceSearchWire.generated";
import {
  readSearchKeywords,
  searchHitRows,
  searchKeywordsHeld,
  searchKeywordWord,
  searchTextQuery,
  titleAnswerScore,
  type SearchHit,
  type SearchKeywords,
} from "./searchModel";

/** Whether a text holds some of the keywords: a phrase whole, or a word as a title holds it. */
function someKeywordsHeld(keywords: SearchKeywords, text: string) {
  return keywords.phrases.some((phrase) => searchKeywordsHeld({ phrases: [phrase], words: [] }, text))
    || keywords.words.some((_, index) => searchKeywordsHeld(searchKeywordWord(keywords, index), text));
}

type Rows = { found: SearchHit[]; byPath: SearchHit[]; someTitle: SearchHit[]; somePath: SearchHit[] };

/**
 * A database of several sources' rows for the keywords: its own name's row
 * and its sources', those found by every keyword when any is — and then too,
 * listed after, those found by some, by their own names (someTitle) or by
 * the database's alone (somePath) — else those found by some; null when no
 * name of it holds any.
 */
function databaseRows(hit: SearchHit, keywords: SearchKeywords, query: string): (Rows & { every: boolean }) | null {
  const sources = hit.database?.sources ?? [];
  const ownName = hit.database?.named ? foldSearchText(hit.page.title.trim()) : "";
  const names = sources.map((source) => foldSearchText(source.title.trim()));
  const read = (holds: (text: string) => boolean, every: boolean): Rows => {
    const found: { row: SearchHit; score: number; at: number }[] = [];
    const byPath: SearchHit[] = [];
    const someTitle: { row: SearchHit; score: number; at: number }[] = [];
    const somePath: SearchHit[] = [];
    if (ownName && holds(ownName)) found.push({ row: hit, score: titleAnswerScore(ownName, query), at: -1 });
    else if (every && ownName && someKeywordsHeld(keywords, ownName)) someTitle.push({ row: hit, score: -1, at: -1 });
    sources.forEach((source, at) => {
      const name = names[at];
      if (!name || source.linked) return;
      // A name holding some of the keywords, the database's own name the rest, is found by both.
      if (holds(name) || (every && ownName && someKeywordsHeld(keywords, name) && holds(`${ownName} ${name}`))) {
        found.push({ row: { ...hit, source }, score: titleAnswerScore(name, query), at });
      } else if (every && ownName && holds(ownName)) byPath.push({ ...hit, source });
      else if (every && someKeywordsHeld(keywords, name)) someTitle.push({ row: { ...hit, source }, score: titleAnswerScore(name, query), at });
      else if (every && ownName && someKeywordsHeld(keywords, ownName)) somePath.push({ ...hit, source });
    });
    const ranked = (rows: { row: SearchHit; score: number; at: number }[]) =>
      rows.sort((left, right) => left.score - right.score || left.at - right.at).map(({ row }) => row);
    return { found: ranked(found), byPath, someTitle: ranked(someTitle), somePath };
  };
  const every = read((text) => searchKeywordsHeld(keywords, text), true);
  if (every.found.length || every.byPath.length) return { ...every, every: true };
  const some = read((text) => someKeywordsHeld(keywords, text), false);
  return some.found.length ? { ...some, every: false } : null;
}

/**
 * The rows the results show, a database of several sources found by keywords
 * listed as Notion's search lists it (seen 2026-11-18 in two tabs, four
 * searches: "Kvx", "Kvx 묶음", "다른 원본" and "Burst N"):
 *
 * - by its own name when it has one holding the keywords;
 * - by each source whose name holds them, or holds some and the database's
 *   own name the rest ("Kvx 묶음 / Kvx 하나" for "Kvx 묶음"); these rows
 *   stand where the database was found, the one whose name answers the
 *   words best first, the database's own before its sources' on a tie
 *   ("Kvx 묶음" before "Kvx 묶음 / Kvx 하나" for "Kvx");
 * - by a named source whose name holds none of them only when the database's
 *   own name holds them all, as a page under a page so named is found by its
 *   path: after the results found by their titles or bodies ("Kvx 묶음 /
 *   다른 원본" last for "Kvx"), first of those found by their paths;
 * - when one name of it holds them all, by its own name and by each named
 *   source holding only some of them too, as Notion's server finds them and
 *   its window lists them where no row of the database leads, each with the
 *   results of its tier (seen 2026-12-08 in Chrome, two tabs each: a copied
 *   database "qzxlarn" of "qzxrolk", "qzxbimp" and "qzxtave" for "qzxlarn
 *   qzxrolk": "qzxlarn / 🗄 qzxrolk", "qzxlarn 데이터베이스", the pages
 *   holding them, then "… / 🗄 qzxbimp" and "… / 🗄 qzxtave"; "qzxlorv
 *   qzxrask": "qzxlorv / 🗄 qzxrask", the page titled "qzxlorv note" and
 *   "qzxlorv 데이터베이스" in either order, the pages holding "qzxlorv" in
 *   their bodies, "… / 🗄 qzxbelm", then "qzxw8 kid" under "qzxlorv note"):
 *   its own row and a source whose own name holds some last of the results
 *   whose titles hold some, a source found by the database's own name alone
 *   first of those holding some by their paths — the tier each result was
 *   found in, as the server says it (workspaceSearchResultTier);
 * - never by a source without a name ("새 데이터 소스"), as Notion finds no
 *   untitled page by the name it shows, nor by a source of a database
 *   without a name of its own that its name doesn't find ("남 원본" for
 *   "Kvx", under "Kvx 둘, 새 데이터 소스, 남 원본"), nor by one it shows from
 *   another database (searchHitRows).
 *
 * A database found by some of the keywords lists the names holding some. One
 * none of whose names holds any (found by its sources' mentions) lists its
 * named sources as before; any other result is one row (searchHitRows), as
 * is every result while browsing without keywords. A result found here
 * alone, which the server hasn't placed in a tier, is placed by its title:
 * one not holding the keywords was found by its path.
 */
export function searchResultRows(hits: readonly SearchHit[], query: string): SearchHit[] {
  const keywords = readSearchKeywords(query);
  if (!keywords.phrases.length && !keywords.words.length) return hits.flatMap(searchHitRows);
  const folded = foldSearchText(searchTextQuery(query));
  const rows: SearchHit[] = [];
  // Rows of a database found by every keyword that its result doesn't stand
  // for, each kept for the first result of a later tier: those found by its
  // own name alone (by path), those holding some by their own names (some
  // title, last of that tier), and those holding some by its own name alone
  // (some path, first of that tier).
  const waiting: Record<"byPath" | "someTitle" | "somePath", SearchHit[]> = { byPath: [], someTitle: [], somePath: [] };
  const place = (stage: number) => {
    for (const [kind, from] of [["byPath", PATH], ["someTitle", SOME], ["somePath", SOME_PATH]] as const) {
      if (stage >= from) rows.push(...waiting[kind].splice(0));
    }
  };
  for (const hit of hits) {
    if ((hit.database?.sources?.length ?? 0) < 2) {
      place(hit.tier ? TIER_STAGE[hit.tier] : hit.match === "title" && !searchKeywordsHeld(keywords, foldSearchText(hit.page.title.trim())) ? PATH : EVERY);
      rows.push(hit);
      continue;
    }
    const found = databaseRows(hit, keywords, folded);
    place(hit.tier ? TIER_STAGE[hit.tier] : found && !found.every ? SOME : EVERY);
    if (!found) {
      const named = searchHitRows(hit).filter((row) => !row.source || row.source.title.trim());
      rows.push(...(named.length ? named : searchHitRows(hit)));
      continue;
    }
    rows.push(...found.found);
    waiting.byPath.push(...found.byPath);
    waiting.someTitle.push(...found.someTitle);
    waiting.somePath.push(...found.somePath);
  }
  place(SOME_PATH);
  return rows;
}

// Where a result stands among the server's tiers (workspaceSearchResultTier):
// those holding every keyword by their own words, then by their paths, then
// those holding some by their titles, their bodies and their paths.
const EVERY = 0, PATH = 1, SOME_TITLE = 2, SOME = 3, SOME_PATH = 4;
const TIER_STAGE: Record<WorkspaceSearchTier, number> = { path: PATH, someTitle: SOME_TITLE, some: SOME, somePath: SOME_PATH };

/**
 * Where a database's result row opens: one held in a page's body alone, as
 * its own page, at its source's view for one of its sources' rows; a
 * full-page one's source row its page at that source's view, as Notion's
 * (seen 2026-12-08: Enter on "qzxalpha 및 qzxbeta / 🗄 qzxbeta" opened the
 * database at qzxbeta's tab); none for any other row, a full-page database's
 * own name's among them, which opens as a page does.
 */
export function searchDatabaseHref(hit: SearchHit): string | null {
  const database = hit.database;
  if (!database) return null;
  if (database.pageId !== hit.page.id) return inlineDatabaseFullPageHref(database.pageId, database.containerId, hit.source?.viewId);
  return hit.source ? pageHref(hit.page.id, new URLSearchParams(hit.source.viewId ? { v: hit.source.viewId } : {})) : null;
}
