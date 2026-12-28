import type { DbProperty } from "@/lib/types";

// A formula read by someone its property or that property's database is closed
// to names it by its ID, and its settings say which IDs those are
// (formulaClosedReadsKey in the server's settings_closed_tables.go). Its editor
// shows each as a property its reader can't see, and has nothing against it.

/** The kind of what stands for a closed property, which its values' type is not known by. */
const CLOSED_READ_TYPE = "value_closed";

export type FormulaReadProperties = { props: DbProperty[]; propsByDb: Record<string, DbProperty[]> | undefined };

/** The IDs by which a formula, as it was read, names what is closed to its reader. */
function formulaClosedReads(prop: Pick<DbProperty, "config">): string[] {
  const reads = (prop.config as { formulaClosedReads?: unknown } | undefined)?.formulaClosedReads;
  return Array.isArray(reads) ? reads.filter((id): id is string => typeof id === "string") : [];
}

/**
 * The properties a formula's names are read among, with one called `name` for
 * each closed one it reads, wherever it reads it from: to check and draw the
 * formula by, not to work it out nor to offer.
 */
export function withFormulaClosedReads(
  prop: DbProperty, props: DbProperty[], propsByDb: Record<string, DbProperty[]> | undefined, name: string,
): FormulaReadProperties {
  const reads = formulaClosedReads(prop);
  if (!reads.length) return { props, propsByDb };
  const among = (properties: DbProperty[], databaseId: string) => [...properties, ...reads.filter((id) => !properties.some((property) => property.id === id))
    .map((id) => ({ id, databaseId, name, type: CLOSED_READ_TYPE, config: {}, position: Number.MAX_SAFE_INTEGER }) as unknown as DbProperty)];
  return {
    props: among(props, prop.databaseId),
    propsByDb: propsByDb && Object.fromEntries(Object.entries(propsByDb).map(([databaseId, properties]) => [databaseId, properties && among(properties, databaseId)])),
  };
}
