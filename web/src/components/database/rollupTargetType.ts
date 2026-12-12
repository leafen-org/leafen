import { rollupFunctionSupportedForPropertyType, rollupCheckboxTakes, rollupGroupCountOf, rollupShownFunction, rollupStatusGroupOf } from "./rollupPolicy";

type RollupConfig = {
  rollupRelationPropertyId?: unknown;
  rollupTargetPropertyId?: unknown;
  rollupTargetPropertyType?: unknown;
  rollupFunction?: unknown;
  rollupStatusGroup?: unknown;
  relationDatabaseId?: unknown;
} | null | undefined;

type TypedProperty = { id: string; type: string; config?: unknown };

/**
 * A rollup keeps the type its rolled-up property had when that property was
 * chosen (`rollupTargetPropertyType`, written where it is chosen: the
 * settings, the API and MCP). Once the property's type is another, the
 * rollup is empty on every row and says so where its name shows, until the
 * property is chosen again.
 */
export function rollupTargetTypeKeptDiffers(config: RollupConfig, target: { type: string } | undefined): boolean {
  const kept = config?.rollupTargetPropertyType;
  return Boolean(target && typeof kept === "string" && kept && kept !== target.type);
}

/**
 * Whether a rollup's rolled-up property no longer has the type it was set up
 * against: its kept type differs, or — one set up before the type was kept,
 * or brought in without it — its calculation is one the property's type
 * doesn't offer, which only a change of type leaves.
 */
export function rollupTargetTypeChanged(config: RollupConfig, target: { type: string } | undefined): boolean {
  if (!target) return false;
  if (typeof config?.rollupTargetPropertyType === "string" && config.rollupTargetPropertyType) {
    return rollupTargetTypeKeptDiffers(config, target);
  }
  const shown = config as { rollupFunction?: unknown; rollupStatusGroup?: unknown } | null | undefined;
  const fn = rollupShownFunction(shown);
  if (!fn || rollupStatusGroupOf(shown) || rollupGroupCountOf(shown)) return false;
  return !rollupFunctionSupportedForPropertyType(fn, target.type) && !rollupCheckboxTakes(fn, target.type);
}

/** A rollup's rolled-up property, found through its relation in the properties read so far. */
export function rollupTargetOf(property: { type: string; config?: unknown; dataSourceId?: string; databaseId?: string },
  propertiesBySource: Readonly<Record<string, readonly TypedProperty[] | undefined>> | undefined) {
  if (property.type !== "rollup" || !propertiesBySource) return undefined;
  const config = property.config as RollupConfig;
  const source = property.dataSourceId ?? property.databaseId;
  const relation = source ? propertiesBySource[source]?.find((item) => item.id === config?.rollupRelationPropertyId) : undefined;
  const related = (relation?.config as RollupConfig)?.relationDatabaseId;
  const targetSource = typeof related === "string" && related ? related : source;
  return relation && targetSource ? propertiesBySource[targetSource]?.find((item) => item.id === config?.rollupTargetPropertyId) : undefined;
}

/** Whether a rollup is to warn that its rolled-up property's type changed, by the properties read so far. */
export function rollupWarnsOfTargetType(property: { type: string; config?: unknown; dataSourceId?: string; databaseId?: string },
  propertiesBySource: Readonly<Record<string, readonly TypedProperty[] | undefined>> | undefined) {
  if (property.type !== "rollup") return false;
  return rollupTargetTypeChanged(property.config as RollupConfig, rollupTargetOf(property, propertiesBySource));
}
