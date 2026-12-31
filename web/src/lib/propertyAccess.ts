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
 * Whether a row's formula or rollup reads, however far, what the rules hide
 * from the reader: it is empty for them. Worked out from the values they were
 * given, the hidden ones read as none, it said another number than there is.
 * The server says which, as it leaves them out of its own answers (redactRowItem
 * in database_property_access_graph.go).
 */
export function valueLeftEmpty(row: { emptyValues?: readonly string[] }, propertyId: string): boolean {
  return row.emptyValues?.includes(propertyId) === true;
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

/**
 * What a page rule that goes by a property gives whoever it names, on the
 * page of the row naming them; none for a property no rule goes by. Only a
 * property that names people has one, so one given another type here has it
 * no more, before its server says so.
 */
export function propertyGivesAccess(property: Pick<GraphProperty, "type" | "givesAccess">) {
  return ["person", "created_by", "last_edited_by"].includes(property.type) ? property.givesAccess : undefined;
}

/**
 * A property written here keeps what its page rule gives as the server last
 * said it: a rule goes with its property's type and stays behind its copy,
 * and no write of the property changes one.
 */
export function propertyGivingAsHeld<Property extends { type: string } & PropertyGiving>(
  held: ({ type: string } & PropertyGiving) | undefined, written: Property,
): Property {
  const { givesAccess: _sent, givesAccessWaits: _said, ...rest } = written;
  return { ...rest, ...(held?.type === written.type ? propertyGiving(held) : {}) } as Property;
}

export type PropertyGiving = Pick<GraphProperty, "givesAccess" | "givesAccessWaits">;

/** What a property says of the access it gives, to carry along with it. */
export function propertyGiving({ givesAccess, givesAccessWaits }: PropertyGiving): PropertyGiving {
  return givesAccess ? { givesAccess, ...(givesAccessWaits ? { givesAccessWaits } : {}) } : {};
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
