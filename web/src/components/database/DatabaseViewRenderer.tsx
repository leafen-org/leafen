"use client";

import type { ReactNode } from "react";
import type { GraphView, GraphViewType } from "@/contentGraph";
import { CardValueEditorHost } from "./CardValueEditorHost";
import { DatabaseViewClosed } from "./DatabaseViewClosed";
import type { PropertyCellEnvironment } from "./propertyCellTypes";

export type DatabaseViewRenderers = Record<GraphViewType, ReactNode> & {
  TableView: ReactNode;
  BoardView: ReactNode;
  GalleryView: ReactNode;
  ListView: ReactNode;
  CalendarView: ReactNode;
  TimelineView: ReactNode;
  ChartView: ReactNode;
  FormView: ReactNode;
  DashboardView: ReactNode;
  FeedView: ReactNode;
  MapView: ReactNode;
};

export function DatabaseViewRenderer({
  view,
  views,
  writable,
  visitor,
  cells,
  renderers,
}: {
  view: Pick<GraphView, "id" | "type" | "usesClosedProperty">;
  /** Its database's views, and whether the reader may add one: the way on from a view closed to them. */
  views: readonly GraphView[];
  writable: boolean;
  visitor: boolean;
  /** How a value of its cards and rows is edited, over the view whatever becomes of the card (CardValueEditorHost). */
  cells?: PropertyCellEnvironment;
  renderers: DatabaseViewRenderers;
}) {
  // It filters, sorts or groups by a property closed to the reader: none of its rows are theirs to see so.
  if (view.usesClosedProperty) {
    return <DatabaseViewClosed visitor={visitor} way={views.some((other) => other.id !== view.id && !other.usesClosedProperty) ? "another" : writable ? "add" : undefined} />;
  }
  return <CardValueEditorHost viewId={view.id} environment={cells}>{viewOfType(view.type, renderers)}</CardValueEditorHost>;
}

function viewOfType(activeType: GraphViewType, renderers: DatabaseViewRenderers): ReactNode {
  if (activeType === "table") return <>{renderers.TableView ?? renderers.table}</>;
  if (activeType === "board") return <>{renderers.BoardView ?? renderers.board}</>;
  if (activeType === "gallery") return <>{renderers.GalleryView ?? renderers.gallery}</>;
  if (activeType === "list") return <>{renderers.ListView ?? renderers.list}</>;
  if (activeType === "calendar") return <>{renderers.CalendarView ?? renderers.calendar}</>;
  if (activeType === "timeline") return <>{renderers.TimelineView ?? renderers.timeline}</>;
  if (activeType === "chart") return <>{renderers.ChartView ?? renderers.chart}</>;
  if (activeType === "form") return <>{renderers.FormView ?? renderers.form}</>;
  if (activeType === "dashboard") return <>{renderers.DashboardView ?? renderers.dashboard}</>;
  if (activeType === "feed") return <>{renderers.FeedView ?? renderers.feed}</>;
  if (activeType === "map") return <>{renderers.MapView ?? renderers.map}</>;
  return null;
}
