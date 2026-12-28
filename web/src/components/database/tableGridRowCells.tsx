import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { Page } from "@/lib/types";
import { graphRowPageTimes, graphRowPageAccess } from "./galleryViewModel";
import { formatNumberForProperty } from "./numberFormat";
import { graphRowPropertySpans, graphRowTitleSpans } from "./richTextCellModel";

// A table row read as a page, and a value no property cell draws (TableGrid).

function displayValue(row: GraphRow, property: GraphProperty) {
  const value = row.values[property.id]?.value;
  if (Array.isArray(value)) return value.join(", ");
  if (value && typeof value === "object") return JSON.stringify(value);
  return value == null ? "" : String(value);
}

// Each row's page, kept while the row and its title property stay: a graph
// read again keeps its unchanged rows (lib/keptGraph.ts), and so their pages.
const rowPages = new WeakMap<GraphRow, { title: GraphProperty | undefined; workspaceId: string; page: Page }>();

/** A table row as the page its cells and the table's foot read. */
export function tableRowPage(row: GraphRow, properties: readonly GraphProperty[], workspaceId: string): Page {
  const title = properties.find((property) => property.type === "title");
  const kept = rowPages.get(row);
  if (kept && kept.title === title && kept.workspaceId === workspaceId) return kept.page;
  const page = readRowPage(row, title, workspaceId);
  rowPages.set(row, { title, workspaceId, page });
  return page;
}

function readRowPage(row: GraphRow, title: GraphProperty | undefined, workspaceId: string): Page {
  return {
    id: row.id,
    workspaceId,
    parentId: row.dataSourceId,
    parentType: "database",
    kind: "page",
    title: title ? displayValue(row, title) : "",
    properties: Object.fromEntries(Object.entries(row.values).map(([id, value]) => [id, value.value])),
    propertySpans: graphRowPropertySpans(row),
    titleSpans: graphRowTitleSpans(row),
    subitemParentId: row.subitemParentId ?? undefined,
    ...graphRowPageTimes(row),
    ...graphRowPageAccess(row),
    icon: row.icon,
    iconType: row.iconType ?? "none",
    hasContent: row.hasContent,
    position: 0,
  };
}

/**
 * A value no property cell draws, read only. Every cell of a table that may
 * be edited is its property's cell (TableGridRow: every value type has one,
 * and the table has its cells' ways whenever it may be edited), whose rules
 * a value is changed by — a number's word refused there — so nothing here
 * edits a value past them.
 */
export function undrawnCellValue({ property, row, staticReadOnlySemantics }: {
  property: GraphProperty;
  row: GraphRow;
  staticReadOnlySemantics: boolean;
}) {
  const value = row.values[property.id]?.value;
  return <span aria-label={staticReadOnlySemantics ? undefined : property.name}>{property.type === "number" ? formatNumberForProperty(value, property) : displayValue(row, property)}</span>;
}
