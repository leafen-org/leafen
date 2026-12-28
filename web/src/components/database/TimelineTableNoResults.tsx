import { createContext, useContext } from "react";
import type { GraphProperty, GraphView } from "@/contentGraph";
import { DashboardFilteredContext } from "./dashboardWidgetHeight";
import { DatabaseNoResults, viewQuery, type ViewNoResultsCommands } from "./DatabaseNoResults";
import { galleryPresentationProperty } from "./galleryViewModel";
import type { QueryBounds } from "./query";

/** What a timeline's mount tells its table about its query: the view as read, its properties and bounds, its toolbar's commands and its group settings. */
export type TimelineQueryShown = { view: GraphView; properties: readonly GraphProperty[]; bounds: QueryBounds; commands?: ViewNoResultsCommands; openGroupSettings?: (trigger: HTMLElement) => void };

export const TimelineQueryShownContext = createContext<TimelineQueryShown | null>(null);

/**
 * A timeline's table without a row: in place of its "+ 새로 만들기", the box a
 * table its search or filters leave empty shows (DatabaseNoResults) — 144px
 * under its head, "검색 초기화" while searched, "필터 편집하기" while filtered,
 * else "그룹 편집하기" with its group settings, and "+ 새 페이지", which clears
 * the search, puts its box away and makes a row of no date as "+ 새로 만들기"
 * does. Null where it shows a row (`empty` false), and where nothing narrows
 * it for one who may not add a row, who sees its empty lanes; a grouped table
 * keeps its groups' own lines.
 */
export function useTimelineTableNoResults(empty: boolean, row: number, onCreate?: () => void) {
  const shown = useContext(TimelineQueryShownContext), narrowedByDashboard = useContext(DashboardFilteredContext);
  if (!empty || !shown) return null;
  const query = viewQuery(shown.view, shown.properties.map(galleryPresentationProperty), shown.bounds, narrowedByDashboard);
  if (!query.queried && !onCreate) return null;
  const commands = shown.commands;
  return <div style={{ gridRow: row }}>
    <DatabaseNoResults searching={query.searching} onEditFilters={commands?.openFilterSettings}
      onEditGroups={query.queried ? undefined : shown.openGroupSettings} onClearSearch={commands?.clearSearch}
      onAddWhileSearched={commands?.closeSearch} onAddRow={onCreate} />
  </div>;
}
