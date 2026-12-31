import type { DatabaseToolbarTemplateMetadataWire } from "@/databaseToolbarConfigWire.generated";
import { i18next } from "@/i18n";
import { appToastStack } from "./productToast";

// A template can hold a value its property doesn't take: one given by the API
// before it was checked, or one kept while the property was turned into
// another type. The server names them with the template (leftOut) and makes a
// row without them; made with one here, the row was refused whole.

type Template = Pick<DatabaseToolbarTemplateMetadataWire, "leftOut">;

/** Whether a row made from the template is made without its value of the property, or without part of it. */
export function templateValueLeftOut(template: Template, propertyId: string) {
  return template.leftOut?.some((value) => value.propertyId === propertyId) ?? false;
}

/**
 * Whether a template's value has the form a property of the type keeps: one
 * held since before its property was turned into another type may not, and
 * the settings naming it (leftOut) may be on their way still. It goes to the
 * server with the template alone, which leaves it out.
 */
export function templateValueInForm(type: string, value: unknown) {
  switch (type) {
    case "number": return typeof value === "number";
    case "checkbox": return typeof value === "boolean";
    case "multi_select": case "person": case "relation": case "files": return Array.isArray(value);
    case "date": return typeof value === "string" ? /^\d{4}-\d{2}-\d{2}/u.test(value) : typeof value === "object" && !Array.isArray(value);
    case "place": case "verification": return typeof value === "object" && !Array.isArray(value);
    default: return typeof value === "string";
  }
}

/**
 * Says which of a template's values a row just made from it is without, by
 * their properties. An option or page taken away since reads empty in the
 * template too, and is not said.
 */
export function sayTemplateValuesLeftOut(template: Template | undefined) {
  const names = template?.leftOut?.filter(({ kind }) => kind === "type" || kind === "file").map(({ name }) => name) ?? [];
  if (names.length) appToastStack()?.notify(i18next.t("databaseView:templateValuesLeftOut", { names: names.join(", ") }), "default");
}
