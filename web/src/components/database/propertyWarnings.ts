import type { GraphProperty } from "@/contentGraph";
import type { DbProperty } from "@/lib/types";
import { rollupClosed } from "@/lib/closedDatabase";
import { formulaReadsClosed } from "./formulaRelatedSources";
import { rollupWarnsOfTargetType } from "./rollupTargetType";

/**
 * Why a rollup's or a formula's name is marked: the rollup's rolled-up
 * property has another type than when it was chosen (rollupTargetType.ts); it
 * goes through a database closed to the reader, and is empty on every row; or
 * the formula reads one, as empty.
 */
export type PropertyWarning = "rollupTargetType" | "rollupClosed" | "formulaClosed";
export type PropertiesBySource = Readonly<Record<string, readonly { id: string; type: string; config?: unknown }[] | undefined>> | undefined;

/** By the properties read so far. */
export function propertyWarning(property: GraphProperty, propertiesBySource: PropertiesBySource): PropertyWarning | undefined {
  if (property.type === "rollup") {
    if (rollupClosed(property, propertiesBySource)) return "rollupClosed";
    return rollupWarnsOfTargetType(property, propertiesBySource) ? "rollupTargetType" : undefined;
  }
  if (property.type !== "formula") return undefined;
  const own = (propertiesBySource?.[property.dataSourceId] ?? []) as readonly DbProperty[], formula = own.find(({ id }) => id === property.id);
  return formula && formulaReadsClosed(formula, own, propertiesBySource) ? "formulaClosed" : undefined;
}

/** The columns whose heads are marked, for the heads kept as drawn. */
export function warnedHeadsKey(properties: readonly GraphProperty[], propertiesBySource: PropertiesBySource) {
  return properties.flatMap((property) => {
    const warning = propertyWarning(property, propertiesBySource);
    return warning ? [`${property.id}:${warning}`] : [];
  }).join(",");
}
