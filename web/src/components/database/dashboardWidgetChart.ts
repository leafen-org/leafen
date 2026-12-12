import type { GraphViewType } from "@/contentGraph";
import { CHART_TYPES, type ChartType } from "./chartViewModel";

/** Where this browser keeps the kind of the last chart widget it made. */
const LAST_WIDGET_CHART = "leafen.dashboardWidgetChart.last";

/**
 * A new dashboard chart widget's kind: the one after the kind of the last
 * chart widget made in this browser, in the chart kinds' own order (vertical
 * bars, horizontal bars, line, donut, number, then vertical bars again), so
 * widgets added one after another show the data different ways; vertical bars
 * when none was made yet. Any other widget, and a chart made elsewhere, starts
 * as its kind does.
 */
export function newDashboardWidgetConfig(type: GraphViewType): { chartType?: ChartType } {
  if (type !== "chart") return {};
  let last = "";
  try {
    last = localStorage.getItem(LAST_WIDGET_CHART) ?? "";
  } catch {
    // Storage refused: every widget starts as vertical bars.
  }
  const at = CHART_TYPES.indexOf(last as ChartType);
  const chartType = at < 0 ? CHART_TYPES[0] : CHART_TYPES[(at + 1) % CHART_TYPES.length];
  try {
    localStorage.setItem(LAST_WIDGET_CHART, chartType);
  } catch {
    // Not kept: the next widget starts from the same place.
  }
  return { chartType };
}
