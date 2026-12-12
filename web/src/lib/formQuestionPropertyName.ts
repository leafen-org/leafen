import type { GraphProperty } from "@/contentGraph";
import { distinctGraphPropertyNames } from "@/lib/graphFormulaReferences";

/**
 * A form question's property renamed after the title typed over it (a new
 * text question titled after a property its source has: "Fifth" makes "Fifth
 * (1)", a second such question "Fifth (1) 1"): a title another property of its source
 * already has takes " (1)", and that name is then told apart as every
 * property's is (distinctGraphPropertyNames, the server's rule: the first free
 * " 1", " 2", …). Elsewhere — a column's new property, the API, a CSV's
 * columns — a taken name takes the number alone ("When 1").
 */
export function formQuestionRenamed(properties: readonly GraphProperty[], property: GraphProperty, title: string) {
  const name = title.trim();
  const taken = properties.some((other) => other.id !== property.id && other.dataSourceId === property.dataSourceId
    && other.name.trim() === name);
  return distinctGraphPropertyNames(properties, [{ ...property, name: taken ? `${name} (1)` : title }])[0];
}
