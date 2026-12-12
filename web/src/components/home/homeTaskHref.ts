import { taskOpenHref } from "@/components/myTasks/taskOpenHref";
import { ADD_TO_PEEK_PARAM } from "@/lib/pagePeek";
import { workspaceHomeHref } from "@/lib/workspaceHomeAddress";

/**
 * A task opens in a center peek over its workspace's Home, at the Home's own
 * address, its database named in the peek's bar to move it to another; a
 * touch screen's as its own page (taskOpenHref).
 */
export function taskHref(task: { rowId: string }, workspaceId: string) {
  return taskOpenHref(task.rowId, (rowId) => `${workspaceHomeHref(workspaceId)}?${new URLSearchParams({ p: rowId, pm: "c", [ADD_TO_PEEK_PARAM]: "true" })}`);
}
