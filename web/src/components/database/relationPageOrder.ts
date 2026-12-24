import { useEffect, useMemo, useRef, useState } from "react";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import type { ProductPages } from "@/components/product/productPagesContext";
import { afterNextPaint, inSlices, yieldToPress } from "@/lib/afterPress";
import { lookupEntries, lookupSize } from "@/lib/keptLookup";
import { pageOpenPlacesHere } from "@/lib/pageOpensHere";
import { sortedInSlices } from "@/lib/sortedInSlices";
import { foldSearchText } from "@/lib/textMatch";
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

/** The workspace open, as its relation lists read it from the product pages (relationSession). */
export function relationWorkspace(pages: ProductPages | null) {
  return pages?.workspaceId;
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

// Folded for a search as search across the workspace folds it
// (foldSearchText): lower case, accents dropped ("uber" finds "über"),
// full-width letters as their letters ("line" finds "ＬＩＮＥ"), a Korean
// syllable kept whole.
const searchFolded = foldSearchText;

// A name's words are its runs of letters and its runs of digits: "Bob-cat",
// "x_under", "file.txt" and "(paren)" break where those end, "CamelCase" is
// one word, "xr2y" is xr, 2 and y — a search's words too. Korean, and the
// scripts written without spaces between words, are found anywhere instead
// (relationSearchRank).
const WORD_BREAK = /[^\p{L}\p{N}]+|(?<=\p{L})(?=\p{N})|(?<=\p{N})(?=\p{L})/u;
const ANYWHERE = /[\p{Script=Hangul}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u;
const DIGITS = /^\p{N}+$/u;
let lastSearch: { query: string; rank: (name: FoldedName) => number } | undefined;

// A name as a search reads it, folded and in its words, kept for the
// searches after it: a database's 100,000 names folded and broken up again at
// each letter typed held a slower device's tab some 0.4 s a letter (CPU ×4).
// Forgotten all at once past FOLDED_KEPT names.
type FoldedName = { folded: string; own: string[]; joined: string };
const foldedNames = new Map<string, FoldedName>();
const FOLDED_KEPT = 300_000;
function foldedName(name: string): FoldedName {
  const kept = foldedNames.get(name);
  if (kept) return kept;
  if (foldedNames.size >= FOLDED_KEPT) foldedNames.clear();
  const folded = searchFolded(name), own = folded.split(WORD_BREAK), made = { folded, own, joined: own.join("") };
  foldedNames.set(name, made);
  return made;
}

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
 * names holding it. The search's own reading is kept for the next name, and
 * each name's (foldedName).
 */
export function relationSearchRank(name: string, query: string): number {
  return searchRead(query)(foldedName(name));
}

// A search's own reading, kept for the next name (relationSearchRank).
function searchRead(query: string) {
  if (lastSearch?.query !== query) {
    const search = searchFolded(query.trim()), words = search.split(WORD_BREAK).filter(Boolean);
    const last = words.length - 1;
    // What each word adds when found: typed whole, letters 8 and digits 2; the last, 4 and 1.
    const worth = words.map((word, at) => (at < last ? 2 : 1) * (DIGITS.test(word) ? 1 : 4));
    const anywhere = words.map((word) => ANYWHERE.test(word));
    lastSearch = { query, rank: ({ folded, own, joined }) => {
      if (!words.length) return search && folded.includes(search) ? 1 : 0;
      let sum = 0;
      for (let at = 0; at < words.length; at += 1) {
        const word = words[at]!;
        if (anywhere[at] ? joined.includes(word) : own.some((part) => at < last ? part === word : part.startsWith(word))) sum += worth[at]!;
      }
      return sum;
    } };
  }
  return lastSearch.rank;
}

/**
 * The pages a search finds (relationSearchRank), the best first, else in
 * the order they came; all of them, as they came, without a search. They
 * are gathered by how well they answer, each as it comes, none sorted, and
 * a list's names are read and folded once for the letters typed after
 * (foldedNamesOf).
 */
export function relationPagesFound<T>(pages: readonly T[], query: string, titleOf: (page: T) => string): readonly T[] {
  if (!query.trim()) return pages;
  const rank = searchRead(query), names = foldedNamesOf(pages, titleOf), byRank = new Map<number, T[]>();
  for (let index = 0; index < pages.length; index += 1) {
    const found = rank(names[index]!);
    if (found <= 0) continue;
    const same = byRank.get(found);
    if (same) same.push(pages[index]!); else byRank.set(found, [pages[index]!]);
  }
  if (byRank.size < 2) return byRank.values().next().value ?? [];
  return [...byRank.keys()].sort((left, right) => right - left).flatMap((found) => byRank.get(found)!);
}

// A list's names, by its `titleOf`, kept with the list for the letters
// typed after: a database's 100,000 pages named and looked up again at each
// letter held a slower device's tab ~0.15 s a letter (CPU ×4). Made again
// for a list made again, or named by another `titleOf` (one that names a
// page otherwise is made again); read in slices ahead of a search
// (useRelationPagesFound), the rest at once where a search comes first.
type ListNames = { titleOf: unknown; names: FoldedName[]; read: number };
const listNames = new WeakMap<readonly unknown[], ListNames>();
function listNamesOf<T>(pages: readonly T[], titleOf: (page: T) => string): ListNames {
  let kept = listNames.get(pages);
  if (kept?.titleOf !== titleOf) listNames.set(pages, kept = { titleOf, names: new Array<FoldedName>(pages.length), read: 0 });
  return kept;
}
function foldedNamesOf<T>(pages: readonly T[], titleOf: (page: T) => string): readonly FoldedName[] {
  const kept = listNamesOf(pages, titleOf);
  for (; kept.read < pages.length; kept.read += 1) kept.names[kept.read] = foldedName(titleOf(pages[kept.read]!));
  return kept.names;
}
const namesRead = <T>(pages: readonly T[], titleOf: (page: T) => string) => listNamesOf(pages, titleOf).read >= pages.length;

// A list's names read in slices that give the main thread back; false when `signal` aborted first.
async function foldedNamesInSlices<T>(pages: readonly T[], titleOf: (page: T) => string, signal: AbortSignal): Promise<boolean> {
  const kept = listNamesOf(pages, titleOf);
  let sliceStart = performance.now();
  while (kept.read < pages.length) {
    if (signal.aborted) return false;
    kept.names[kept.read] = foldedName(titleOf(pages[kept.read]!));
    kept.read += 1;
    if (kept.read % 256 === 0 && performance.now() - sliceStart >= NAMES_SLICE_MS) {
      await yieldToPress();
      sliceStart = performance.now();
    }
  }
  return !signal.aborted;
}

// Past this many pages a list that shows reads its names in slices after the next paint (useRelationPagesFound).
const NAMED_AT_ONCE = 10_000;
const NAMES_SLICE_MS = 5;

/**
 * The pages a search finds (relationPagesFound) in a list while it shows
 * (`open`): a few at once; past NAMED_AT_ONCE their names are read in
 * slices after the next paint, so the first letter typed finds them read,
 * and a list read anew under the same search (a page linked from it, its
 * pages put in order again) is searched once its names are, what the search
 * found before shown meanwhile: 100,000 pages named again in the read's
 * draw held a slower device's tab ~0.3 s each time (CPU ×4). A letter typed
 * searches at once, reading what names are left.
 */
export function useRelationPagesFound<T>(pages: readonly T[], query: string, titleOf: (page: T) => string, open: boolean): readonly T[] {
  const many = open && pages.length > NAMED_AT_ONCE;
  const [named, setNamed] = useState(0);
  useEffect(() => {
    if (!many || namesRead(pages, titleOf)) return undefined;
    const controller = new AbortController();
    const cancel = afterNextPaint(() => {
      void foldedNamesInSlices(pages, titleOf, controller.signal).then((done) => { if (done) setNamed((count) => count + 1); });
    }, controller.signal);
    return () => { controller.abort(); cancel(); };
  }, [many, pages, titleOf]);
  const found = useRef<{ query: string; pages: readonly T[] } | null>(null);
  return useMemo(() => {
    const last = found.current;
    if (many && query.trim() && last?.query === query && !namesRead(pages, titleOf)) return last.pages;
    const shown = relationPagesFound(pages, query, titleOf);
    found.current = { query, pages: shown };
    return shown;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- searched again as a list's names are read (`named`)
  }, [many, named, pages, query, titleOf]);
}
