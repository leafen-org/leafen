import type { ContentGraph, GraphOperation, GraphProperty } from "@/contentGraph";

// A property written goes with the property as the screen showed it when the
// write was made (its base), and the server changes only what this write
// changed (content_graph_property_merge.go): a name changed elsewhere stays
// through an option added here, and an option added elsewhere through a name
// changed here — another person's, another tab's, an agent's, or one made
// while this screen was offline and sent once back (before, an
// option added offline put back the name another writer had given the
// property). The base goes only with the write: the properties shown never
// hold it.

/**
 * The change's properties, each the screen shows going with it as shown: its
 * base. One the screen already shows as written goes whole, as before: a base
 * that is the write itself would tell the server nothing was changed.
 */
export function withPropertyBases(graph: Pick<ContentGraph, "properties">, operations: readonly GraphOperation[]): GraphOperation[] {
  return operations.map((operation) => {
    if (operation.kind !== "upsertProperty") return operation;
    const property = propertyAsShown(operation.property);
    const shown = graph.properties.find(({ id }) => id === property.id);
    const base = shown && { type: shown.type, name: shown.name, position: shown.position, config: shown.config };
    const written = { type: property.type, name: property.name, position: property.position, config: property.config };
    return { kind: "upsertProperty", property: base && sortedJson(base) !== sortedJson(written) ? { ...property, base } : property };
  });
}

// A value's JSON with each object's keys in order, as the server compares them.
function sortedJson(value: unknown): string {
  return JSON.stringify(value, (_key, held: unknown) => held && typeof held === "object" && !Array.isArray(held)
    ? Object.fromEntries(Object.entries(held as Record<string, unknown>).sort(([left], [right]) => (left < right ? -1 : left > right ? 1 : 0)))
    : held);
}

/** A property as the graph shows it: without the base its write carried. */
export function propertyAsShown(property: GraphProperty): GraphProperty {
  if (!("base" in property)) return property;
  const { base: _base, ...shown } = property;
  return shown;
}

/** Two writes of one property waiting together: the later one, from what the first one's writer saw. */
export function propertyWritesJoined(previous: GraphProperty, next: GraphProperty): GraphProperty {
  const joined = propertyAsShown(next);
  return previous.base ? { ...joined, base: previous.base } : joined;
}

// A setting or option a side doesn't have.
const absent = Symbol("absent");
const equal = (left: unknown, right: unknown) => left === absent || right === absent ? left === right : sortedJson(left) === sortedJson(right);
const objectOf = (value: unknown) => value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
const under = (values: Record<string, unknown>, key: string) => values[key] === undefined ? absent : values[key];

/**
 * The property as shown with only what a change made of it (`from` to `to`):
 * its name, place, each setting and each option, as the server merges a
 * write into what it holds (content_graph_property_merge.go). A step of ⌘Z
 * takes back so what it did alone: written whole as it was, a name taken
 * back put back the options someone else had added since. A property given
 * another type since keeps its settings.
 */
export function propertyWithChange(shown: GraphProperty, from: GraphProperty, to: GraphProperty): GraphProperty {
  const now = propertyAsShown(shown);
  return {
    ...now,
    name: merged(from.name, to.name, now.name) as string,
    position: merged(from.position, to.position, now.position) as string,
    ...(now.type === from.type ? { config: merged(from.config ?? {}, to.config ?? {}, now.config ?? {}) as GraphProperty["config"] } : {}),
  };
}

function merged(from: unknown, to: unknown, shown: unknown): unknown {
  if (equal(from, to)) return shown;
  if (equal(shown, from) || equal(shown, to)) return to;
  const [was, next, now] = [objectOf(from), objectOf(to), objectOf(shown)];
  if (was && next && now) {
    return Object.fromEntries([...new Set([...Object.keys(was), ...Object.keys(next), ...Object.keys(now)])].flatMap((key) => {
      const value = merged(under(was, key), under(next, key), under(now, key));
      return value === absent ? [] : [[key, value]];
    }));
  }
  return Array.isArray(from) && Array.isArray(to) && Array.isArray(shown) ? mergedOptions(from, to, shown) ?? to : to;
}

/** Options by ID, in the change's order where it moved them, else in the order shown; null for a list of anything else. */
function mergedOptions(from: readonly unknown[], to: readonly unknown[], shown: readonly unknown[]): unknown[] | null {
  const keyed = (list: readonly unknown[]) => {
    const items = new Map(list.map((item) => [typeof item === "string" ? item : objectOf(item)?.id, item] as const));
    return items.size === list.length && [...items.keys()].every((key) => typeof key === "string" && key) ? items as Map<string, unknown> : null;
  };
  const was = keyed(from), next = keyed(to), now = keyed(shown);
  if (!was || !next || !now) return null;
  const common = (list: Map<string, unknown>, other: Map<string, unknown>) => [...list.keys()].filter((key) => other.has(key)).join("\n");
  const first = common(was, next) === common(next, was) ? now : next;
  return [...new Set([...first.keys(), ...next.keys(), ...now.keys()])].flatMap((key) => {
    if (was.has(key) && !(next.has(key) && now.has(key))) return [];
    if (next.has(key) && now.has(key)) return [merged(was.has(key) ? was.get(key) : absent, next.get(key), now.get(key))];
    return [next.has(key) ? next.get(key) : now.get(key)];
  });
}
