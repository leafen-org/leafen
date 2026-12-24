// The pages of a search's results under them: "‹ 1 2 3 4 5 ›", twenty to a
// page, the one shown filled; a long run of pages keeps the first, the last and
// those around the one shown, "…" between.
import "./found.css";
import * as I from "../icons";
import type { Words } from "../words";

/** How many results a page holds. */
export const PAGE = 20;

/** The pages a search's total fills, to the most it reads. */
export const pagesOf = (total: number, most: number) => Math.min(Math.max(1, Math.ceil(total / PAGE)), most);

// The page numbers shown, null where some are left out.
function shownPages(page: number, pages: number): (number | null)[] {
  if (pages <= 7) return Array.from({ length: pages }, (_, at) => at + 1);
  const near = [1, page - 1, page, page + 1, pages].filter((one) => one >= 1 && one <= pages);
  const wanted = [...new Set(page <= 3 ? [1, 2, 3, 4, 5, pages] : page >= pages - 2 ? [1, pages - 4, pages - 3, pages - 2, pages - 1, pages] : near)].sort((a, b) => a - b);
  return wanted.flatMap((one, at) => (at > 0 && one - wanted[at - 1]! > 1 ? [null, one] : [one]));
}

export function Pager({ t, page, pages, onPage }: { t: Words; page: number; pages: number; onPage: (page: number) => void }) {
  if (pages < 2) return null;
  return (
    <nav className="m-search-pager">
      <button type="button" className="m-search-turn" aria-label={t("searchPrevPage")} title={t("searchPrevPage")} disabled={page <= 1} onClick={() => onPage(page - 1)}>
        <I.CaretLeft size={14} />
      </button>
      {shownPages(page, pages).map((one, at) =>
        one === null ? (
          <span key={`gap-${at}`} className="m-search-gap" aria-hidden="true">…</span>
        ) : (
          <button key={one} type="button" aria-label={String(one)} aria-current={one === page ? "page" : false} onClick={() => one !== page && onPage(one)}>
            {one}
          </button>
        ),
      )}
      <button type="button" className="m-search-turn" aria-label={t("searchNextPage")} title={t("searchNextPage")} disabled={page >= pages} onClick={() => onPage(page + 1)}>
        <I.CaretRight size={14} />
      </button>
    </nav>
  );
}
