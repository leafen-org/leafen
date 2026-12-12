import { useEffect, useMemo, useRef, useState } from "react";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import type { ProductPages } from "@/components/product/productPagesContext";
import { afterNextPaint, inSlices } from "@/lib/afterPress";
import { lookupEntries, lookupSize } from "@/lib/keptLookup";
import { pageOpenPlacesHere } from "@/lib/pageOpensHere";
import { sortedInSlices } from "@/lib/sortedInSlices";
import type { Page } from "@/lib/types";

const NOT_OPENED: ReadonlyMap<string, number> = new Map();
// Above this many pages a list puts them in order in slices (useRelationPagesInOrder):
// 100,000 put in order at once held a slower device's tab some 0.2 s (CPU ×4), these a tenth of it.
const ORDER_AT_ONCE = 10_000;

/**
 * The pages the reader opened on this browser, each one's place, 0 first
 * (lib/pageOpensHere.ts), read each time a list of a related database's
 * pages opens: the lists put first what the device itself opened.
 */
export function useRelationPageVisits(open: boolean): ReadonlyMap<string, number> {
  // The session alone, not the page list: each relation cell takes this, and
  // a page's settings changing drew every one again (relationSession).
  const userId = useProductPagesSelect(relationSession)?.user.id;
  return useMemo(() => open && userId ? pageOpenPlacesHere(userId) : NOT_OPENED, [open, userId]);
}

/**
 * A relation filter's pages, the related database's, in the relation picker's
 * order (relationPagesInOrder), the reader's opened pages read once as it
 * shows while `wanted`: the filter value lists are the same search of
 * the database.
 */
export function useRelationRowsInOrder(rows: readonly Page[] | undefined, workspaceId: string | undefined, wanted = true): readonly Page[] {
  const visited = useRelationPageVisits(wanted && Boolean(workspaceId));
  return useMemo(() => wanted ? relationPagesInOrder(rows ?? [], visited) : [], [rows, visited, wanted]);
}

/**
 * The reader's session, as a relation cell reads it from the product pages:
 * one answer of them (useProductPagesSelect), so a page locked, its text made
 * small or renamed, which reads the page list anew, doesn't draw the page's
 * relation cells again.
 */
export function relationSession(pages: ProductPages | null) {
  return pages?.session;
}

/**
 * A related database's pages in the order the lists of them give, the
 * relation picker's and a relation grouping's "+ 신규 그룹" alike (both one
 * search of the database): the pages the reader opened on this browser
 * first (`visited`, useRelationPageVisits), the one opened in the most
 * minutes first and the latest among as many — a page opened whole or in a
 * peek alike — then the rest by when they were last edited, the latest
 * first (a relation's value set counts); the table's order where those tie.
 * The row choosing is no first of its own: in a database relating to itself
 * the picker in a table cell keeps that row in its place, and on the
 * row's page it is first only as the page just visited. Each page's place
 * is read once to sort them, not again at each comparison.
 */
export function relationPagesInOrder(pages: readonly Page[], visited: ReadonlyMap<string, number>): Page[] {
  return pages.map((page) => orderedBy(page, visited)).sort(inListOrder).map(({ page }) => page);
}

type Ordered = { page: Page; visit: number; edited: number };
const orderedBy = (page: Page, visited: ReadonlyMap<string, number>): Ordered => ({ page, visit: visited.get(page.id) ?? Number.MAX_SAFE_INTEGER,
  edited: page.updatedAt ? Date.parse(page.updatedAt) || 0 : 0 });
const inListOrder = (left: Ordered, right: Ordered) => left.visit - right.visit || right.edited - left.edited || left.page.position - right.page.position;

/**
 * The pages among `pagesById` that `keep` keeps, in that order
 * (relationPagesInOrder), gone over, sorted and listed in slices that give
 * the main thread back (lib/sortedInSlices.ts); null when `signal` aborted first.
 */
export async function relationPagesInOrderInSlices(pagesById: Readonly<Record<string, Page | undefined>>, keep: (page: Page) => boolean,
  visited: ReadonlyMap<string, number>, signal: AbortSignal): Promise<Page[] | null> {
  const kept: Ordered[] = [];
  if (!await inSlices(lookupEntries(pagesById), ([, page]) => { if (page && keep(page)) kept.push(orderedBy(page, visited)); }, { signal })) return null;
  const sorted = await sortedInSlices(kept, inListOrder, { signal });
  const pages = new Array<Page>(sorted?.length ?? 0);
  return sorted && await inSlices(sorted, ({ page }, index) => { pages[index] = page; }, { signal }) ? pages : null;
}

/**
 * The pages among `pagesById` that `keep` keeps, in the lists' order
 * (relationPagesInOrder), while `keep` is given (a list shows): at once for
 * a few, else after the next paint in slices (relationPagesInOrderInSlices),
 * the order last made for the same `keep` shown meanwhile, none (undefined)
 * before the first. Put in order where a list drew, a database's 100,000
 * pages held the tab some 0.2 s on a slower device (CPU ×4), and again each
 * time they changed.
 */
export function useRelationPagesInOrder(pagesById: Readonly<Record<string, Page | undefined>>, keep: ((page: Page) => boolean) | null,
  visited: ReadonlyMap<string, number>): readonly Page[] | undefined {
  const sliced = keep !== null && lookupSize(pagesById) > ORDER_AT_ONCE;
  const atOnce = useMemo(() => keep && !sliced
    ? relationPagesInOrder(Object.values(pagesById).filter((page): page is Page => page !== undefined && keep(page)), visited) : undefined,
  [keep, pagesById, sliced, visited]);
  const [made, setMade] = useState<{ keep: (page: Page) => boolean; pages: readonly Page[] }>();
  useEffect(() => {
    // Closed, the list lets its pages go.
    if (!keep) setMade(undefined);
    if (!sliced || !keep) return undefined;
    const controller = new AbortController();
    const cancel = afterNextPaint(() => {
      void relationPagesInOrderInSlices(pagesById, keep, visited, controller.signal).then((pages) => { if (pages) setMade({ keep, pages }); });
    }, controller.signal);
    return () => { controller.abort(); cancel(); };
  }, [keep, pagesById, sliced, visited]);
  const shown = useRef<{ keep: (page: Page) => boolean; pages: readonly Page[] }>(undefined);
  const pages = !keep ? undefined : !sliced ? atOnce : made?.keep === keep ? made.pages : shown.current?.keep === keep ? shown.current.pages : undefined;
  if (!keep || pages) shown.current = keep && pages ? { keep, pages } : undefined;
  return pages;
}

/** The first of the pages in that order (relationPagesInOrder), found in one pass with nothing sorted; null for none. */
export function relationFirstPage(pages: readonly Page[], visited: ReadonlyMap<string, number>): Page | null {
  let first: Page | null = null, visit = 0, edited = 0;
  for (const page of pages) {
    const pageVisit = visited.get(page.id) ?? Number.MAX_SAFE_INTEGER, pageEdited = page.updatedAt ? Date.parse(page.updatedAt) || 0 : 0;
    if (first && (pageVisit - visit || edited - pageEdited || page.position - first.position) >= 0) continue;
    first = page;
    visit = pageVisit;
    edited = pageEdited;
  }
  return first;
}

// Folded for a search: lower case, accents dropped ("uber" finds "über"),
// a Korean syllable kept whole.
function searchFolded(text: string) {
  return text.normalize("NFD").replace(/\p{M}/gu, "").normalize("NFC").toLowerCase();
}

// A name's words are its runs of letters and its runs of digits: "Bob-cat",
// "x_under", "file.txt" and "(paren)" break where those end, "CamelCase" is
// one word, "xr2y" is xr, 2 and y — a search's words too. Korean, and the
// scripts written without spaces between words, are found anywhere instead
// (relationSearchRank).
const WORD_BREAK = /[^\p{L}\p{N}]+|(?<=\p{L})(?=\p{N})|(?<=\p{N})(?=\p{L})/u;
const ANYWHERE = /[\p{Script=Hangul}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u;
const DIGITS = /^\p{N}+$/u;
let lastSearch: { query: string; rank: (name: string) => number } | undefined;

/**
 * How well a page's name answers a relation search, 0 for not at all, as
 * the one page search does wherever its pages are found — the relation
 * picker, a relation filter's value on the desktop and the phone. The
 * search's last word is still being typed: it is found where a word of the
 * name starts ("z" finds "Zac", "ac" nothing; "2024" finds "mail 2024", "024"
 * nothing; "y" finds "xr2y"); each word before it is typed whole and is found
 * only as a whole word of the name ("te r" finds r1, not n-ten). Any one of
 * them is enough. A word typed whole and found counts more than the last
 * word found, and a word of letters more than one of digits, which are
 * common to many names: "r2" puts r1 first, then n2 and xr2y; "2 n" n2, then
 * n1 and n-ten, then xr2y; "tmpl b" Tmpl B, Tmpl D, then Bob-cat. Names
 * answering as well keep the order they came in. A word with Korean in it is
 * found anywhere in the name, its spaces left out ("사이트" and "웹사이트카피"
 * find "웹사이트 카피", "북" finds "노트북", "이" alone too); Chinese, Japanese
 * and Thai are found anywhere too. A search of no letter or digit finds the
 * names holding it. The search's own reading is kept for the next name.
 */
export function relationSearchRank(name: string, query: string): number {
  if (lastSearch?.query !== query) {
    const search = searchFolded(query.trim()), words = search.split(WORD_BREAK).filter(Boolean);
    const last = words.length - 1;
    // What each word adds when found: typed whole, letters 8 and digits 2; the last, 4 and 1.
    const worth = words.map((word, at) => (at < last ? 2 : 1) * (DIGITS.test(word) ? 1 : 4));
    lastSearch = { query, rank: (title) => {
      const folded = searchFolded(title);
      if (!words.length) return search && folded.includes(search) ? 1 : 0;
      const own = folded.split(WORD_BREAK), joined = own.join("");
      return words.reduce((sum, word, at) => sum + ((ANYWHERE.test(word) ? joined.includes(word)
        : own.some((part) => at < last ? part === word : part.startsWith(word))) ? worth[at]! : 0), 0);
    } };
  }
  return lastSearch.rank(name);
}

/**
 * The pages a search finds (relationSearchRank), the best first, else in
 * the order they came; all of them, as they came, without a search.
 */
export function relationPagesFound<T>(pages: readonly T[], query: string, titleOf: (page: T) => string): readonly T[] {
  if (!query.trim()) return pages;
  return pages
    .map((page, index) => ({ page, index, rank: relationSearchRank(titleOf(page), query) }))
    .filter(({ rank }) => rank > 0)
    .sort((left, right) => right.rank - left.rank || left.index - right.index)
    .map(({ page }) => page);
}
