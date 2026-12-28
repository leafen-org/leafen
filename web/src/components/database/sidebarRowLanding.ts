/**
 * Where a page dragged from the sidebar over a database's view would go:
 * beside a table's or a list's row by its top and foot edges and into that
 * row's page over its middle; on a board, into the card's page over its
 * middle, before or after it by its top or foot; into a gallery card's page
 * anywhere on the card, and beside a card from the room around cards; under
 * the head of a table with rows, first; over "새 페이지" and under a view's last
 * row, last; into a group with nothing in it, its board column or its list or
 * gallery section, with its value. Over an empty table body, last; over an
 * empty table's head, the database's own place in the page takes it (null
 * here). A line shows where it goes; into a page or an empty group, that is
 * tinted. Seen only once: an empty list or gallery section, and an empty
 * filtered table's body and head.
 */
export type RowLanding = {
  /** The row it goes beside or into; none: last (of its group). */
  rowId?: string;
  side?: "before" | "after";
  into?: boolean;
  groupKey?: string;
  line: { rect: DOMRect; mode: "before" | "after" | "left" | "right" | "inside" };
};

// The edges of a row that land beside it rather than in it.
const EDGE = 6;

const ROWS = "[data-table-row-id], [data-list-row-id], [data-row-card][data-row-id]";
const rowIdOf = (row: HTMLElement) => row.dataset.tableRowId ?? row.dataset.listRowId ?? row.dataset.rowId!;
const within = (rect: DOMRect, x: number, y: number) => x >= rect.left && x < rect.right && y >= rect.top && y < rect.bottom;

const GROUP_HEADS = "[data-table-group-key], [data-list-group-key]";
const headKey = (head: HTMLElement | undefined) => head?.dataset.tableGroupKey ?? head?.dataset.listGroupKey;

/** The group a row stands in: a board's column, a gallery's section, or the nearest group head before it. */
function groupOf(body: HTMLElement, element: HTMLElement): string | undefined {
  const holder = element.closest<HTMLElement>("[data-card-group], [data-gallery-group-key]");
  if (holder) return holder.dataset.cardGroup ?? holder.dataset.galleryGroupKey;
  return headKey([...body.querySelectorAll<HTMLElement>(GROUP_HEADS)]
    .filter((head) => head.compareDocumentPosition(element) & Node.DOCUMENT_POSITION_FOLLOWING).at(-1));
}

export function sidebarRowLanding(body: HTMLElement, viewType: string, x: number, y: number): RowLanding | null {
  if (!["table", "list", "board", "gallery"].includes(viewType)) return null;
  const at = (row: HTMLElement, mode: RowLanding["line"]["mode"], landing: Omit<RowLanding, "line" | "rowId" | "groupKey">) =>
    ({ ...landing, rowId: rowIdOf(row), groupKey: groupOf(body, row), line: { rect: row.getBoundingClientRect(), mode } });
  // The group under the pointer: a board's column (the cell lowest down it, sub-grouped), a gallery's section,
  // or the rows under the group head above it.
  const area = [...body.querySelectorAll<HTMLElement>(viewType === "board" ? "[data-card-group]:not([data-board-part='head'], [data-board-part='folded'])" : "[data-gallery-group-key]")]
    .filter((candidate) => {
      const box = candidate.getBoundingClientRect();
      return viewType === "board" ? x >= box.left && x < box.right && y >= box.top : y >= box.top && y < box.bottom;
    }).at(-1);
  if (viewType === "board" && !area) return null;
  const head = area ? undefined : [...body.querySelectorAll<HTMLElement>(GROUP_HEADS)].filter((one) => one.getBoundingClientRect().top <= y).at(-1);
  const groupKey = area?.dataset.cardGroup ?? area?.dataset.galleryGroupKey ?? headKey(head);
  const rows = [...(area ?? body).querySelectorAll<HTMLElement>(ROWS)].filter((row) => !head || groupOf(body, row) === groupKey);
  const over = rows.find((row) => within(row.getBoundingClientRect(), x, y));
  if (over) {
    const box = over.getBoundingClientRect();
    if (viewType === "gallery") return at(over, "inside", { into: true });
    if (y < box.top + EDGE) return at(over, "before", { side: "before" });
    if (y >= box.bottom - EDGE) return at(over, "after", { side: "after" });
    return at(over, "inside", { into: true });
  }
  if (!rows.length) {
    const tableHead = body.querySelector<HTMLElement>("[data-table-head]");
    if (!area && !head && tableHead && y < tableHead.getBoundingClientRect().bottom) return null;
    return { groupKey, line: { rect: (area ?? head ?? body).getBoundingClientRect(), mode: "inside" } };
  }
  if (viewType === "gallery") {
    // The nearest card, before it left of or above its middle, else after it.
    const distance = (box: DOMRect) => Math.hypot(Math.max(box.left - x, x - box.right, 0), Math.max(box.top - y, y - box.bottom, 0));
    const near = rows.reduce((best, row) => distance(row.getBoundingClientRect()) < distance(best.getBoundingClientRect()) ? row : best);
    const box = near.getBoundingClientRect(), rtl = getComputedStyle(near).direction === "rtl";
    const after = y >= box.bottom || y >= box.top && (rtl ? x < box.left + box.width / 2 : x >= box.left + box.width / 2);
    return at(near, after !== rtl ? "right" : "left", { side: after ? "after" : "before" });
  }
  // Above a row (under the head, between two): before it; under the last: after it.
  const next = rows.find((row) => y < row.getBoundingClientRect().top);
  return next ? at(next, "before", { side: "before" }) : at(rows.at(-1)!, "after", { side: "after" });
}
