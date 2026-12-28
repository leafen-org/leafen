import type { GraphProperty, GraphRow } from "@/contentGraph";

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

/** What marks a property that shows its reader no values, its name alone, as the screens read properties (DbProperty). */
export function propertyValuesClosed(property: Pick<GraphProperty, "access">): { valuesClosed?: true } {
  const level = property.access?.level;
  return level === "view_property" || level === "none" ? { valuesClosed: true } : {};
}

/** Whether the rules let the reader change this row's value of a property. */
export function rowValueWritten(row: { hiddenValues?: readonly string[]; readOnlyValues?: readonly string[] }, propertyId: string): boolean {
  return !row.hiddenValues?.includes(propertyId) && !row.readOnlyValues?.includes(propertyId);
}

/**
 * The properties whose values the reader changes on every one of these rows,
 * what a menu or a bar that writes one value on them all offers; with no row,
 * those the rules let them change at all.
 */
export function propertiesWrittenOn(properties: readonly GraphProperty[], rows: readonly GraphRow[]): readonly GraphProperty[] {
  if (rows.length === 0) return properties.every(propertyWritten) ? properties : properties.filter(propertyWritten);
  const kept = new Set(rows.flatMap((row) => [...row.readOnlyValues ?? [], ...row.hiddenValues ?? []]));
  return kept.size === 0 ? properties : properties.filter(({ id }) => !kept.has(id));
}

function propertyWritten({ access }: GraphProperty) {
  return !access?.restricted || access.variesByPerson === true || access.level === "edit" || access.level === "edit_values";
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
