import type { ContentGraph, GraphProperty, GraphView } from "@/contentGraph";
import { tableKeepsItsShownProperties, viewHidingMadeProperties } from "@/components/database/viewLayoutDefaults";
import { tableConfigAfterAdd } from "@/components/database/tablePropertyMenuModel";
import { graphDataSourceAuthorityPageId } from "@/lib/nativeGraphAuthority";

type MadeFrom = {
  /** The view the properties were made from, by ID; none for a page's "속성 추가". */
  from?: string;
  /** That view as the write shows them in it, written with them. */
  shown?: GraphView;
};

/**
 * The views a write making properties changes, whichever way the screen made
 * them — a column's "+", the view settings' "새 속성", a relation, a card
 * preview's files property, a form's question, a page's "속성 추가": the
 * source's other views keep them out of the table they are or come back as
 * when that table set what it shows ("오른쪽에 삽입" in one table, not in the
 * next; a table never touched shows them), and the view they were made from
 * keeps them out of the table it left behind as another layout
 * (viewHidingMadeProperties). Made outside a view (a page's "속성 추가"),
 * every such table leaves them out. The table they were made from that set
 * what it shows, showing them as it is, is written with them all the same:
 * a change from the app writing none of their source's views made them
 * outside a view, and the server hides them in the page's tables
 * (database_new_property_hiding.go).
 */
export function madePropertyViews(graph: ContentGraph, pageId: string | null, properties: readonly GraphProperty[], { from, shown }: MadeFrom): GraphView[] {
  const made = properties.filter((property) => !graph.properties.some((known) => known.id === property.id));
  const ids = made.map(({ id }) => id), source = made[0]?.dataSourceId;
  const placed = shown ? viewHidingMadeProperties(shown, ids, true)
    : linkedTableNaming(graph, pageId, made, from) ?? tableShowingThem(graph, made, from);
  const others = graph.views.flatMap((other) => {
    const next = other.id === placed?.id || other.dataSourceId !== source ? other : viewHidingMadeProperties(other, ids, other.id === from);
    return next === other ? [] : [next];
  });
  return [...(placed ? [placed] : []), ...others];
}

// A linked table on another page than its source, a new property made from
// it, names the property even where it would show it anyway: the server
// hides it in the source's tables that set what they show but for those
// that name it (database_new_property_hiding.go).
function linkedTableNaming(graph: ContentGraph, pageId: string | null, properties: readonly GraphProperty[], from: string | undefined): GraphView | undefined {
  const table = graph.views.find((candidate) => candidate.id === from && candidate.type === "table");
  const made = properties.filter((property) => property.dataSourceId === table?.dataSourceId);
  if (!table || !made.length || !tableKeepsItsShownProperties(table.config)
    || graphDataSourceAuthorityPageId(graph, pageId, table.dataSourceId) === pageId) return undefined;
  const config = made.reduce<Record<string, unknown>>((next, property) => tableConfigAfterAdd(next, [
    ...graph.properties.filter((known) => known.dataSourceId === table.dataSourceId), ...made,
  ], property.id), table.config);
  return { ...table, config };
}

// The table they were made from on the source's page that set what it shows,
// as it is: it shows them without naming them.
function tableShowingThem(graph: ContentGraph, properties: readonly GraphProperty[], from: string | undefined): GraphView | undefined {
  const table = graph.views.find((candidate) => candidate.id === from && candidate.type === "table");
  return table && properties.some((property) => property.dataSourceId === table.dataSourceId)
    && tableKeepsItsShownProperties(table.config) ? table : undefined;
}
