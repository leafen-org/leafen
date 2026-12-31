import type { ContentGraph, GraphOperation, GraphProperty } from "@/contentGraph";
import { databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { settingsTogether, sortedJson, type HoldsWords } from "@/lib/settingsTogether";
import { wordsTogether } from "../../../shared-web/src/writtenTogether";

// A property written goes with the property as the screen showed it when the
// write was made (its base), and the server changes only what this write
// changed (content_graph_property_merge.go): a name changed elsewhere stays
// through an option added here, and an option added elsewhere through a name
// changed here — another person's, another tab's, an agent's, or one made
// while this screen was offline and sent once back (before, an
// option added offline put back the name another writer had given the
// property). What both changed — its name, a description, a button's words —
// it refuses to a write that joins words, and the screen puts both's together
// over the property as it stands (propertyOver). The base goes only with the
// write: the properties shown never hold it.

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
    return { kind: "upsertProperty", property: base && sortedJson(base) !== sortedJson(written)
      ? { ...property, base: { ...base, joinsWords: true } } : property };
  });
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

/**
 * The property as shown with only what a change made of it (`from` to `to`):
 * its name, place, each setting and each option, as the server merges a
 * write into what it holds (content_graph_property_merge.go). A step of ⌘Z
 * takes back so what it did alone: written whole as it was, a name taken
 * back put back the options someone else had added since. A property given
 * another type since keeps its settings.
 */
export function propertyWithChange(shown: GraphProperty, from: GraphProperty, to: GraphProperty): GraphProperty {
  const now = propertyAsShown(shown), alone = { words: false };
  return {
    ...now,
    name: settingsTogether(from.name, to.name, now.name, alone),
    position: settingsTogether(from.position, to.position, now.position, alone),
    ...(now.type === from.type ? { config: settingsTogether(from.config ?? {}, to.config ?? {}, now.config ?? {}, alone) } : {}),
  };
}

/**
 * A write of a property refused as changed elsewhere since, over the property
 * as it stands: both's words where both wrote, else the write's as before.
 * One this screen reads as the write did has nothing to put together, and
 * goes as the later writer's.
 */
export function propertyOver(write: GraphProperty, held: GraphProperty, properties: readonly GraphProperty[]): GraphProperty {
  const { base } = write, now = { type: held.type, name: held.name, position: held.position, config: held.config };
  if (!base?.joinsWords || base.type !== write.type || held.type !== base.type) return write;
  const { joinsWords: _joins, ...read } = base, holdsWords = propertyHoldsWords(properties);
  if (sortedJson(read) === sortedJson(now)) return { ...write, base: read };
  const settings = ({ name, position, config }: Pick<GraphProperty, "name" | "position" | "config">) => ({ name, position, config: config ?? {} });
  const both = settingsTogether(settings(read), settings(write), settings(now), { words: true, holdsWords });
  return { ...write, ...(write.type === "button" ? buttonOver(both, read, [write, now]) : both), base: { ...now, joinsWords: true } };
}

// A button both gave its first name was called by its property's till then, which each wrote over; its steps' document
// calls it as it shows.
function buttonOver(both: Pick<GraphProperty, "name" | "position" | "config">, read: Pick<GraphProperty, "name" | "config">,
  sides: readonly Pick<GraphProperty, "config">[]) {
  const labels = sides.map(({ config }) => config?.buttonLabelGiven === true ? String(config.buttonLabel ?? "") : null);
  const [mine, theirs] = labels, named = read.config?.buttonLabelGiven !== true && mine && theirs;
  const config = named ? { ...both.config, buttonLabel: wordsTogether(read.name, mine, theirs) } : both.config;
  const steps = config.button as Record<string, unknown> | undefined;
  return { ...both, config: steps ? { ...config, button: { ...steps, label: databaseButtonLabel({ ...both, config }).trim() || steps.label } } : config };
}

/** Whether a step setting one of these properties sets it to words; undefined for one of a database elsewhere. */
export const propertyHoldsWords = (properties: readonly Pick<GraphProperty, "id" | "type">[]): HoldsWords => (propertyId) => {
  const type = properties.find(({ id }) => id === propertyId)?.type;
  return type === undefined ? undefined : type === "title" || type === "rich_text";
};
