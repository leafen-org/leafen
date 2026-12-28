import type { DbProperty } from "@/lib/types";

// The property kinds an automation edits.
const EDITABLE_TYPES = new Set([
  "title",
  "rich_text",
  "number",
  "select",
  "multi_select",
  "status",
  "date",
  "person",
  "checkbox",
  "url",
  "email",
  "phone",
  "place",
  "verification",
  // A relation is set to rows of its database; rollups and formulas are
  // computed and are not.
  "relation",
]);

export function isDatabaseAutomationEditableProperty(property: DbProperty) {
  return EDITABLE_TYPES.has(property.type);
}

/**
 * What a condition or "속성 편집" offers: the editable kinds but a place, and none whose values are closed to who makes it. A
 * condition or edit already made on another kind still shows and runs.
 */
export function isDatabaseAutomationListedProperty(property: DbProperty) {
  return EDITABLE_TYPES.has(property.type) && property.type !== "place" && !property.valuesClosed;
}
