import { useRef } from "react";
import type { GraphProperty } from "@/contentGraph";
import { configWithDescription, propertyDescription } from "./propertyDescription";

/** What a property's settings' head holds as it is left: its name and description as typed. */
export type PropertyHeadChange = { name?: string; description?: string };

/**
 * The name typed for a property in a field that showed `name`: without the
 * spaces at its ends, but `name` itself as it stands, which may end in one
 * where the API or an import gave it ("이름 "), so a field left as it was
 * renames nothing.
 */
export function typedPropertyName(typed: string | undefined, name: string) {
  return typed === name ? name : typed?.trim();
}

/**
 * Saves a property's name and description as its settings' head gives them,
 * wherever it stands (a column's menu, the page's settings, a phone's): both
 * in one change, so neither undoes the other, and nothing already sent again.
 */
export function usePropertyHeadChange(property: GraphProperty, onUpdate: (next: GraphProperty) => void) {
  const sent = useRef({ name: property.name, description: propertyDescription(property) });
  return (change: PropertyHeadChange) => {
    let next = property;
    const name = typedPropertyName(change.name, property.name);
    if (name && name !== property.name && name !== sent.current.name) {
      sent.current.name = name;
      next = { ...next, name };
    }
    const description = change.description?.trim();
    if (description !== undefined && description !== propertyDescription(property) && description !== sent.current.description) {
      sent.current.description = description;
      next = { ...next, config: configWithDescription(next.config, description) };
    }
    if (next !== property) onUpdate(next);
  };
}
