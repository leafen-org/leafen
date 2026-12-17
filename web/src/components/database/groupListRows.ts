import { useMemo } from "react";
import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { cardRowsWithSubitems, subitemDisplayMode } from "./subitemFilterScope";
import { projectRows } from "./viewRowProjection";

const CARD_VIEWS = new Set(["board", "gallery", "calendar"]);

/**
 * The rows a view's grouping settings list its groups and sub-groups by: those its filters and search leave, as
 * the view draws them (projectRows). A group they leave empty is listed with the hidden ones while empty groups
 * hide — so on a view just grouped another group's first eye keeps it hidden as the list shows it, and its own ✕ eye
 * shows it (tableConfigAfterGroupEye) — and a group
 * only the rows they leave out make isn't listed. With the database's sub-items on (`subitems`), the rows its
 * sub-item option shows: a table's, list's or timeline's top rows, faded ones too, each sub-item nested under one
 * going with its group; a board's, gallery's or calendar's cards (cardRowsWithSubitems). Without what its filters
 * read (`query`), all its rows.
 */
export function useGroupListRows(view: GraphView, properties: readonly GraphProperty[], rows: readonly GraphRow[],
  query?: DatabaseFilterSnapshot, subitems = false): readonly GraphRow[] {
  return useMemo(() => {
    if (!query) return rows;
    const cards = CARD_VIEWS.has(view.type);
    const scope = subitems && !cards ? { faded: new Set<string>() as ReadonlySet<string> } : undefined;
    const shown = projectRows({
      currentUserId: query.currentUserId, pageId: query.currentPageId ?? "", properties, rows, view, workspaceId: query.workspaceId ?? "",
      subitems: scope, related: { pagesById: query.pagesById, propsByDb: query.propertiesByDatabase },
    });
    if (!subitems) return shown;
    if (cards) return cardRowsWithSubitems(shown, view.config);
    if (subitemDisplayMode(view.config) !== "show") return shown;
    const ids = new Set(shown.map(({ id }) => id));
    return shown.filter((row) => !row.subitemParentId || !ids.has(row.subitemParentId));
  }, [properties, query, rows, subitems, view]);
}
