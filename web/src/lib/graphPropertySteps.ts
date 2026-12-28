import { compareGraphOrder, type ContentGraph, type GraphOperation, type GraphProperty, type GraphRow } from "@/contentGraph";
import { withPropertyBases } from "@/lib/propertyBase";

/**
 * The properties a write makes that are each a step of the page's ⌘Z, the
 * step taking the property away again: those new to the graph it was made
 * on. A property made with its own new source — a source added and its
 * title — comes and goes with that source and is no step of its own: adding
 * a source is no step, and its title can't be taken away alone.
 */
export function propertiesMadeAsSteps(graph: ContentGraph, operations: readonly GraphOperation[]): string[] {
  const newSources = new Set(operations.flatMap((operation) => operation.kind === "upsertDataSource"
    && !graph.dataSources.some(({ id }) => id === operation.dataSource.id) ? [operation.dataSource.id] : []));
  return operations.flatMap((operation) => operation.kind === "upsertProperty" && !newSources.has(operation.property.dataSourceId)
    && !graph.properties.some(({ id }) => id === operation.property.id) ? [operation.property.id] : []);
}

/** The properties a write changed beside those it made: as they were (`before`) and as it wrote them (`after`). */
export type PropertiesChangedAlongside = Readonly<{ before: readonly GraphProperty[]; after: readonly GraphProperty[] }>;

/**
 * What a write that makes a property changes in the properties already there
 * — a copy's neighbours given their places in the pages' order, when the
 * database had none, so the copy sits right after its source. They belong to
 * the making: the one ⌘Z that takes the copy away puts them back as they
 * were, and ⌘⇧Z writes them again with it, so a duplicate is a single step.
 */
export function propertiesChangedAlongside(graph: Pick<ContentGraph, "properties">, operations: readonly GraphOperation[]): PropertiesChangedAlongside {
  const after = operations.flatMap((operation) => operation.kind === "upsertProperty"
    && graph.properties.some(({ id }) => id === operation.property.id) ? [operation.property] : []);
  return { before: after.flatMap((next) => graph.properties.filter(({ id }) => id === next.id)), after };
}

/**
 * `properties` shown at once and written: the step putting a write's
 * neighbours back, or again. They go from what the step found (`from`), so
 * the server keeps what someone else changed in them since (lib/propertyBase.ts).
 */
export function putPropertiesBack(
  properties: readonly GraphProperty[],
  from: readonly GraphProperty[],
  show: (update: (graph: ContentGraph) => ContentGraph) => void,
  write: (operations: GraphOperation[]) => Promise<boolean>,
): Promise<boolean> | true {
  if (!properties.length) return true;
  show((graph) => ({ ...graph, properties: graph.properties.map((property) => properties.find(({ id }) => id === property.id) ?? property) }));
  return write(withPropertyBases({ properties: [...from] }, properties.map((property) => ({ kind: "upsertProperty", property }))));
}

/** Properties as the page showed them, with the cells it showed under them, by row. */
export type PropertiesKept = Readonly<{ properties: readonly GraphProperty[]; cells: ReadonlyMap<string, GraphRow["values"]> }>;

/**
 * The properties with their cells as the page shows them now, kept as they
 * leave it or take another type: the step that brings them back draws them
 * at its press, the server told behind it.
 */
export function propertiesKept(graph: Pick<ContentGraph, "properties" | "rows">, ids: readonly string[]): PropertiesKept {
  const properties = graph.properties.filter(({ id }) => ids.includes(id)), cells = new Map<string, GraphRow["values"]>();
  if (properties.length) for (const row of graph.rows) {
    let held: GraphRow["values"] | undefined;
    for (const { id } of properties) if (row.values[id]) (held ??= {})[id] = row.values[id];
    if (held) cells.set(row.id, held);
  }
  return { properties, cells };
}

/** The page with the properties and their cells as they were kept, those gone back in their places. */
export function withPropertiesKept(graph: ContentGraph, { properties, cells }: PropertiesKept): ContentGraph {
  if (!properties.length) return graph;
  const kept = new Map(properties.map((property) => [property.id, property]));
  const gone = properties.filter(({ id }) => !graph.properties.some((property) => property.id === id));
  const shown = graph.properties.map((property) => kept.get(property.id) ?? property);
  return {
    ...graph,
    properties: gone.length ? [...shown, ...gone].sort(compareGraphOrder) : shown,
    rows: graph.rows.map((row) => {
      const held = cells.get(row.id);
      if (properties.every(({ id }) => row.values[id] === held?.[id])) return row;
      const values = { ...row.values };
      for (const { id } of properties) if (held?.[id]) values[id] = held[id]; else delete values[id];
      return { ...row, values };
    }),
  };
}
