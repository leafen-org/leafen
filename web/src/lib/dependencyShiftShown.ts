import type { Dispatch, SetStateAction } from "react";
import type { ContentGraph, GraphOperation, GraphRow, GraphRowValue } from "@/contentGraph";
import { replaceItems } from "@/lib/rowsReplaced";
import {
  endDiffers, shiftedPredecessor, shiftedSuccessor, startDiffers, taskSpanOf, taskSpanValues,
  type DependencyShiftSettings, type TaskSpan,
} from "@/lib/dependencyShiftRule";

/**
 * The rows a change moves along their dependencies, drawn with the change in
 * the frame after the press, so a link let go on a timeline shows the task
 * it moved at once: the server
 * moves them by the same rule (dependencyShiftRule.ts, from
 * internal/app/database_dependency_date_shift.go, _link_shift.go and _shift_path.go) as it
 * takes the change, and reading the page again after its answer puts what it
 * did over this, so a row it left (one this person may not change, one this
 * screen doesn't hold) goes back, and one refused goes with the change.
 */

const settingsBySource = new Map<string, DependencyShiftSettings>();
const text = (value: unknown) => typeof value === "string" ? value : "";

/** A database's dependency settings as its toolbar settings read them (taskFeatures.dependencies), or none. */
export function noteDependencyShiftSettings(dataSourceId: string, dependencies: Record<string, unknown> | null | undefined) {
  const predecessorPropertyId = text(dependencies?.predecessorPropertyId);
  const shiftMode = text(dependencies?.shiftMode) || "overlap";
  if (!dependencies || dependencies.enabled !== true || !predecessorPropertyId || shiftMode === "none") {
    settingsBySource.delete(dataSourceId);
    return;
  }
  settingsBySource.set(dataSourceId, {
    shiftMode, avoidWeekends: dependencies.avoidWeekends !== false, separate: dependencies.dateMode === "separate",
    datePropertyId: text(dependencies.datePropertyId), startDatePropertyId: text(dependencies.startDatePropertyId),
    endDatePropertyId: text(dependencies.endDatePropertyId), predecessorPropertyId, successorPropertyId: text(dependencies.successorPropertyId),
  });
}

const ids = (cell: GraphRowValue | undefined) => Array.isArray(cell?.value) ? cell.value.filter((id): id is string => typeof id === "string") : [];
type Change = { id: string; before: TaskSpan; after: TaskSpan; startChanged: boolean; endChanged: boolean };
const change = (id: string, before: TaskSpan, after: TaskSpan): Change => ({ id, before, after, startChanged: startDiffers(before, after), endChanged: endDiffers(before, after) });
// Where tasks move only when dates overlap, a moved task goes on only the way it was moved: one pulled earlier toward
// its own predecessors, one pushed later toward its own successors; spacing kept goes both ways from each
// (database_dependency_shift_path.go).
const onward = (settings: DependencyShiftSettings, moved: Change, pulled: boolean): Change =>
  settings.shiftMode !== "overlap" ? moved : pulled ? { ...moved, endChanged: false } : { ...moved, startChanged: false };
// The server reads the rows a change reaches in windows of this many.
const WINDOW = 128;

/** The values of the rows one source's part of a change moves, by row (a row the change makes among them). */
function sourceShifts(settings: DependencyShiftSettings, stored: ReadonlyMap<string, GraphRow>, rows: readonly GraphRow[],
  edges: readonly { predecessorRowId: string; successorRowId: string }[]) {
  const moved = new Map<string, Record<string, GraphRowValue>>();
  const edited = new Map(rows.map((row) => [row.id, row]));
  const storedValue = (id: string) => (propertyId: string) => stored.get(id)?.values[propertyId]?.value;
  const spanOf = (id: string) => {
    const row = edited.get(id);
    return taskSpanOf(settings, row ? (propertyId) => propertyId in row.values ? row.values[propertyId]?.value : storedValue(id)(propertyId) : storedValue(id));
  };
  // The links drawn before the change, both ways, read once it needs them: each row's Blocked by, and its
  // Blocking, which the server keeps in step.
  let links: { after: Map<string, Set<string>>; before: Map<string, Set<string>> } | null = null;
  const linked = () => {
    if (links) return links;
    const after = new Map<string, Set<string>>(), before = new Map<string, Set<string>>();
    const add = (from: string, to: string) => {
      (after.get(from) ?? after.set(from, new Set()).get(from)!).add(to);
      (before.get(to) ?? before.set(to, new Set()).get(to)!).add(from);
    };
    for (const row of stored.values()) {
      for (const predecessor of ids(row.values[settings.predecessorPropertyId])) add(predecessor, row.id);
      for (const successor of ids(row.values[settings.successorPropertyId])) add(row.id, successor);
    }
    return (links = { after, before });
  };
  const none = new Set<string>();
  const successors = (id: string) => linked().after.get(id) ?? none;
  const predecessors = (id: string) => linked().before.get(id) ?? none;
  const reaches = (from: string, to: string) => {
    const seen = new Set([from]), queue = [from];
    while (queue.length) for (const next of successors(queue.shift()!)) {
      if (next === to) return true;
      if (!seen.has(next)) { seen.add(next); queue.push(next); }
    }
    return from === to;
  };
  // A row this person may not change (one locked) stays, and moves no row past it; an archived one moves, as the server moves it.
  const movable = (row: GraphRow | undefined) => Boolean(row && row.position && !row.lockedForMe);
  const visited = new Set<string>();
  // Where each task the moves reached is now and the task it was moved from, to tell a cycle — the moves come back
  // to a task they came from, which would move again, and then none moves where only overlapping dates move — from
  // two ways meeting at a task.
  const placed = new Map<string, TaskSpan>(), movedFrom = new Map<string, string>();
  const place = (id: string, from: string, span: TaskSpan) => { placed.set(id, span); if (from) movedFrom.set(id, from); };
  const returns = (current: Change, id: string, predecessor: boolean) => {
    const span = placed.get(id);
    if (!span || settings.shiftMode !== "overlap") return false;
    let behind = false;
    for (let step: string | undefined = current.id, seen = new Set<string>(); step && !seen.has(step); step = movedFrom.get(step)) {
      seen.add(step);
      if (step === id) { behind = true; break; }
    }
    return behind && Boolean(predecessor ? shiftedPredecessor(settings, current.before, current.after, span) : shiftedSuccessor(settings, current.before, current.after, span));
  };
  const queue: Change[] = [];
  for (const row of rows) {
    const before = stored.has(row.id) ? taskSpanOf(settings, storedValue(row.id)) : null, after = spanOf(row.id);
    if (after) place(row.id, "", after);
    if (before && after && (startDiffers(before, after) || endDiffers(before, after))) queue.push(change(row.id, before, after));
  }
  // A link the change adds moves the row at its other end, only "when dates overlap" (database_dependency_link_shift.go).
  if (settings.shiftMode === "overlap") {
    const added: { from: string; other: string; otherPrecedes: boolean }[] = [];
    for (const row of rows) {
      if (!stored.has(row.id)) continue; // A row the change makes links as it is made, moving nothing.
      for (const [propertyId, otherPrecedes] of [[settings.predecessorPropertyId, true], [settings.successorPropertyId, false]] as const) {
        // One a step back gives again moves nothing: the dates it moved come back with the step.
        if (!propertyId || !(propertyId in row.values) || row.values[propertyId]?.restored) continue;
        const already = otherPrecedes ? predecessors(row.id) : successors(row.id);
        for (const id of ids(row.values[propertyId])) if (id !== row.id && !already.has(id) && !edited.has(id)) added.push({ from: row.id, other: id, otherPrecedes });
      }
    }
    // A link drawn on a timeline moves its successor, a row the change makes too.
    const made = (id: string) => edited.has(id) && !stored.has(id);
    for (const edge of edges) {
      if (edge.predecessorRowId === edge.successorRowId || edited.has(edge.successorRowId) && !made(edge.successorRowId)) continue;
      if (!successors(edge.predecessorRowId).has(edge.successorRowId)) added.push({ from: edge.predecessorRowId, other: edge.successorRowId, otherPrecedes: false });
    }
    const linkMoved = new Set<string>();
    for (const link of added) {
      if (!(stored.has(link.other) || made(link.other)) || linkMoved.has(link.other)) continue;
      const otherSpan = spanOf(link.other), fromSpan = spanOf(link.from);
      if (!otherSpan || !fromSpan) continue;
      const [predecessor, successor] = link.otherPrecedes ? [link.other, link.from] : [link.from, link.other];
      if (reaches(successor, predecessor)) continue;
      const next = link.otherPrecedes ? shiftedPredecessor(settings, fromSpan, fromSpan, otherSpan) : shiftedSuccessor(settings, fromSpan, fromSpan, otherSpan);
      if (!next) continue;
      linkMoved.add(link.other);
      visited.add(link.other);
      if (!made(link.other) && !movable(stored.get(link.other))) continue;
      moved.set(link.other, taskSpanValues(settings, next, made(link.other) ? (propertyId) => edited.get(link.other)!.values[propertyId]?.value : storedValue(link.other)));
      place(link.other, link.from, next);
      queue.push(onward(settings, change(link.other, otherSpan, next), link.otherPrecedes));
    }
  }
  while (queue.length) {
    const frontier = queue.splice(0, WINDOW);
    const neighbors = frontier.flatMap((current, sequence) => [
      ...current.endChanged ? [...successors(current.id)].map((id) => ({ sequence, id, predecessor: false })) : [],
      ...current.startChanged ? [...predecessors(current.id)].map((id) => ({ sequence, id, predecessor: true })) : [],
    ]).sort((one, other) => one.sequence - other.sequence || (one.id < other.id ? -1 : one.id > other.id ? 1 : 0) || Number(one.predecessor) - Number(other.predecessor));
    for (const neighbor of neighbors) {
      const row = stored.get(neighbor.id);
      const current = frontier[neighbor.sequence];
      if (edited.has(neighbor.id) || visited.has(neighbor.id)) {
        if (returns(current, neighbor.id, neighbor.predecessor)) return new Map<string, Record<string, GraphRowValue>>();
        continue;
      }
      if (!row?.position) continue;
      const dates = taskSpanOf(settings, storedValue(neighbor.id));
      if (!dates) continue;
      const next = neighbor.predecessor ? shiftedPredecessor(settings, current.before, current.after, dates) : shiftedSuccessor(settings, current.before, current.after, dates);
      if (!next) continue;
      visited.add(neighbor.id);
      if (!movable(row)) continue;
      moved.set(neighbor.id, taskSpanValues(settings, next, storedValue(neighbor.id)));
      place(neighbor.id, current.id, next);
      queue.push(onward(settings, change(neighbor.id, dates, next), neighbor.predecessor));
    }
  }
  return moved;
}

// Whether a row's change writes a value a move is read from: a date of the task's, or a side of its links.
const writesTaskValues = (settings: DependencyShiftSettings, row: GraphRow) => [
  settings.datePropertyId, settings.startDatePropertyId, settings.endDatePropertyId, settings.predecessorPropertyId, settings.successorPropertyId,
].some((propertyId) => propertyId !== "" && propertyId in row.values);

/**
 * The rows whose links a change writes where a link may move dates: a row
 * whose Blocked by or Blocking it sets, and the task a link drawn on a
 * timeline goes to.
 */
export const rowsLinkedAnew = (operations: readonly GraphOperation[]) => operations.flatMap((operation) => {
  if (operation.kind === "upsertDependencyEdge") return [operation.dependencyEdge.successorRowId];
  const settings = operation.kind === "upsertRow" ? settingsBySource.get(operation.row.dataSourceId) : undefined;
  return operation.kind === "upsertRow" && settings && [settings.predecessorPropertyId, settings.successorPropertyId]
    .some((propertyId) => propertyId !== "" && propertyId in operation.row.values) ? [operation.row.id] : [];
});

/** The values of the rows a change (`operations`, made on `graph`) moves along their dependencies, by row. */
export function dependencyShiftsOf(graph: ContentGraph, operations: readonly GraphOperation[]) {
  const bySource = new Map<string, { rows: GraphRow[]; edges: { predecessorRowId: string; successorRowId: string }[]; moves: boolean }>();
  const part = (id: string) => bySource.get(id) ?? bySource.set(id, { rows: [], edges: [], moves: false }).get(id)!;
  for (const operation of operations) {
    const settings = operation.kind === "upsertRow" ? settingsBySource.get(operation.row.dataSourceId) : undefined;
    if (operation.kind === "upsertRow" && settings) {
      const source = part(operation.row.dataSourceId);
      source.rows.push(operation.row);
      source.moves ||= writesTaskValues(settings, operation.row);
    }
    if (operation.kind === "upsertDependencyEdge" && settingsBySource.has(operation.dependencyEdge.dataSourceId)) {
      const source = part(operation.dependencyEdge.dataSourceId);
      source.edges.push(operation.dependencyEdge);
      source.moves = true;
    }
  }
  const moved = new Map<string, Record<string, GraphRowValue>>();
  // A change that writes no task's dates or links (a title, a status) moves nothing: the database's rows aren't gone over for it.
  for (const [dataSourceId, { rows, edges }] of [...bySource].filter(([, source]) => source.moves)) {
    const stored = new Map(graph.rows.filter((row) => row.dataSourceId === dataSourceId).map((row) => [row.id, row]));
    for (const [id, values] of sourceShifts(settingsBySource.get(dataSourceId)!, stored, rows, edges)) moved.set(id, values);
  }
  return moved;
}

/** Draws the rows a change moves along their dependencies with it (call it as the change is shown). */
export function showDependencyShifts(graph: ContentGraph, operations: readonly GraphOperation[], setGraph: Dispatch<SetStateAction<ContentGraph>>) {
  if (!settingsBySource.size) return;
  const moved = dependencyShiftsOf(graph, operations);
  if (!moved.size) return;
  setGraph((current) => {
    const shown = new Map<number, GraphRow>();
    current.rows.forEach((row, index) => {
      const values = moved.get(row.id);
      if (values) shown.set(index, { ...row, values: { ...row.values, ...values } });
    });
    return shown.size ? { ...current, rows: replaceItems(current.rows, shown) } : current;
  });
}
