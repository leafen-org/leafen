import { createContext, useContext } from "react";
import type { GraphProperty, GraphView } from "@/contentGraph";
import { DashboardFilteredContext } from "./dashboardWidgetHeight";
import { DatabaseNoResults, viewQuery, type ViewNoResultsCommands } from "./DatabaseNoResults";
import { galleryPresentationProperty } from "./galleryViewModel";
import type { QueryBounds } from "./query";

/** What a timeline's mount tells its table about its query: the view as read, its properties and bounds, and its toolbar's commands. */
export type TimelineQueryShown = { view: GraphView; properties: readonly GraphProperty[]; bounds: QueryBounds; commands?: ViewNoResultsCommands };

export const TimelineQueryShownContext = createContext<TimelineQueryShown | null>(null);

/**
 * A timeline's table its search or filters leave without a row: in place of
 * its "+ 새로 만들기", the box a table shows then (DatabaseNoResults) — 144px
 * under its head, "검색 초기화" while searched, else "필터 편집하기", and "+ 새
 * 페이지", which clears the search, puts its box away and makes a row of no
 * date as "+ 새로 만들기" does. Null where no search or filter narrows it, or where it shows
 * a row (`empty` false); a grouped table keeps its groups' own lines.
 */
export function useTimelineTableNoResults(empty: boolean, row: number, onCreate?: () => void) {
  const shown = useContext(TimelineQueryShownContext), narrowedByDashboard = useContext(DashboardFilteredContext);
  if (!empty || !shown) return null;
  const query = viewQuery(shown.view, shown.properties.map(galleryPresentationProperty), shown.bounds, narrowedByDashboard);
  if (!query.queried) return null;
  const commands = shown.commands;
  return <div style={{ gridRow: row }}>
    <DatabaseNoResults searching={query.searching} onEditFilters={commands?.openFilterSettings} onClearSearch={commands?.clearSearch}
      onAddWhileSearched={commands?.closeSearch} onAddRow={onCreate} />
  </div>;
}
