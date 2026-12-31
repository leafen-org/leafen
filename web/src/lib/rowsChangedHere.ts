import type { Dispatch, SetStateAction } from "react";
import type { ContentGraph, GraphRow } from "@/contentGraph";
import { withSavedLeftEmpty } from "@/lib/computedLeftEmpty";
import { noteRowDrawnHere, noteRowGoneHere } from "@/lib/rowsGoneHere";
import { sameCell } from "@/lib/valueSteps";

/*
 * The rows this person changed here a moment ago: a value written, a row
 * made, moved, sent to the trash or brought back, and any of these taken back
 * with ⌘Z. Where a table's lines move, what is chosen in it goes by whose
 * hand moved them (linesMoved.ts): a change of one's own leaves the choice on
 * the line it stood on, everyone else's — another person's, another tab's, an
 * agent's, an automation's — leaves it on its row, so the next key never acts
 * on a row that came under it unasked.
 */

// How long after a change its rows may still be placed for it: a long table
// sorts them behind the press that wrote them (useDeferredPlacing).
const PLACED_MS = 3000;
// A view's order set here (its sorts, its own order) places every row at once,
// which no row tells from a change of someone else's: a short while only.
const ARRANGED_MS = 1000;

// Each row with when it was changed and the values it was left with: null
// where it went, undefined where they aren't known.
const changed = new Map<string, { at: number; values: GraphRow["values"] | null | undefined }>();
let arranged = -Infinity;

function note(rowId: string, values: GraphRow["values"] | null | undefined) {
  const at = performance.now();
  // The oldest come first, each set anew as it is changed again.
  for (const [id, kept] of changed) {
    if (at - kept.at <= PLACED_MS) break;
    changed.delete(id);
  }
  changed.delete(rowId);
  changed.set(rowId, { at, values });
  if (values === null) noteRowGoneHere(rowId);
  else noteRowDrawnHere(rowId);
}

/** Notes the rows a change made here left otherwise than they were: those it changed or made, and those it took away. */
export function noteRowsChangedHere(before: readonly GraphRow[], after: readonly GraphRow[]) {
  if (before === after) return;
  let start = 0, endBefore = before.length, endAfter = after.length;
  while (start < endBefore && start < endAfter && before[start] === after[start]) start += 1;
  while (endBefore > start && endAfter > start && before[endBefore - 1] === after[endAfter - 1]) { endBefore -= 1; endAfter -= 1; }
  const were = new Map<string, GraphRow>();
  for (let index = start; index < endBefore; index += 1) were.set(before[index].id, before[index]);
  for (let index = start; index < endAfter; index += 1) {
    const row = after[index];
    if (were.get(row.id) !== row) note(row.id, row.values);
    were.delete(row.id);
  }
  for (const rowId of were.keys()) note(rowId, null);
}

/** Notes a row changed here whose values its table works out elsewhere ("내 작업"'s tasks). */
export function noteRowChangedHere(rowId: string) {
  note(rowId, undefined);
}

/** A row whose typing ended, which its view places only then (rowTypedIn.ts): changed now, as its last letter left it. */
export function noteRowTypedHere(rowId: string) {
  const kept = changed.get(rowId);
  note(rowId, kept ? kept.values : undefined);
}

// What orders a view's rows, of its settings.
const ARRANGES = ["sorts", "filterGroup", "filters", "filterConjunction", "quickFilters", "rowOrder", "groupBy"] as const;

function viewsArranged(before: ContentGraph["views"], after: ContentGraph["views"]) {
  if (before === after) return false;
  const were = new Map(before.map((view) => [view.id, view]));
  return after.some((view) => {
    const was = were.get(view.id);
    return was !== undefined && was !== view && ARRANGES.some((key) => {
      const left = (was.config as Record<string, unknown>)[key], right = (view.config as Record<string, unknown>)[key];
      return left !== right && JSON.stringify(left) !== JSON.stringify(right);
    });
  });
}

/** The graph's setter for what this person does here, noting what each change leaves otherwise; reads of the page keep their own. */
export function changingHere(setGraph: Dispatch<SetStateAction<ContentGraph>>): Dispatch<SetStateAction<ContentGraph>> {
  return (next) => setGraph((current) => {
    const after = typeof next === "function" ? next(current) : next;
    noteRowsChangedHere(current.rows, after.rows);
    if (viewsArranged(current.views, after.views)) arranged = performance.now();
    return withSavedLeftEmpty(current, after);
  });
}

// Leafen's own values, which the server writes again as it takes a change.
const WORKED_OUT = new Set(["created_time", "last_edited_time", "created_by", "last_edited_by", "last_visited_time", "rollup", "formula", "unique_id", "button"]);

function asLeft(left: GraphRow["values"], now: GraphRow["values"]) {
  if (left === now) return true;
  for (const key of new Set([...Object.keys(left), ...Object.keys(now)])) {
    if (!WORKED_OUT.has(left[key]?.type ?? now[key]?.type ?? "") && !sameCell(left[key], now[key])) return false;
  }
  return true;
}

/**
 * Whether the row was changed here a moment ago and stands as that left it.
 * `now` finds the row as its source holds it, none where it holds it no more;
 * where it is not given, the row's being changed here is enough. It is asked
 * only of a row changed here: a table's lines compared after a large trash or
 * paste looked every other row up through all the table's rows. A value
 * written here that has an automation write another of the row's is not how
 * this person left it: the row then moved by the automation's hand.
 */
export function rowChangedHere(rowId: string, now?: () => GraphRow | undefined): boolean {
  const kept = changed.get(rowId);
  if (!kept || performance.now() - kept.at > PLACED_MS) return false;
  if (!now || kept.values === undefined) return true;
  const row = now();
  return kept.values === null ? !row : Boolean(row) && asLeft(kept.values, row!.values);
}

/** When this person last set a view's order here, where that may still be placing its rows; else none. */
export function viewArrangedHere(): number | null {
  return performance.now() - arranged <= ARRANGED_MS ? arranged : null;
}
