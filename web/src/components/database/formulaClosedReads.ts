import { valueLeftEmpty } from "@/lib/propertyAccess";
import type { DbProperty, Page } from "@/lib/types";
import { formulaPageField, resolveFormulaPropertyReference } from "./formulaReferences";
import { tokenizeFormula } from "./formulaSyntax";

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

type ByDatabase = Readonly<Record<string, DbProperty[]>> | undefined;

/**
 * Whether a formula being written reads, however far, what its reader may not
 * see: on the page it is previewed on, or on the pages a relation leads to.
 * Its preview is empty then, as its value is once it is kept, which the server
 * says of each row (valueLeftEmpty); it reads the names the same
 * (databasePropertyAccessComputedReads): one read from another page is looked
 * for in every database at hand, and one worked out, or that names nothing, may
 * be any.
 */
export function formulaReadsHidden(formula: DbProperty, row: Page | null, props: DbProperty[], propsByDb: ByDatabase, seen = new Set<string>()): boolean {
  if (seen.has(formula.id)) return false;
  seen.add(formula.id);
  const everywhere = Object.values(propsByDb ?? {});
  const hiddenThere = (property: DbProperty | undefined): boolean => {
    if (!property || property.valuesClosed) return Boolean(property);
    if (property.type === "formula") return formulaReadsHidden(property, null, propsByDb?.[property.databaseId] ?? [], propsByDb, seen);
    if (property.type !== "rollup" || seen.has(property.id)) return false;
    seen.add(property.id);
    const relation = propsByDb?.[property.databaseId]?.find(({ id }) => id === property.config?.rollupRelationPropertyId);
    const target = relation && propsByDb?.[relation.config?.relationDatabaseId ?? relation.databaseId]?.find(({ id }) => id === property.config?.rollupTargetPropertyId);
    return hiddenThere(relation) || hiddenThere(target);
  };
  const hiddenHere = (property: DbProperty | undefined) => row && property
    ? row.hiddenValues?.includes(property.id) === true || valueLeftEmpty(row, property.id) : hiddenThere(property);
  const closed = formulaClosedReads(formula), own: string[] = [], there: string[] = [];
  const tokens = tokenizeFormula(formula.config?.formula ?? "");
  let workedOut = false;
  tokens.forEach((token, index) => {
    if (token.type !== "identifier" || token.value !== "prop" || tokens[index + 1]?.value !== "(") return;
    if (tokens[index + 2]?.type !== "string" || tokens[index + 3]?.value !== ")") workedOut = true;
    else (tokens[index - 1]?.type === "dot" ? there : own).push(tokens[index + 2].value);
  });
  const anyHere = () => props.some((property) => property.id !== formula.id && hiddenHere(property));
  const anyThere = () => everywhere.some((properties) => properties?.some(hiddenThere));
  if (workedOut) return closed.length > 0 || anyHere() || anyThere();
  return [...own, ...there].some((name) => closed.includes(name)) || own.some((name) => {
    const read = resolveFormulaPropertyReference(props, name);
    return read ? hiddenHere(read) : !formulaPageField(props, name) && anyHere();
  }) || there.some((name) => {
    const reads = everywhere.flatMap((properties) => (properties && resolveFormulaPropertyReference(properties, name)) || []);
    return reads.length ? reads.some(hiddenThere) : !formulaPageField([], name) && anyThere();
  });
}
