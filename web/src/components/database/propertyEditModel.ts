import type { TFunction } from "i18next";
import type { GraphProperty, GraphValueType } from "@/contentGraph";
import { compareGraphOrder } from "@/contentGraph";
import { graphPositionBetween } from "@/lib/nativeBoardProductAdapter";
import { newId } from "@/lib/ids";
import { databaseButtonLabel } from "@/lib/databaseButtonConfig";
import { nextPropertyCopyName } from "@/lib/persistentGeneratedLabels";
import type { DbProperty, PropertyConfig, PropertyType } from "@/lib/types";
import { configForType } from "./propertyTypes";
import { clonePropertyConfig } from "./rowPropertiesModel";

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
 * the names it had (a formula naming one reads the source) and the Notion
 * property it was imported from.
 */
export function duplicatedProperty(property: GraphProperty, properties: readonly GraphProperty[], t: TFunction): GraphProperty {
  const ordered = [...properties].sort(compareGraphOrder);
  const following = ordered[ordered.findIndex((candidate) => candidate.id === property.id) + 1];
  // A locked rollup's copy is a person's own to change.
  const {
    rollupLocked: _locked, formerNames: _formerNames, notionPropertyId: _notionPropertyId, ...config
  } = (clonePropertyConfig(property.config as PropertyConfig) ?? {}) as PropertyConfig & { formerNames?: unknown };
  return {
    ...property,
    id: newId(),
    name: nextPropertyCopyName([...properties], property.name, t),
    position: graphPositionBetween(property.position, following?.position),
    // A button's copy shows the words its source's buttons show, whatever the copy is named.
    config: property.type === "button" ? { ...config, buttonLabel: databaseButtonLabel(property) } : config,
  };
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
  };
}
