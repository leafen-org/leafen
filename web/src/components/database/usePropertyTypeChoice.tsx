import { useState } from "react";
import type { GraphProperty } from "@/contentGraph";
import type { PropertyType } from "@/lib/types";
import { usePropertyTypeChangeConfirm } from "./PropertyTypeChangeConfirm";
import { RelationPropertyCreationDialog } from "./RelationPropertyCreationDialog";
import { presentationProperty, propertyAfterTypeChange } from "./propertyEditModel";
import type { TableRelationCreation } from "./TablePropertyMenu";

/**
 * Whether a type chosen for a property waits for its database: a relation
 * is made with the database it is to, in one change, so the property keeps
 * its type and its values while the window asks, and one put away changes
 * nothing and leaves nothing to undo.
 */
export function typeAsksDatabase(property: { type: string }, type: PropertyType) {
  return type === "relation" && property.type !== "relation";
}

/**
 * A type chosen in a property's settings: asked first where it loses
 * something (usePropertyTypeChangeConfirm), then taken at once, or, a
 * relation, once its database is picked. `windows` goes wherever the settings
 * draw; `from` is what it was chosen in, whose place the window takes
 * (relationCreationPlace).
 */
export function usePropertyTypeChoice({ property, dataSourceId, relationCreation, onUpdate }: {
  property: GraphProperty;
  dataSourceId: string;
  relationCreation?: TableRelationCreation;
  onUpdate(property: GraphProperty): void;
}) {
  const { confirmPropertyTypeChange, typeChangeConfirmDialog } = usePropertyTypeChangeConfirm();
  const [asking, setAsking] = useState<{ propertyId: string; from: HTMLElement | null } | null>(null);
  function chooseType(type: PropertyType, from: HTMLElement | null, chosen: () => void) {
    confirmPropertyTypeChange(presentationProperty(property), type, () => {
      if (relationCreation && typeAsksDatabase(property, type)) setAsking({ propertyId: property.id, from });
      else onUpdate(propertyAfterTypeChange(property, type, dataSourceId));
      chosen();
    });
  }
  const windows = <>
    {typeChangeConfirmDialog}
    {relationCreation && asking?.propertyId === property.id ? (
      <RelationPropertyCreationDialog anchor={asking.from} context={relationCreation.context} databaseId={dataSourceId} existingProperty={property}
        snapshot={relationCreation.snapshot} onCancel={() => setAsking(null)} onCreated={() => setAsking(null)} />
    ) : null}
  </>;
  return { chooseType, windows };
}
