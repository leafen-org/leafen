import { NO_VALUE_FILTERS } from "@/components/database/databaseFilterLabels";
import type { FilterGroup, FilterOperator, ViewFilter } from "@/lib/types";

/**
 * A rule on a property whose type changed since it was written, which the new
 * type has no words for, is marked to be chosen again (`again`): its step
 * isn't run until it is, as a rule left out would take in every page. It
 * stays as it was written, and the property's type given back takes the mark
 * off (database_property_conversion_conditions.go). One chosen is marked false:
 * "is empty" chosen again reads as it did, and is no older one put back.
 */
type MarkedRule = ViewFilter & { again?: boolean };

const rulesIn = (group: FilterGroup): MarkedRule[] => [...group.filters ?? [], ...(group.groups ?? []).flatMap(rulesIn)];

/** The properties of the rules in a step's filter to be chosen again. */
export function filterRulesAgain(filter: unknown): string[] {
  const group = filter as FilterGroup | undefined;
  return Array.isArray(group?.filters) ? [...new Set(rulesIn(group).filter((rule) => rule.again).map((rule) => rule.propertyId))] : [];
}

/** A comparison whose value, where it has one, is its own and no property's. */
const ofItself = (operator: FilterOperator) => NO_VALUE_FILTERS.has(operator) || operator === "relative_to_today";

/** The filter as its window leaves it: a rule touched there and given another property, a value or none to give is chosen. */
export function withRulesChosen(before: FilterGroup, after: FilterGroup): FilterGroup {
  const said = (rule: MarkedRule) => JSON.stringify([rule.propertyId, rule.value ?? null]);
  const untouched = new Set(rulesIn(before)), waiting = new Set([...untouched].filter((rule) => rule.again).map(said));
  const chosen = (group: FilterGroup): FilterGroup => ({ ...group,
    filters: (group.filters ?? []).map((rule: MarkedRule) =>
      !rule.again || untouched.has(rule) || (waiting.has(said(rule)) && !ofItself(rule.operator)) ? rule : { ...rule, again: false }),
    ...(group.groups ? { groups: group.groups.map(chosen) } : {}) });
  return waiting.size ? chosen(after) : after;
}
