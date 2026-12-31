import { lookupOver } from "@/lib/keptLookup";
import { valueLeftEmpty } from "@/lib/propertyAccess";
import type { RelatedPagesAlone } from "@/lib/relatedPagesAlone";
import type { DbProperty, Page } from "@/lib/types";

/**
 * What stands for the properties of a database closed to its reader, among
 * those of the databases a view or a row's page reads its values with
 * (propsByDb): what a formula, a rollup, a filter, a sort and a chart are all
 * worked out from. By it a closed database is told from one whose properties
 * are still on their way. It is this list itself, so whatever copies the
 * lists keeps it as it is (propertiesOwnCopy).
 *
 * A rollup through a relation to one has no value — neither a count nor what
 * the pages of it shared with its reader by themselves hold, which would read
 * as the value of all of them — and says why beside its name. A formula reads
 * such a relation as empty, and its column says so. The server answers alike
 * (rollsUpUnread in database_rollup_setup.go).
 */
export const CLOSED_DATABASE = Object.freeze([]) as unknown as DbProperty[];

/** The properties of the databases read, by database, or a way to read them. */
export type PropertiesByDatabase = Readonly<Record<string, readonly RollupPart[] | undefined>> | undefined;
type RollupPart = { id: string; type: string; config?: unknown; databaseId?: string; dataSourceId?: string };

export function databaseClosed(propsByDb: PropertiesByDatabase, dataSourceId: string | undefined): boolean {
  return Boolean(dataSourceId) && propsByDb?.[dataSourceId!] === CLOSED_DATABASE;
}

/** The databases' properties with those of the ones closed to the reader. */
export function withClosedDatabases<P extends Readonly<Record<string, unknown>>>(propertiesByDatabase: P, closed: Iterable<string> | undefined): P {
  const ids = closed ? [...closed] : [];
  return ids.length ? { ...propertiesByDatabase, ...Object.fromEntries(ids.map((id) => [id, CLOSED_DATABASE])) } : propertiesByDatabase;
}

/** A view's pages and properties with what the databases closed to its reader give them alone (lib/relatedPagesAlone.ts). */
export function withPagesAlone<Read extends { pagesById: Readonly<Record<string, Page | undefined>>; propertiesByDatabase: Readonly<Record<string, unknown>> }>(
  read: Read, alone: RelatedPagesAlone | undefined): Read {
  return alone ? { ...read, pagesById: lookupOver(read.pagesById, alone.pages), propertiesByDatabase: withClosedDatabases(read.propertiesByDatabase, alone.closed) } : read;
}

/** A database's properties in a list of their own, the closed database's kept as it is. */
export const propertiesOwnCopy = (properties: readonly DbProperty[]): DbProperty[] => properties === CLOSED_DATABASE ? CLOSED_DATABASE : [...properties];

const configOf = (property: RollupPart) => (property.config ?? {}) as { relationDatabaseId?: unknown; rollupRelationPropertyId?: unknown; rollupTargetPropertyId?: unknown };
const holderOf = (property: RollupPart) => property.databaseId ?? property.dataSourceId ?? "";

/** The database a relation leads to, its own where it names none. */
export function relationLeadsTo(relation: RollupPart): string {
  const target = configOf(relation).relationDatabaseId;
  return typeof target === "string" && target ? target : holderOf(relation);
}

/**
 * The databases a rollup goes through, as far as their properties are read:
 * the one its relation leads to and, where it rolls up a relation or another
 * rollup there, that one's, however far.
 */
export function rollupLeadsThrough(rollup: RollupPart, propsByDb: PropertiesByDatabase, own: readonly RollupPart[] = propsByDb?.[holderOf(rollup)] ?? []): string[] {
  const through: string[] = [], seen = new Set<string>();
  let current: RollupPart | undefined = rollup, holder = own;
  while (current && !seen.has(current.id)) {
    seen.add(current.id);
    const config = configOf(current);
    const relation: RollupPart | undefined = current.type === "relation" ? current
      : current.type === "rollup" ? holder.find((property) => property.id === config.rollupRelationPropertyId) : undefined;
    if (!relation) break;
    const target = relationLeadsTo(relation);
    through.push(target);
    holder = propsByDb?.[target] ?? [];
    current = current.type === "rollup" ? holder.find((property) => property.id === config.rollupTargetPropertyId) : undefined;
  }
  return through;
}

/** Whether a rollup has no value for its reader: it goes through a database closed to them or, on `row`, reads a value the rules hide (valueLeftEmpty). */
export function rollupClosed(rollup: RollupPart, propsByDb: PropertiesByDatabase, own?: readonly RollupPart[], row?: Pick<Page, "emptyValues">): boolean {
  return Boolean(row && valueLeftEmpty(row, rollup.id)) || rollupLeadsThrough(rollup, propsByDb, own).some((id) => databaseClosed(propsByDb, id));
}
