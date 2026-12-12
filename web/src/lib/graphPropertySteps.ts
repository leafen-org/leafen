import type { ContentGraph, GraphOperation, GraphProperty } from "@/contentGraph";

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

/** `properties` shown at once and written: the step putting a write's neighbours back, or again. */
export function putPropertiesBack(
  properties: readonly GraphProperty[] | undefined,
  show: (update: (graph: ContentGraph) => ContentGraph) => void,
  write: (operations: GraphOperation[]) => Promise<boolean>,
): Promise<boolean> | true {
  if (!properties?.length) return true;
  show((graph) => ({ ...graph, properties: graph.properties.map((property) => properties.find(({ id }) => id === property.id) ?? property) }));
  return write(properties.map((property) => ({ kind: "upsertProperty", property })));
}
