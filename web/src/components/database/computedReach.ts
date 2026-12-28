import type { ContentGraph, GraphOperation, GraphProperty } from "@/contentGraph";
import { databaseClosed, type PropertiesByDatabase } from "@/lib/closedDatabase";
import type { DbProperty, Page } from "@/lib/types";
import { formulaPropertyReferences, resolveFormulaPropertyReference } from "./formulaReferences";
import { formulaRelations } from "./formulaRelatedSources";
import { valueAsIds } from "./rollup";
import { rollupShownFunction, type RollupBounds } from "./rollupPolicy";

/** A property as a page's graph, a view or a cell holds it. */
type ReadPart = { id: string; type: string; name: string; config?: { formulaReferenceAliases?: unknown } | null; databaseId?: string; dataSourceId?: string };
type Parts = Readonly<Record<string, readonly ReadPart[] | undefined>>;

const holderOf = (property: ReadPart) => property.databaseId ?? property.dataSourceId ?? "";
const configOf = (property: ReadPart) => (property.config ?? {}) as Record<string, unknown>;

/**
 * The databases a property's value is worked out from, however far, each with
 * the one whose relation leads there: a relation's own, those a rollup goes
 * on through where it rolls up a relation, a rollup or a formula there, and
 * those the properties a formula names read, on the pages of a relation it
 * names too. One whose properties aren't read ends the way through it. The
 * server reads the same ones for a page (databaseComputedReach in
 * database_computed_reach.go).
 */
export function databasesReadBy(property: ReadPart, byDatabase: Parts): ReadonlyMap<string, string> {
  const reached = new Map<string, string>(), done = new Set<string>();
  const follow = (relation: ReadPart) => {
    const holder = holderOf(relation), named = configOf(relation).relationDatabaseId;
    const target = typeof named === "string" && named ? named : holder;
    if (target && target !== holderOf(property) && !reached.has(target)) reached.set(target, holder);
    return target;
  };
  const read = (part: ReadPart) => {
    const holder = holderOf(part), beside = byDatabase[holder] ?? [], config = configOf(part);
    if (done.has(part.id)) return;
    done.add(part.id);
    if (part.type === "relation") follow(part);
    else if (part.type === "rollup") {
      const relation = beside.find(({ id }) => id === config.rollupRelationPropertyId);
      if (relation?.type !== "relation") return;
      const target = (byDatabase[follow(relation)] ?? []).find(({ id }) => id === config.rollupTargetPropertyId);
      if (target && rollupShownFunction(config as DbProperty["config"]) !== "count") read(target);
    } else if (part.type === "formula") {
      const text = String(config.formula || config.expression || ""), names = formulaPropertyReferences(text, true);
      for (const name of names) {
        const named = resolveFormulaPropertyReference(beside, name);
        if (!named) continue;
        read(named);
        if (named.type !== "relation") continue;
        const there = byDatabase[follow(named)] ?? [];
        for (const other of names) {
          const theirs = resolveFormulaPropertyReference(there, other);
          if (theirs) read(theirs);
        }
      }
    }
  };
  read(property);
  return reached;
}

const isComputed = (property: ReadPart) => property.type === "formula" || property.type === "rollup";

const byDatabaseOf = (properties: readonly GraphProperty[]) => {
  const byDatabase: Record<string, GraphProperty[]> = {};
  for (const property of properties) (byDatabase[property.dataSourceId] ??= []).push(property);
  return byDatabase;
};

/**
 * The databases the formulas and rollups a change saves read that the page
 * holds nothing of, and hasn't asked for: those the property read before the
 * change are left out, as the page's read gave what there is of them. A row's
 * own page holds its database's properties in its graph, others' beside it
 * (`related`).
 */
export function databasesAskedBy(graph: ContentGraph, operations: readonly GraphOperation[], related: Parts = {}): string[] {
  const changed = operations.flatMap((operation) => operation.kind === "upsertProperty" && isComputed(operation.property) ? [operation.property] : []);
  if (!changed.length) return [];
  const held = new Set([...graph.dataSources.map(({ id }) => id), ...Object.keys(related).filter((id) => related[id]?.length)]);
  const saved = new Map(changed.map((property) => [property.id, property]));
  const before = { ...related, ...byDatabaseOf(graph.properties) };
  const after = { ...related, ...byDatabaseOf([...graph.properties.filter(({ id }) => !saved.has(id)), ...changed]) };
  return [...new Set(changed.flatMap((property) => {
    const known = graph.properties.find(({ id }) => id === property.id), read = known ? databasesReadBy(known, before) : undefined;
    return [...databasesReadBy(property, after).keys()].filter((id) => !held.has(id) && !read?.has(id));
  }))];
}

/** The databases the formulas and rollups among `properties` read that a page holds nothing of. */
export function databasesMissing(properties: readonly ReadPart[], byDatabase: NonNullable<PropertiesByDatabase>): string[] {
  const parts = byDatabase as Parts;
  return [...new Set(properties.filter(isComputed).flatMap((property) => [...databasesReadBy(property, parts).keys()]))]
    .filter((id) => !parts[id]?.length && !databaseClosed(byDatabase, id));
}

/**
 * Whether a formula or rollup on a page is worked out from a database still
 * on its way (lib/databasesComing.ts): it shows its wait mark, as a value
 * worked out without that database reads as a true 0 or nothing. A page
 * whose relations it reads name none waits for nothing.
 */
export function computedWaits(row: Page, property: DbProperty, byDatabase: NonNullable<PropertiesByDatabase>, coming: ReadonlySet<string>, bounds: RollupBounds): boolean {
  if (!coming.size || !isComputed(property)) return false;
  const parts = byDatabase as Parts;
  if (![...databasesReadBy(property, parts).keys()].some((id) => coming.has(id) && !parts[id]?.length && !databaseClosed(byDatabase, id))) return false;
  return formulaRelations(property, (parts[property.databaseId] ?? []) as readonly DbProperty[])
    .some((relation) => valueAsIds(row.properties?.[relation.id], bounds).length > 0);
}
