import { createContext, useContext } from "react";
import type { GraphView } from "@/contentGraph";

/**
 * The views of the database being shown, in its tabs' order, its sources'
 * together (NativeDatabaseViewMount). A dashboard's widget, drawn as a view
 * alone, reads the dashboard's database's.
 */
export const DatabaseViewsShownContext = createContext<readonly GraphView[]>([]);

/** The settings of a source's first table among the views of the database shown, as they are now; none where it has no table. */
export function useFirstTableSettings(dataSourceId: string): GraphView["config"] | undefined {
  return useContext(DatabaseViewsShownContext).find((view) => view.dataSourceId === dataSourceId && view.type === "table")?.config;
}
