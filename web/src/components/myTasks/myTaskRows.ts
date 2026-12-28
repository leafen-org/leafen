import type { GraphRow, GraphView } from "@/contentGraph";
import type { DatabaseMyTask, DatabaseMyTaskSource, DatabaseMyTaskSourceProperty } from "@/databaseToolbarConfigWire.generated";
import { currentUserFilterValue } from "@/shared/database/queryFilterPolicy";
import { dueOf } from "./myTaskDue";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";

// "내 작업"'s rows: each task of its sources as its own view draws it, and
// what a change of its status writes to the task's own database
// (MyTasksDatabaseView.tsx).

/** The properties of "내 작업"'s own view over its sources' tasks. */
export const TITLE = "my-tasks-title", STATUS = "my-tasks-status", ASSIGNEE = "my-tasks-assignee", DUE = "my-tasks-due", SOURCE = "my-tasks-source";
/** Who made each task and when, who changed it last and when: its page's own, hidden until a view shows them. */
export const CREATED_BY = "my-tasks-created-by", CREATED_TIME = "my-tasks-created-time", EDITED_TIME = "my-tasks-edited-time",
  EDITED_BY = "my-tasks-edited-by";
export const SYSTEM_PROPERTIES = [CREATED_BY, CREATED_TIME, EDITED_TIME, EDITED_BY] as const;
/**
 * The order its list shows them in — the status before the task, the hidden
 * ones by their names — and the one its table does: the task, its status,
 * when it is due and where it comes from, then who it is assigned to and
 * who made and last changed it. Each layout keeps its own order
 * (viewLayoutDefaults.ts); its others start with the task first and the
 * rest by name.
 */
export const LIST_ORDER = [STATUS, TITLE, DUE, SOURCE, ASSIGNEE, CREATED_TIME, CREATED_BY, EDITED_TIME, EDITED_BY];
export const TABLE_ORDER = [TITLE, STATUS, DUE, SOURCE, ASSIGNEE, ...SYSTEM_PROPERTIES];
export const GROUPS = ["todo", "inProgress", "complete"] as const;
export const MY_TASKS_TAB_ICON = "checkmark-square:lightgray", MY_TASKS_PATH = pagesAddress("/my-tasks");
export const GROUP_COLORS = { todo: "default", inProgress: "blue", complete: "green" } as const;

export type Group = (typeof GROUPS)[number];
export const groupOf = (task: DatabaseMyTask): Group =>
  (GROUPS as readonly string[]).includes(task.statusGroup) ? task.statusGroup as Group : task.done ? "complete" : "todo";

// An option's id is never a group's, so that a filter on "todo" reads the whole group.
export const statusOptionOf = (task: DatabaseMyTask) => `${groupOf(task)}|${task.statusName}`;
export const groupOfOption = (option: string) => option.split("|")[0];
export const nameOfOption = (option: string) => option.slice(option.indexOf("|") + 1);

/**
 * Whether a status written over the one a task shows changes it: a named
 * option — chosen, a card moved to its column, or the one a task had, put
 * back by ⌘Z — when it is another; a group's own when it is another group.
 */
export const statusChanges = (written: string, showing: string) =>
  nameOfOption(written) ? written !== showing : groupOfOption(written) !== groupOfOption(showing);

/**
 * What sets a task's status to an option of this page's: its group, and its
 * name — the group's first option for a group's own — with the value its
 * database's status takes for it (statusShown), drawn on its table and page
 * while the write waits for the server.
 */
export const statusWrite = (option: string, requestId: string, source?: DatabaseMyTaskSource) => {
  const group = groupOfOption(option), statusName = nameOfOption(option), shows = source && statusShown(source, group, statusName);
  return { requestId, done: group === "complete", group, ...(statusName ? { statusName } : {}), ...(shows ? { shows } : {}) };
};

const optionsOf = (property: DatabaseMyTaskSourceProperty | undefined) =>
  (Array.isArray(property?.config.options) ? property.config.options : []) as { id?: unknown; name?: unknown; color?: unknown }[];
const statusPropertyOf = (source: DatabaseMyTaskSource) => source.properties?.find(({ id }) => id === source.statusPropertyId);

/**
 * The value a status set in a group, by name or as the group's own, gives the
 * task's database's status, as the server picks it (markMyTaskDone): a
 * checkbox checked for Complete alone; else the group's option so named, or
 * its first. None when the source doesn't tell its status's options.
 */
function statusShown(source: DatabaseMyTaskSource, group: string, name: string): GraphRow["values"] | undefined {
  const property = statusPropertyOf(source);
  if (property?.type === "checkbox") return { [property.id]: { type: "checkbox", value: group === "complete" } };
  const inGroup = (source.statusOptions ?? []).filter((option) => option.group === group);
  const chosen = inGroup.find((option) => option.name === name) ?? inGroup[0];
  const id = property?.type === "status" && chosen ? optionsOf(property).find((option) => option.name === chosen.name)?.id : undefined;
  return property && typeof id === "string" ? { [property.id]: { type: "status", value: id } } : undefined;
}

/**
 * A task with a value of its database's status over its own (a status set in
 * the task's table, or kept as set here): its option's name, color and group
 * as the server reads them (myTaskStatus.describe). The task as it is when the
 * source doesn't tell its status's options.
 */
export function taskWithStatusValue(task: DatabaseMyTask, source: DatabaseMyTaskSource | undefined, value: unknown): DatabaseMyTask {
  const property = source && statusPropertyOf(source);
  if (property?.type === "checkbox") {
    return { ...task, statusName: "", statusColor: "", statusGroup: value === true ? "complete" : "todo", done: value === true };
  }
  const option = property?.type === "status" ? optionsOf(property).find(({ id }) => id === value) : undefined;
  if (!source || !option || typeof option.name !== "string") return task;
  const group = source.statusOptions?.find(({ name }) => name === option.name)?.group ?? "";
  return { ...task, statusName: option.name, statusColor: typeof option.color === "string" ? option.color : "", statusGroup: group, done: group === "complete" };
}

/**
 * A task with a status set in 내 작업 over its own (statusWrite), as the
 * server reads it back: the group's option so named, or its first.
 */
export function taskWithStatusSet(task: DatabaseMyTask, source: DatabaseMyTaskSource | undefined,
  { done, group, statusName }: { done: boolean; group?: string; statusName?: string }): DatabaseMyTask {
  const checkbox = source && statusPropertyOf(source)?.type === "checkbox";
  const shownGroup = !checkbox && (GROUPS as readonly string[]).includes(group ?? "") ? group as Group : done ? "complete" : "todo";
  const inGroup = (source?.statusOptions ?? []).filter((option) => option.group === shownGroup);
  const chosen = inGroup.find((option) => option.name === statusName) ?? inGroup[0];
  return { ...task, statusName: chosen?.name ?? "", statusColor: chosen?.color ?? "", statusGroup: shownGroup, done: shownGroup === "complete" };
}

/**
 * A task as the view draws it — one read, or one made here as the server
 * will read it back (myTaskMadeHere.ts) — with what this device changed and
 * hasn't read back yet over it (`shown`).
 */
export const taskRow = (task: DatabaseMyTask, sourceId: string, position: string, shown?: GraphRow["values"]): GraphRow => ({
  id: task.rowId, dataSourceId: sourceId, subitemParentId: null, position,
  // Its page's own times and people, which its system properties read as a database's rows' do.
  ...(task.created ? { createdAt: new Date(task.created).toISOString() } : {}), ...(task.createdBy ? { createdBy: task.createdBy } : {}),
  ...(task.updated ? { updatedAt: new Date(task.updated).toISOString() } : {}), ...(task.lastEditedBy ? { lastEditedBy: task.lastEditedBy } : {}),
  ...(task.icon && task.iconType !== "none" ? { icon: task.icon, iconType: task.iconType } : {}),
  hasContent: task.hasContent,
  // A task in a database the reader may only view takes no check or edit there.
  ...(task.canEdit ? {} : { readOnlyForMe: true }),
  // Its source is its database, no value of the task's: it only shows, a table's cell taking no typing, paste or fill
  // in it, drawn as a link to that database in every layout (MyTasksDatabaseView's own value).
  readOnlyValues: [SOURCE],
  // A status the reader may not see says no group, not even To-do: the task may be done. The filters alone take it as
  // To-do (computedCellValue), as the server counts it: one's task isn't lost among the finished while it isn't known.
  ...(task.statusHidden ? { hiddenValues: [STATUS] } : {}),
  values: {
    [TITLE]: { type: "title", value: task.title },
    [STATUS]: { type: "status", value: statusOptionOf(task) },
    [ASSIGNEE]: { type: "person", value: task.assignees ?? [] },
    // The whole date — its zone, reminder and deadline with its days (myTaskDue.ts).
    [DUE]: { type: "date", value: dueOf(task) },
    [SOURCE]: { type: "rich_text", value: task.databaseTitle },
    ...shown,
  },
});

/**
 * The person's views name them as "나", whoever reads them; a view kept with their own
 * id as its assignee is the same person here, so it reads as "나" too.
 */
export function withAssigneeAsMe(view: GraphView, me: string): GraphView {
  const filters = view.config.quickFilters;
  if (!Array.isArray(filters)) return view;
  const isMe = (filter: { propertyId?: unknown; value?: unknown }) => filter.propertyId === ASSIGNEE
    && Array.isArray(filter.value) && filter.value.length === 1 && filter.value[0] === me;
  if (!filters.some(isMe)) return view;
  return { ...view, config: { ...view.config, quickFilters: filters.map((filter) => isMe(filter) ? { ...filter, value: [currentUserFilterValue()] } : filter) } };
}

/** Its tab's check is the light grey, a view kept with the earlier grey too. */
export const withTabIcon = (view: GraphView): GraphView =>
  view.config.icon === "checkmark-square:gray" ? { ...view, config: { ...view.config, icon: MY_TASKS_TAB_ICON } } : view;

/**
 * A view kept before its layouts had orders of their own, never a table
 * since, becomes one in the table's order (TABLE_ORDER), as a new view does;
 * the order it shows now stays.
 */
export function withTableOrder(view: GraphView): GraphView {
  const kept = typeof view.config.layoutSettings === "object" && view.config.layoutSettings !== null
    ? view.config.layoutSettings as Record<string, unknown> : {};
  if (view.type === "table" || "table" in kept) return view;
  return { ...view, config: { ...view.config, layoutSettings: { ...kept, table: { propertyOrder: [...TABLE_ORDER] } } } };
}

/**
 * A view kept before its tasks had their system properties lists them after
 * its own, in their order, hidden as a new view has them.
 */
export function withSystemProperties(view: GraphView): GraphView {
  const order = view.config.propertyOrder;
  if (!Array.isArray(order)) return view;
  const missing = SYSTEM_PROPERTIES.filter((id) => !order.includes(id));
  if (!missing.length) return view;
  const hidden = view.config.hiddenProperties;
  const listsHidden = !Array.isArray(view.config.visibleProperties);
  return { ...view, config: { ...view.config, propertyOrder: [...order, ...missing],
    ...(listsHidden ? { hiddenProperties: [...(Array.isArray(hidden) ? hidden : []), ...missing] } : {}) } };
}
