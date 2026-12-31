import type { TFunction } from "i18next";
import type { GraphProperty, GraphValueType } from "@/contentGraph";
import { compareGraphOrder } from "@/contentGraph";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import { newId } from "@/lib/ids";
import { withButtonLabelSettled } from "@/lib/databaseButtonConfig";
import { nextPropertyCopyName } from "@/lib/persistentGeneratedLabels";
import type { AutomationAction, DbProperty, PropertyConfig, PropertyType } from "@/lib/types";
import { configForType } from "./propertyTypes";
import { clonePropertyConfig } from "./rowPropertiesModel";
import { propertyGivingAsHeld, propertyValuesClosed } from "@/lib/propertyAccess";

/** A property turned into another type, starting that type's settings from what carries over. */
export function propertyAfterTypeChange(property: GraphProperty, type: PropertyType, dataSourceId: string): GraphProperty {
  return {
    ...property,
    type: type as GraphValueType,
    config: type === property.type ? property.config : { ...configForType(type, property.config as PropertyConfig, dataSourceId, property.type as PropertyType) },
  };
}

/**
 * A copy of a property placed right after it, named, with its description and
 * settings and none of its values. What is the source's own stays with it:
 * the names it had (a formula naming one reads the source), the databases it led to, a page rule that
 * goes by it and the Notion property it was imported from.
 */
export function duplicatedProperty(property: GraphProperty, properties: readonly GraphProperty[], t: TFunction): GraphProperty {
  // A button's copy keeps the name its source was given, and one not given shows the copy's own.
  const settled = withButtonLabelSettled(property);
  const ordered = [...properties].sort(compareGraphOrder);
  const following = ordered[ordered.findIndex((candidate) => candidate.id === property.id) + 1];
  // A locked rollup's copy is a person's own to change.
  const {
    rollupLocked: _locked, formerNames: _formerNames, formerRelationDatabaseIds: _formerRelations, notionPropertyId: _notionPropertyId, ...config
  } = (clonePropertyConfig(settled.config as PropertyConfig) ?? {}) as PropertyConfig & { formerNames?: unknown; formerRelationDatabaseIds?: unknown };
  return {
    ...propertyGivingAsHeld(undefined, property),
    id: newId(),
    name: nextPropertyCopyName([...properties], property.name, t),
    position: graphPositionBetween(property.position, following?.position),
    config: property.type === "button" ? { ...config, ...withClosedStepsUnset(config) } : config,
  };
}

// A copy has no step closed to its maker: one of its kind stands there, to be set again.
function withClosedStepsUnset({ button }: PropertyConfig): PropertyConfig {
  return button ? { button: { ...button, actions: button.actions?.map((step) => step.closed ? { id: step.id, type: step.type } as AutomationAction : step) } } : {};
}

/** A property in the shape its column menu and type settings show it in, at its place among the columns. */
export function presentationProperty(property: GraphProperty, index = 0): DbProperty {
  return {
    id: property.id,
    databaseId: property.dataSourceId,
    name: property.name,
    type: property.type as DbProperty["type"],
    config: property.config as DbProperty["config"],
    position: index,
    sprintManaged: property.sprintManaged,
    // Where its API lists it, which its formulas' editor lists it by (inPublicOrder).
    ...(property.publicOrder !== undefined ? { publicOrder: property.publicOrder } : {}),
    ...propertyValuesClosed(property),
  };
}
