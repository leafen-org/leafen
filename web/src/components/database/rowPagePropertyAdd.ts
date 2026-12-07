import { compareGraphOrder, type GraphProperty } from "@/contentGraph";
import { newId } from "@/lib/ids";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import type { PropertyType } from "@/lib/types";
import { changeDatabasePageLayout } from "@/lib/databasePageLayout";
import type { Session } from "@/types";
import { placeInSection } from "./pageLayoutModel";
import { configForType, newPropertyTypeName } from "./propertyTypes";
import { newTablePropertyName } from "./tableAddPropertyModel";

/**
 * A property a wiki's page adds under its "⋯" starts hidden always, whatever
 * its type, staying among the page's others there, as Notion's (measured
 * 2026-11-30 in two tabs at different times: a text, a formula, a box and a
 * created time); one its table's "+", its API or an agent adds starts
 * hidden while empty, as the server gives it (wiki_property_visibility.go).
 */
export const WIKI_NEW_PROPERTY_SETTINGS = { hideInPagePanel: true } as const;

/** A new property a database page adds after the database's last, named as typed or for its type and with the icon picked, as the table's "+" makes one. */
export function newRowPageProperty(type: PropertyType, dataSourceId: string, properties: readonly GraphProperty[], typed = "", icon?: string,
  /** Settings it starts with besides its type's: a wiki's page's (WIKI_NEW_PROPERTY_SETTINGS). */
  own?: Readonly<Record<string, unknown>>): GraphProperty {
  // After the last; the page lists it by name among the others, or after them
  // where the database has a page order (rowPagePropertyOrder), as Notion's
  // does (seen 2026-11-06: "되돌림" after "날짜"; 2026-11-08: "Aaa" last).
  const last = [...properties].sort(compareGraphOrder).at(-1);
  return {
    id: newId(),
    dataSourceId,
    type,
    name: newTablePropertyName(typed, newPropertyTypeName(type), properties.filter((property) => property.dataSourceId === dataSourceId).map((property) => property.name)),
    position: graphPositionBetween(last?.position, undefined),
    config: { ...(configForType(type, undefined, dataSourceId) ?? {}), ...(icon ? { icon } : {}), ...own },
  };
}

// Properties a database page just made, by ID, while they are written: a
// section of the page's layout places one in it once it is written.
const writing = new Map<string, Promise<unknown>>();

/** Writes a property a database page made (newRowPageProperty) and gives its ID, keeping its write for placeNewPropertyInSection. */
export function writeNewRowPageProperty(property: GraphProperty, commit: (properties: readonly GraphProperty[]) => unknown) {
  const write = commit([property]);
  if (write instanceof Promise) {
    writing.set(property.id, write);
    const done = () => { if (writing.get(property.id) === write) writing.delete(property.id); };
    write.then(done, done);
  }
  return property.id;
}

/** Where a database page's layout is read and written: its database's page and data source. */
export type NewPropertyPlace = { session: Session; pageId: string; dataSourceId: string };

/**
 * A property a section's "속성 추가" made goes last in that section, the
 * rows over the first section where it has none, for every page of the
 * database, as Notion's (seen 2026-12-06 at 1440 and on the A90's Chrome at
 * 411: a section with no property hidden, or with its hidden ones shown,
 * ends in its own "Add a property", and what it adds lands at its end): shown
 * there at once and written once the property is. Refused, the page reads
 * its layout again and the property stands last, where a new one lands.
 */
export function placeNewPropertyInSection({ session, pageId, dataSourceId }: NewPropertyPlace, propertyId: string, sectionId: string | null) {
  void changeDatabasePageLayout(session, pageId, dataSourceId, (layout) => placeInSection(layout, propertyId, sectionId),
    writing.get(propertyId)).catch(() => undefined);
}
