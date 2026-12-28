import { compareGraphOrder, type GraphProperty, type GraphRow } from "@/contentGraph";
import { createMyTask } from "@/databaseToolbarConfigApi";
import { dueValue, taskWithDue } from "@/components/myTasks/myTaskDue";
import type { DatabaseMyTask, DatabaseMyTaskSource } from "@/databaseToolbarConfigWire.generated";
import { sendContentGraphChange } from "@/lib/contentGraphSend";
import { graphPositionBetween } from "@/lib/graphPosition";
import { newId } from "@/lib/ids";
import { localFirstProductCache } from "@/lib/localFirstProductCache";
import { makeRowHere, rowPageMadeHere } from "@/lib/rowMadeHere";
import { serverIdentity } from "@/lib/serverOrigin";
import type { Session } from "@/types";

/**
 * Makes a task in one of "내 작업"'s sources on this device first, as a
 * database's own new rows are (rowMadeHere.ts): its title empty, the person
 * its assignee, its status the source's first To-do option, after the rows
 * this device keeps of it. It shows and its page opens at once, and it goes
 * to the source's page behind (2026-11-12: on a stalled network "새 작업"
 * waited for the server to make the task, and nothing opened). It starts with
 * no template, whatever its source's default — its page offers the
 * database's templates over its empty body (no icon, title or body, the
 * templates listed under it). Gives the task as "내 작업" lists it once the server has it — the one
 * place a task made here is drawn from: its first To-do option's name and
 * colour and what it is called untitled (2026-11-25: its chip read the
 * group's "할 일" till then) — or null when the source doesn't say what a
 * task takes (an older server), when the server makes it first as before.
 */
export async function makeMyTaskHere(session: Session, workspaceId: string, source: DatabaseMyTaskSource): Promise<DatabaseMyTask | null> {
  if (!source.canEdit || !source.titlePropertyId || !source.assigneePropertyId) return null;
  const me = session.user.id;
  const kept = await localFirstProductCache.graph.readCache({ key: source.pageId, principalId: me, serverKey: serverIdentity() }).catch(() => null);
  const graph = kept?.value.graph;
  const last = graph?.rows.filter((row) => row.dataSourceId === source.dataSourceId && !row.subitemParentId).sort(compareGraphOrder).at(-1);
  // Its database's properties as the sources were read with them (withMyTaskSourceMaking), so its page shows them with its
  // head and body though this device never opened the database (2026-11-25: 60–100 ms after its body); else as kept here.
  const properties: GraphProperty[] = source.properties?.length
    ? source.properties.map(({ access, ...property }) => ({ ...property, dataSourceId: source.dataSourceId, type: property.type as GraphProperty["type"],
      ...(access ? { access: access as GraphProperty["access"] } : {}) }))
    : graph?.properties.filter(({ dataSourceId }) => dataSourceId === source.dataSourceId)
      ?? [{ id: source.titlePropertyId, dataSourceId: source.dataSourceId, type: "title", name: "", position: "a", config: {} }];
  const row: GraphRow = {
    id: newId(),
    dataSourceId: source.dataSourceId,
    subitemParentId: null,
    // After its rows as kept here, or after any position made so far.
    position: graphPositionBetween(last?.position ?? "~", undefined),
    values: myTaskMadeValues(me, source),
  };
  const { pageReady } = makeRowHere(row, me,
    () => sendContentGraphChange(session, source.pageId, [{ kind: "upsertRow", row }]).then(() => true), () => {});
  rowPageMadeHere(session, row, properties, source.pageId, workspaceId, graph);
  await pageReady;
  // The first To-do option is the first of its group the source lists (myTaskStatus.wire), as the server reads it back.
  const status = source.firstToDoOptionId ? source.statusOptions?.find(({ group }) => group === "todo") : undefined;
  const made = Date.now();
  return taskWithDue({
    rowId: row.id, pageId: source.pageId, dataSourceId: source.dataSourceId, databaseTitle: source.title,
    title: "", icon: "", iconType: "none",
    databaseIcon: source.icon, databaseIconType: source.iconType, ...(source.onlyReader ? { databaseOnlyReader: true } : {}), canEdit: true,
    statusName: status?.name ?? "", statusColor: status?.color ?? "", statusGroup: "todo", done: false, hasContent: false,
    dueStart: "", dueEnd: "",
    titlePropertyId: source.titlePropertyId, dueDatePropertyId: source.dueDatePropertyId, assignees: [me],
    ...(source.untitledName ? { untitledName: source.untitledName } : {}),
    // Made now, so the views that never placed it show it first among those (myTasksViewOrder.ts); by the person, who
    // is its last editor too.
    created: made, updated: made, createdBy: me, lastEditedBy: me,
  }, dueValue(undefined));
}

/**
 * The values a task "새 작업" makes starts with, as the server makes it too:
 * its empty title, the person its assignee, its status the source's first
 * To-do option — those the source names.
 */
export function myTaskMadeValues(me: string, source: DatabaseMyTaskSource): GraphRow["values"] {
  return {
    ...(source.titlePropertyId ? { [source.titlePropertyId]: { type: "title", value: "" } } : {}),
    ...(source.assigneePropertyId ? { [source.assigneePropertyId]: { type: "person", value: [me] } } : {}),
    ...(source.statusPropertyId && source.firstToDoOptionId
      ? { [source.statusPropertyId]: { type: "status", value: source.firstToDoOptionId } } : {}),
  };
}

/** A task made on this device first, or by the server first where the source doesn't say what a task takes. */
export async function makeMyTask(session: Session, workspaceId: string, source: DatabaseMyTaskSource): Promise<DatabaseMyTask> {
  return await makeMyTaskHere(session, workspaceId, source)
    ?? (await createMyTask(session, workspaceId, { requestId: newId(), dataSourceId: source.dataSourceId, title: "" })).task;
}
