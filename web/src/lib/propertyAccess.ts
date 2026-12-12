import type { GraphProperty } from "@/contentGraph";

/**
 * "속성 사용 권한" as the core shows it: a restricted property's lock, a value
 * someone may not see, and the request that opens the organization module's
 * rule window from a column's menu. The server keeps the rules and leaves
 * out what a reader may not see.
 */

export type PropertyAccessLevel = "inherit" | "edit" | "edit_values" | "view" | "view_property" | "none";

export const OPEN_PROPERTY_ACCESS_EVENT = "leafen:open-property-access";

export type OpenPropertyAccessDetail = { dataSourceId: string; propertyId: string };

export function requestPropertyAccessDialog(detail: OpenPropertyAccessDetail) {
  window.dispatchEvent(new CustomEvent<OpenPropertyAccessDetail>(OPEN_PROPERTY_ACCESS_EVENT, { detail }));
}

/** Kinds no rule may keep, as a row can't be read without them: the title, IDs, who made or last edited a row and when, and sub-items. */
export function propertyAccessRestrictable(property: Pick<GraphProperty, "id" | "type">) {
  if (["title", "unique_id", "created_by", "created_time", "last_edited_by", "last_edited_time"].includes(property.type)) return false;
  return !propertyAccessShownDimmed(property);
}

/**
 * The parent and sub-item relations, whose column menus keep "속성 사용 권한"
 * dimmed where it would stand: they are relations like any other to look at,
 * but no rule may keep them (propertyAccessRestrictable).
 */
export function propertyAccessShownDimmed(property: Pick<GraphProperty, "id" | "type">) {
  return property.type === "relation" && property.id.startsWith("subitems-");
}
