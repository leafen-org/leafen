import type { ContentGraph, GraphProperty, GraphRow } from "@/contentGraph";
import { propertiesReadBy } from "@/components/database/computedReach";
import { propertyValuesClosed } from "@/lib/propertyAccess";

/*
 * The formulas and rollups the server leaves empty for reading what their
 * reader may not see (valueLeftEmpty), where a page's rows say it of settings
 * and rows since changed: a formula saved here or by someone else, and a row
 * made here, which no read has said it of yet. Worked out meanwhile from the
 * values the reader was given, they stood at another number than there is
 * until the page was next read whole.
 */

const isComputed = ({ type }: GraphProperty) => type === "formula" || type === "rollup";

/** What a formula or rollup is worked out by, of its settings. */
const workedOutBy = ({ type, config = {} }: GraphProperty) => JSON.stringify([type, config.formula || config.expression,
  config.rollupRelationPropertyId, config.rollupTargetPropertyId, config.rollupFunction]);

/** Whether the rules keep some value of the page's databases from its reader, so what is saved here may read one. */
export function rulesKeepSome({ dataSources, properties }: Pick<ContentGraph, "dataSources" | "properties">): boolean {
  const managed = new Set(dataSources.flatMap((source) => source.manageAccess ? [source.id] : []));
  return properties.some((property) => property.access && (property.access.leavesEmpty || propertyValuesClosed(property).valuesClosed
    || property.access.variesByPerson && !managed.has(property.dataSourceId)));
}

/** `row` with the formulas and rollups of its database among `properties` empty on it too. */
export function leftEmptyOn<Row extends Pick<GraphRow, "dataSourceId" | "emptyValues">>(row: Row, properties: readonly GraphProperty[]): Row {
  const left = properties.flatMap(({ dataSourceId, id }) => dataSourceId === row.dataSourceId && !row.emptyValues?.includes(id) ? [id] : []);
  return left.length ? { ...row, emptyValues: [...row.emptyValues ?? [], ...left] } : row;
}

/** The formulas and rollups the server leaves empty wherever a row doesn't say otherwise, as on one made here. */
export const propertiesLeftEmpty = (properties: readonly GraphProperty[]) => properties.filter(({ access }) => access?.leavesEmpty);

/**
 * `after` with the formulas and rollups a change made here has worked out
 * otherwise, and those that read them, empty on every row until the page is
 * read again, for a reader the rules keep values from: which of them read a
 * hidden one now, only the server says.
 */
export function withSavedLeftEmpty(before: ContentGraph, after: ContentGraph): ContentGraph {
  if (before.properties === after.properties || !rulesKeepSome(after)) return after;
  const known = new Map(before.properties.map((property) => [property.id, property]));
  const saved = new Set(after.properties.flatMap((property) => {
    const was = known.get(property.id);
    return isComputed(property) && was !== property && (!was || workedOutBy(was) !== workedOutBy(property)) ? [property.id] : [];
  }));
  if (!saved.size) return after;
  const byDatabase: Record<string, GraphProperty[]> = {};
  for (const property of after.properties) (byDatabase[property.dataSourceId] ??= []).push(property);
  const left = after.properties.filter((property) => isComputed(property) && [...propertiesReadBy(property, byDatabase)].some((id) => saved.has(id)));
  return { ...after, rows: after.rows.map((row) => leftEmptyOn(row, left)) };
}

/** Whether the formulas and rollups among `read` are left empty otherwise than as `shown`, which the rows shown don't say. */
export function computedLeftOtherwise(shown: Pick<ContentGraph, "dataSources" | "properties">, read: readonly GraphProperty[]): boolean {
  const held = new Map(shown.properties.map((property) => [property.id, property]));
  const managed = new Set(shown.dataSources.flatMap((source) => source.manageAccess ? [source.id] : []));
  return read.some((property) => {
    const was = held.get(property.id);
    if (!isComputed(property) || !was?.access && !property.access) return false;
    return Boolean(was?.access?.leavesEmpty) !== Boolean(property.access?.leavesEmpty)
      || Boolean(was?.access?.variesByPerson || property.access?.variesByPerson) && !managed.has(property.dataSourceId)
        && (!was || workedOutBy(was) !== workedOutBy(property));
  });
}

/** This page's own rows and properties, kept as they stand here, with what the fresh read of the page says of the values left empty in them. */
export function withLeftEmptyAsRead(kept: Pick<ContentGraph, "properties" | "rows">, fresh: Pick<ContentGraph, "properties" | "rows">): Pick<ContentGraph, "properties" | "rows"> {
  const says = ({ access }: GraphProperty) => access?.leavesEmpty || access?.variesByPerson;
  if (![...kept.properties, ...fresh.properties].some((property) => isComputed(property) && says(property))) return kept;
  const access = new Map(fresh.properties.map((property) => [property.id, property.access])), empty = new Map(fresh.rows.map((row) => [row.id, row.emptyValues]));
  return {
    properties: kept.properties.map((property) => isComputed(property) && access.has(property.id) ? { ...property, access: access.get(property.id) } : property),
    rows: kept.rows.map((row) => empty.has(row.id) && String(row.emptyValues ?? "") !== String(empty.get(row.id) ?? "") ? { ...row, emptyValues: empty.get(row.id) } : row),
  };
}
