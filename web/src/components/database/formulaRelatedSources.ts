import type { DbProperty, Page } from "@/lib/types";
import { formulaPropertyReferences, resolveFormulaPropertyReference } from "./formulaCore";
import { databaseClosed, type PropertiesByDatabase } from "@/lib/closedDatabase";
import { valueLeftEmpty } from "@/lib/propertyAccess";
import { unreadableRelationIds, valueAsIds } from "./rollup";
import type { RollupBounds } from "./rollupPolicy";

/**
 * The relations whose pages a formula reads: its own, named by it or by the
 * formulas and rollups of its own database it reads, however deep. Its cell
 * asks for their databases' pages and values as a rollup's asks for its
 * relation's, and shows its wait mark until their properties are known
 * (formulaRelatedReady): worked out without them,
 * prop("Phasen").first().prop("Blended") read as empty and a sum over them
 * as 0 on a page opened alone, where only a rollup asked for its related
 * pages (a pricing table's total read 2.4% of itself there, while its table
 * and an agent read it right).
 */
export function formulaRelations(prop: DbProperty, props: readonly DbProperty[]): DbProperty[] {
  const relations: DbProperty[] = [];
  const seen = new Set<string>();
  const walk = (property: DbProperty) => {
    if (seen.has(property.id)) return;
    seen.add(property.id);
    if (property.type === "relation") {
      relations.push(property);
      return;
    }
    if (property.type === "rollup") {
      const relation = props.find((item) => item.id === property.config?.rollupRelationPropertyId);
      if (relation) walk(relation);
      return;
    }
    if (property.type !== "formula") return;
    for (const name of formulaPropertyReferences(property.config?.formula ?? "")) {
      const found = resolveFormulaPropertyReference(props, name);
      if (found) walk(found);
    }
  };
  walk(prop);
  return relations;
}

const relationTarget = (relation: DbProperty) => relation.config?.relationDatabaseId ?? relation.databaseId;

/** The databases whose pages a formula reads, those its relations point to (formulaRelations). */
export function formulaRelatedSources(prop: DbProperty, props: readonly DbProperty[]): string[] {
  return [...new Set(formulaRelations(prop, props).map(relationTarget).filter((id): id is string => Boolean(id)))];
}

/**
 * Whether a formula's value on a row can be worked out: each relation it
 * reads pages through names none on the row, leads to a database closed to
 * its reader, read as empty (lib/closedDatabase.ts), names a page out of
 * their sight — worked out without it, where a rollup's says it has no
 * access: that database's properties never come, and the wait mark stayed
 * for a guest of the row's page alone —, or leads to a database whose
 * properties are known. One left empty for its reader waits for none.
 */
export function formulaRelatedReady(row: Page, prop: DbProperty, props: readonly DbProperty[], read: {
  propsByDb: NonNullable<PropertiesByDatabase>;
  pagesById: Readonly<Record<string, unknown>>;
  hydrated: ReadonlySet<string>;
  bounds: RollupBounds;
}) {
  return valueLeftEmpty(row, prop.id) || formulaRelations(prop, props).every((relation) => {
    const target = relationTarget(relation);
    if (!target || databaseClosed(read.propsByDb, target) || (read.propsByDb[target]?.length ?? 0) > 0) return true;
    const ids = valueAsIds(row.properties?.[relation.id], read.bounds);
    return ids.length === 0 || unreadableRelationIds(ids, read.pagesById, read.hydrated).length > 0;
  });
}

/** Whether a formula reads a database closed to its reader, itself or through a rollup or another formula it names. */
export function formulaReadsClosed(prop: DbProperty, props: readonly DbProperty[], propsByDb: PropertiesByDatabase): boolean {
  return formulaRelations(prop, props).some((relation) => databaseClosed(propsByDb, relationTarget(relation)));
}
