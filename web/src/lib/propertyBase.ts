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
