import type { GraphProperty } from "@/contentGraph";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { DbView, Page } from "@/lib/types";
import type { PageHistoryDatabase, PageHistoryDatabaseView } from "@/pageHistoryWire.generated";
import { nativeBoardQueryBounds } from "./database/boardViewModel";
import { galleryPresentationProperty } from "./database/galleryViewModel";
import { applyView } from "./database/query";

/** A version's properties as the database's own (GraphProperty), which its live views read. */
export function pageHistoryGraphProperties(database: PageHistoryDatabase): GraphProperty[] {
  return (database.properties ?? []).map((property, index) => ({
    id: property.id, dataSourceId: database.dataSourceId ?? "", type: property.type as GraphProperty["type"], name: property.name,
    position: String(index).padStart(4, "0"), config: property.config,
  }) as GraphProperty);
}

/**
 * A version's rows in its view's own order (rowOrders), each taken away
 * since the version before after the row it followed, as they come.
 */
function inViewOrder(database: PageHistoryDatabase, view: PageHistoryDatabaseView | undefined, marks: readonly PageHistoryRowMark[]) {
  const order = database.rowOrders?.[view?.id ?? ""];
  if (!order) return marks;
  const place = new Map(order.map((id, index) => [id, index]));
  let at = -1;
  const placed = marks.map((mark, index) => ({ mark, index, at: at = mark.change === "removed" ? at : place.get(mark.row.id) ?? order.length }));
  return placed.sort((left, right) => left.at - right.at || left.index - right.index).map(({ mark }) => mark);
}

/**
 * A version's rows as its view shows them: those its filters keep, in the
 * order its sorts give, as the view then kept them (the history's view
 * settings). A view with neither, or one the query can't read,
 * shows them in its own order.
 */
export function pageHistoryViewRows(database: PageHistoryDatabase, view: PageHistoryDatabaseView | undefined,
  inOrder: readonly PageHistoryRowMark[]): readonly PageHistoryRowMark[] {
  const marks = inViewOrder(database, view, inOrder);
  const config = view?.display;
  if (!view || !config || !(Array.isArray(config.sorts) && config.sorts.length || config.filters || config.filterGroup)) return marks;
  const properties = pageHistoryGraphProperties(database).map(galleryPresentationProperty);
  const titleId = properties.find((property) => property.type === "title")?.id ?? "";
  const pages = marks.map((mark) => ({
    id: mark.row.id, title: String(mark.row.values[titleId]?.value ?? ""), databaseId: database.dataSourceId ?? "",
    properties: Object.fromEntries(Object.entries(mark.row.values).map(([id, cell]) => [id, cell?.value])),
  }) as unknown as Page);
  const shown = { id: view.id ?? "", databaseId: database.dataSourceId ?? "", name: view.name, type: view.type, config, position: 0 } as unknown as DbView;
  try {
    const byId = new Map(marks.map((mark) => [mark.row.id, mark]));
    // A formula reading another of its rows through a relation (a sub-item's parent) reads it among them.
    return applyView(pages, properties, shown, Object.fromEntries(pages.map((page) => [page.id, page])), {}, nativeBoardQueryBounds)
      .flatMap((page) => byId.get(page.id) ?? []);
  } catch {
    return marks;
  }
}
