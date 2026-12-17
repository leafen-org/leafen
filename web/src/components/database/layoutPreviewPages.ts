import { useEffect, useMemo, useRef, useState } from "react";
import { afterNextPaint, inSlices } from "@/lib/afterPress";
import { lookupEntries, lookupSize } from "@/lib/keptLookup";
import { sortedInSlices } from "@/lib/sortedInSlices";
import type { Page } from "@/lib/types";

type Lookup = Readonly<Record<string, Page | undefined>>;

/**
 * The pages the page layout builder's "미리보기" offers, gone over only as
 * the builder puts them in order (usePreviewPagesInOrder): how many there
 * are at most, the pages, and one of them by its id. Kept for what they are
 * made from, so a draw of the view or page under the builder that reads
 * nothing new makes nothing again.
 */
export type PreviewPages = { size: number; pages(): Iterable<Page>; byId(id: string): Page | undefined };

const viewSources = new WeakMap<readonly unknown[], { from: Lookup; source: PreviewPages }>();
const rowSources = new WeakMap<Lookup, { row: Page; dataSourceId: string; source: PreviewPages }>();
const listSources = new WeakMap<readonly Page[], PreviewPages>();

/** A view's pages to preview: its rows' pages, in its rows' order. */
export function viewPreviewPages(rows: readonly { id: string }[], pagesById: Lookup): PreviewPages {
  const kept = viewSources.get(rows);
  if (kept?.from === pagesById) return kept.source;
  const source: PreviewPages = { size: rows.length, byId: (id) => pagesById[id],
    *pages() { for (const row of rows) { const page = pagesById[row.id]; if (page) yield page; } } };
  viewSources.set(rows, { from: pagesById, source });
  return source;
}

/** A row's page's pages to preview: itself first, then its database's other pages among those read. */
export function rowPreviewPages(row: Page, pagesById: Lookup, dataSourceId: string): PreviewPages {
  const kept = rowSources.get(pagesById);
  if (kept?.row === row && kept.dataSourceId === dataSourceId) return kept.source;
  const source: PreviewPages = { size: lookupSize(pagesById) + 1, byId: (id) => id === row.id ? row : pagesById[id],
    *pages() {
      yield row;
      for (const [, page] of lookupEntries(pagesById)) {
        if (page && page.kind === "page" && page.parentId === dataSourceId && page.id !== row.id && !page.archivedAt) yield page;
      }
    } };
  rowSources.set(pagesById, { row, dataSourceId, source });
  return source;
}

/** Pages already listed, as the pages to preview. */
export function listedPreviewPages(pages: readonly Page[]): PreviewPages {
  let source = listSources.get(pages);
  if (!source) listSources.set(pages, source = { size: pages.length, pages: () => pages, byId: (id) => pages.find((page) => page.id === id) });
  return source;
}

type Edited = { page: Page; index: number; edited: number };
const editedOf = (page: Page, index: number): Edited => ({ page, index, edited: page.updatedAt ? Date.parse(page.updatedAt) || 0 : 0 });
const latestFirst = (left: Edited, right: Edited) => right.edited - left.edited || left.index - right.index;

// Past this many pages the builder puts them in order in slices after the next paint (usePreviewPagesInOrder).
const ORDER_AT_ONCE = 10_000;
const NO_PAGES: readonly Page[] = [];

/**
 * The pages the builder's "미리보기" offers, by when they were last edited,
 * the latest first, the order given where those tie: its database's pages
 * alike whether it opened from a view or from one of them; a template
 * opening it first (`own`). Put in order again only as they change, not at
 * each draw of the view or page under the builder: a database's 100,000
 * pages listed and sorted there held a slower device's tab ~0.2 s at each
 * (CPU ×4). Past ORDER_AT_ONCE they are gone over and put in order in
 * slices after the next paint, the order last made shown meanwhile — the
 * first time, the page previewed first (`first`) alone.
 */
export function usePreviewPagesInOrder(source: PreviewPages | null, own: Page | undefined, first: string | null | undefined): readonly Page[] {
  const sliced = Boolean(source && source.size > ORDER_AT_ONCE);
  const atOnce = useMemo(() => source && !sliced ? [...source.pages()].map(editedOf).sort(latestFirst).map(({ page }) => page) : undefined,
    [sliced, source]);
  const [made, setMade] = useState<{ source: PreviewPages; pages: readonly Page[] }>();
  useEffect(() => {
    if (!source || !sliced) return undefined;
    const controller = new AbortController(), { signal } = controller;
    const cancel = afterNextPaint(() => void (async () => {
      const edited: Edited[] = [];
      if (!await inSlices(source.pages(), (page, index) => { edited.push(editedOf(page, index)); }, { signal })) return;
      const sorted = await sortedInSlices(edited, latestFirst, { signal });
      if (sorted && !signal.aborted) setMade({ source, pages: sorted.map(({ page }) => page) });
    })(), signal);
    return () => { controller.abort(); cancel(); };
  }, [sliced, source]);
  const shown = useRef<readonly Page[] | undefined>(undefined);
  const alone = first && source ? source.byId(first) : undefined;
  const ordered = !source ? NO_PAGES : atOnce ?? (made?.source === source ? made.pages : shown.current ?? (alone ? [alone] : NO_PAGES));
  shown.current = source ? ordered : undefined;
  return useMemo(() => own ? [own, ...ordered.filter(({ id }) => id !== own.id)] : ordered, [ordered, own]);
}
