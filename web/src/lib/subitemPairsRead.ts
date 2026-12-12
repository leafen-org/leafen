/**
 * Each database's sub-item pair — its Parent item and Sub-items — as its
 * toolbar settings were last read on this device (databaseToolbarConfigService),
 * by data source: its view's toolbar and a row page opened alone both read them.
 */
const pairsBySource = new Map<string, { parent: string; children: string }>();

/** Notes a database's sub-item settings as read (taskFeatures.subitems), or none. */
export function noteSubitemPair(dataSourceId: string, subitems: Record<string, unknown> | null | undefined) {
  const parent = subitems?.parentPropertyId, children = subitems?.subitemsPropertyId;
  if (subitems?.enabled !== true || typeof parent !== "string" || typeof children !== "string" || !parent || !children || parent === children) {
    pairsBySource.delete(dataSourceId);
  } else pairsBySource.set(dataSourceId, { parent, children });
}

/** Which side of its database's sub-item pair the property is, as last read: its Parent item or its Sub-items. */
export function subitemPairSide(dataSourceId: string, propertyId: string): "parent" | "children" | undefined {
  const pair = pairsBySource.get(dataSourceId);
  return pair?.parent === propertyId ? "parent" : pair?.children === propertyId ? "children" : undefined;
}

/** Whether the property is its database's Parent item or Sub-items, as last read. */
export function inSubitemPair(dataSourceId: string, propertyId: string) {
  return subitemPairSide(dataSourceId, propertyId) !== undefined;
}
