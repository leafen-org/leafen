import { orderViewProperties } from "@/components/database/viewPropertyOrder";
import { compareGraphOrder, type GraphProperty } from "@/contentGraph";

/**
 * A setting of a view that names many things — its columns' order, those it
 * hides, a width or a calculation for each, its groups — changed by a step
 * of the page's ⌘Z: only what the step changed in it goes back or comes
 * again (graphViewSteps.ts viewWithChange), and what was put in it since
 * stays. A column copied, inserted or added writes its place in the view
 * with its own making, no step of its own: taken back whole, a column
 * hidden, dragged or resized before it took that place along, and ⌘⇧Z
 * twice brought the copy back last in the table, at the first width.
 */

type Setting = unknown;
type Named = Readonly<Record<string, unknown>>;

const same = (left: Setting, right: Setting) => JSON.stringify(left) === JSON.stringify(right);
const isNamed = (value: Setting): value is Named => typeof value === "object" && value !== null && !Array.isArray(value);
const isList = (value: Setting): value is string[] => Array.isArray(value) && value.every((id) => typeof id === "string") && new Set(value).size === value.length;

/** Settings holding a value for each property they name. */
const BY_PROPERTY = new Set(["propertyWidths", "calculations", "tableCalculations"]);
/** Lists that name nothing when the view has none. */
const NONE_IS_EMPTY = new Set(["hiddenProperties", "wrappedColumns", "statusCheckboxColumns", "hiddenGroups", "hiddenGroupCounts", "pinnedGroups"]);
/** Lists and values of properties: one gone since — a copy taken back — stands in them for the ⌘⇧Z that brings it back, and counts for nothing. */
const OF_PROPERTIES = new Set([...BY_PROPERTY, "propertyOrder", "hiddenProperties", "visibleProperties", "wrappedColumns", "statusCheckboxColumns"]);

/** The setting `key` as shown, with what differs from `from` to `to` as `to` has it. */
export function viewSettingWithChange(key: string, shown: Setting, from: Setting, to: Setting, properties: readonly GraphProperty[]): Setting {
  if (same(shown, from) || same(shown, to)) return to;
  const standing = OF_PROPERTIES.has(key) ? new Set(properties.map(({ id }) => id)) : null;
  // A setting the view didn't have is left out again, unless it now names something else.
  const orNone = <Value>(value: Value, names: readonly string[]) => to === undefined && !names.some((id) => !standing || standing.has(id)) ? undefined : value;
  if (BY_PROPERTY.has(key)) {
    const [now, was, next] = [shown, from, to].map((value) => value ?? {});
    if (!isNamed(now) || !isNamed(was) || !isNamed(next)) return to;
    const changed = { ...now };
    for (const id of new Set([...Object.keys(was), ...Object.keys(next)])) {
      if (same(was[id], next[id])) continue;
      if (next[id] === undefined) delete changed[id];
      else changed[id] = next[id];
    }
    return orNone(changed, Object.keys(changed));
  }
  if (key === "propertyOrder") {
    // With no order kept a view shows its title first and the rest by name.
    const unkept = orderViewProperties([...properties].sort(compareGraphOrder)).map(({ id }) => id);
    const listed = (value: Setting, other: Setting) => value === undefined && isList(other) ? unkept.filter((id) => other.includes(id)) : value;
    const now = listed(shown, from ?? to), was = listed(from, to), next = listed(to, from);
    if (!isList(now) || !isList(was) || !isList(next)) return to;
    const changed = listWithChange(now, was, next);
    return orNone(changed, changed.filter((id) => !next.includes(id)));
  }
  const [now, was, next] = [shown, from, to].map((value) => value === undefined && NONE_IS_EMPTY.has(key) ? [] : value);
  if (!isList(now) || !isList(was) || !isList(next)) return to;
  const changed = listWithChange(now, was, next);
  return orNone(changed, changed);
}

/**
 * The list as shown with what differs from `from` to `to`: one taken out
 * leaves it, and one put in or moved goes after the one before it in `to`
 * that wasn't moved, past what was put there since, or first with none
 * before it. A list that shows them as `to` does stays as it is.
 */
export function listWithChange(shown: readonly string[], from: readonly string[], to: readonly string[]): string[] {
  const named = new Set([...from, ...to]), left = leftInOrder(from, to), standing = new Set(shown.filter((id) => left.has(id)));
  if (same(shown.filter((id) => named.has(id)), to)) return [...shown];
  const put = new Map<string, string[]>();
  let after = "";
  for (const id of to) {
    if (standing.has(id)) after = id;
    else if (!left.has(id)) put.set(after, [...put.get(after) ?? [], id]);
  }
  const next = [...put.get("") ?? []];
  let waiting: string[] = [];
  for (const id of shown) {
    if (named.has(id) && !standing.has(id)) continue;
    if (standing.has(id)) {
      next.push(...waiting);
      waiting = put.get(id) ?? [];
    }
    next.push(id);
  }
  return [...next, ...waiting];
}

/** Those of `from` that `to` has in the order they had: the longest run of them. */
function leftInOrder(from: readonly string[], to: readonly string[]): Set<string> {
  const places = new Map(from.map((id, index) => [id, index])), run: { id: string; place: number; before: number }[] = [], ends: number[] = [];
  for (const id of to) {
    const place = places.get(id);
    if (place === undefined) continue;
    let low = 0, high = ends.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (run[ends[middle]].place < place) low = middle + 1;
      else high = middle;
    }
    run.push({ id, place, before: low ? ends[low - 1] : -1 });
    ends[low] = run.length - 1;
  }
  const left = new Set<string>();
  for (let at = ends.at(-1) ?? -1; at >= 0; at = run[at].before) left.add(run[at].id);
  return left;
}
