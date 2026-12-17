import { useContext, useMemo, type RefObject } from "react";
import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { DashboardFilteredContext } from "./dashboardWidgetHeight";
import { useDatabaseFilterBar, type DatabaseFilterBarSurface } from "./databaseFilterBar";
import type { ViewNoResultsCommands } from "./DatabaseNoResults";
import type { DatabaseToolbarCommands } from "./databaseToolbarModel";
import { usePageLayoutTabMode } from "./pageLayoutTabEnvironment";

/**
 * What a view its search or filters leave empty offers: clearing the
 * search — pressed ("검색 초기화", in the view or in a group the search left
 * empty), the toolbar's search box stays open, emptied, with the caret in it,
 * so the next words search again; or clearing it and putting the box away
 * (a timeline's "+ 새 페이지" there, or a table's whose new row shows, its
 * title taking the caret) — and for "필터 편집하기" a view's own settings at its filters; a
 * dashboard widget's shows the dashboard's filter bar while the dashboard's
 * filters narrow it, and otherwise opens the widget's own filters from its
 * head's "필터". A page layout tab's shows its own bar, its relation's pill
 * on it.
 */
export function useViewNoResultsCommands(toolbarCommands: RefObject<DatabaseToolbarCommands | null>,
  clearSearch: () => void, widgetSlot: HTMLElement | null, ownBar: DatabaseFilterBarSurface): ViewNoResultsCommands {
  // Read above the widget's own: the dashboard's bar.
  const dashboardBar = useDatabaseFilterBar();
  const narrowed = useContext(DashboardFilteredContext);
  const tab = usePageLayoutTabMode() !== null;
  return useMemo(() => ({
    // The press's own button (its click passes the event) names the view whose box takes the caret.
    clearSearch: (press?: { currentTarget?: EventTarget | null }) => {
      clearSearch();
      const view = press?.currentTarget instanceof Element ? press.currentTarget.closest("[data-database-view]") : null;
      if (view) focusOpenedField(() => view.querySelector<HTMLElement>("[data-database-toolbar] [data-view-search-field]"));
    },
    closeSearch: () => {
      clearSearch();
      toolbarCommands.current?.closeSearch?.();
    },
    openFilterSettings: () => {
      if (tab && !widgetSlot) return ownBar.shown ? undefined : ownBar.toggle();
      if (!widgetSlot) return toolbarCommands.current?.openViewSettings("filter");
      if (narrowed && dashboardBar) return dashboardBar.shown ? undefined : dashboardBar.toggle();
      const trigger = widgetSlot.querySelector<HTMLElement>('[data-database-toolbar-menu="filter"]');
      if (trigger) toolbarCommands.current?.openMenu("filter", trigger);
    },
  }), [clearSearch, dashboardBar, narrowed, ownBar, tab, toolbarCommands, widgetSlot]);
}
