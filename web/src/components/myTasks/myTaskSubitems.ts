import type { DatabaseMyTask } from "@/databaseToolbarConfigWire.generated";

type Tasks = ReadonlyMap<string, DatabaseMyTask>;

// Whether a task stands under one of `chosen` in its database, however deep; what lies between may be no task listed here.
function underChosen(tasks: Tasks, chosen: ReadonlySet<string>, id: string): boolean {
  const seen = new Set([id]);
  for (let parent = tasks.get(id)?.subitemParentId; parent && !seen.has(parent); parent = tasks.get(parent)?.subitemParentId) {
    if (chosen.has(parent)) return true;
    seen.add(parent);
  }
  return false;
}

/**
 * What goes to the trash with the tasks chosen, "내 작업" listing each by
 * itself: those sent (`sent`), a task under another chosen going with that
 * one, as a table's rows do, so the sub-items going along with the ones sent
 * are counted once each (the server counts those under a task, listed here
 * or not, as it is asked: useMyTasksTrash); and every task listed that
 * leaves (`listed`), those under them too.
 */
export function tasksGoingToTrash(tasks: Tasks, chosen: readonly string[]): { listed: string[]; sent: string[] } {
  const ids = new Set(chosen);
  return {
    listed: [...ids, ...[...tasks.keys()].filter((id) => !ids.has(id) && underChosen(tasks, ids, id))],
    sent: [...ids].filter((id) => !underChosen(tasks, ids, id)),
  };
}
