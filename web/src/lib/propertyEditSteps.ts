import type { ContentGraph, GraphProperty } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { propertyAsShown, propertyWithChange } from "@/lib/propertyBase";

/** Properties a write changed the name or settings of, as they were and as it left them. */
export type PropertyEditStep = { key: string; before: readonly GraphProperty[]; after: readonly GraphProperty[] };

/** Puts such a change in the page's ⌘Z history as it is sent; what it gives takes it out again, the server having refused it. */
export type RecordProperties = (step: PropertyEditStep) => (() => void) | void;

/**
 * Records what a write of `written` edits of the properties shown: a name or
 * a setting, an option added or given a color. One it makes takes the write's
 * edits beside it into its own step, and one it gives another type is a step
 * where the write is sent (components/product/propertySteps.ts).
 */
export function recordPropertiesEdited(record: RecordProperties | undefined, graph: Pick<ContentGraph, "properties">, written: readonly GraphProperty[]) {
  const shown = new Map(graph.properties.map((property) => [property.id, property]));
  if (!record || written.some(({ id }) => !shown.has(id))) return undefined;
  const after = written.filter((next) => {
    const was = shown.get(next.id)!;
    return was.type === next.type && JSON.stringify(was) !== JSON.stringify(propertyAsShown(next));
  });
  return after.length ? record({
    key: `property-edit/${after.map(({ id }) => id).join(",")}/${newId()}`, before: after.map(({ id }) => shown.get(id)!), after,
  }) ?? undefined : undefined;
}

/** The properties as shown with only what the step changed gone back, or come again; one deleted since is left out. */
export function propertiesStepped(shown: readonly GraphProperty[], from: readonly GraphProperty[], to: readonly GraphProperty[]): GraphProperty[] {
  return to.flatMap((next) => {
    const was = from.find(({ id }) => id === next.id), now = shown.find(({ id }) => id === next.id);
    return was && now ? [propertyWithChange(now, was, next)] : [];
  });
}
