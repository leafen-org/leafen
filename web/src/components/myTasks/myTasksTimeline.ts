import type { GraphRow, GraphRowValue, GraphView } from "@/contentGraph";
import type { NativeTimelineProductAdapter } from "@/lib/nativeTimelineProductAdapter";
import { writtenCell } from "@/lib/writtenCell";
import { DUE, STATUS, TITLE } from "./myTaskRows";

// The values of a task "내 작업" writes, by the kind its property holds them as.
const WRITTEN: Readonly<Record<string, GraphRowValue["type"]>> = { [TITLE]: "title", [STATUS]: "status", [DUE]: "date" };

/**
 * What a timeline of "내 작업" writes: a bar moved or stretched along the days
 * gives its task that due date, and one made on a day or by a group's
 * "+ 새로 만들기" makes a task there, as a database's timeline does. A task's
 * one date is its due date. It draws no links between tasks, which come from
 * several databases.
 */
export function myTasksTimelineAdapter({ makeTask, commitRows, updateView }: {
  makeTask(values: Readonly<Record<string, unknown>>): Promise<GraphRow | null>;
  /** Writes the tasks' values as one step of the page's ⌘Z; `dates`, a bar's days, whose step the place it lands in joins. */
  commitRows(rows: readonly { id: string; values: GraphRow["values"] }[], dates: boolean): void;
  updateView(view: GraphView): Promise<void>;
}): NativeTimelineProductAdapter {
  return {
    async createDatedRow(_source, _view, dayKey, seeds, isCurrent, alongside) {
      const row = await makeTask({ ...seeds.properties, ...(seeds.title ? { [TITLE]: seeds.title } : {}), ...(dayKey ? { [DUE]: dayKey } : {}) });
      if (!row || !isCurrent()) return null;
      alongside?.(row);
      return row;
    },
    async moveOrResizeRow(rowId, values, _isCurrent, alongside = {}) {
      const written = Object.entries({ ...alongside, [rowId]: values }).map(([id, set]) => ({ id,
        values: Object.fromEntries(Object.entries(set).flatMap(([propertyId, value]) => WRITTEN[propertyId]
          ? [[propertyId, writtenCell(WRITTEN[propertyId], value)]] : [])) }));
      commitRows(written, Object.keys(values).every((id) => id === DUE));
    },
    updateView: (view) => updateView(view),
    createDatePropertyAndSelect: async () => {},
    createDependency: async () => false,
    deleteDependency: async () => false,
    loadDependencies: () => Promise.reject(new Error("Tasks of several databases have no links of their own.")),
  };
}
