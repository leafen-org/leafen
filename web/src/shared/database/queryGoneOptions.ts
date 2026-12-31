import { ruleOfType } from "./queryRuleOfType";
import type { QueryFilter, QueryFilterGroup, QueryViewConfig } from "./queryTypes";

/**
 * Options that are gone and a view still filters by: the property keeps the
 * names they had (`goneOptions`), so a filter goes on saying one and takes
 * the option of its name once there is one again. The server reads them the
 * same way (database_option_gone.go).
 */
type NamedOption = { id: string; name: string };
type OptionProperty = { id: string; type: string; config?: unknown };

const listOf = (value: unknown): NamedOption[] => (Array.isArray(value) ? value : [])
  .filter((option): option is NamedOption => typeof option?.id === "string" && typeof option?.name === "string");

type OptionSettings = { options?: unknown; goneOptions?: unknown; optionsPartly?: unknown } | null | undefined;
type GoneOption = { id: string; name?: string; now?: string };

function goneOption(config: unknown, id: unknown): GoneOption | undefined {
  const held = config as OptionSettings;
  if (!Array.isArray(held?.goneOptions) || typeof id !== "string" || listOf(held.options).some((option) => option.id === id)) return undefined;
  return (held.goneOptions as GoneOption[]).find((option) => option?.id === id);
}

/** The name an option that is gone had; undefined for one that is there, or never was, or whose name isn't the reader's to know. */
export function goneOptionName(config: unknown, id: unknown): string | undefined {
  return goneOption(config, id)?.name;
}

/** Whether an option is gone, and the one of its name that took its place, if any. */
export function goneOptionNow(config: unknown, id: unknown): { now?: string } | undefined {
  const gone = goneOption(config, id), lower = gone?.name?.toLowerCase();
  if (!gone) return undefined;
  return { now: gone.now ?? (lower === undefined ? undefined : listOf((config as OptionSettings)?.options).find((option) => option.name.toLowerCase() === lower)?.id) };
}

const COMPARES = new Set<string>(["equals", "does_not_equal", "contains", "does_not_contain"]);

/**
 * Whether a view's rule on a select or a multi-select names an option the
 * property doesn't have: the view reads as if the rule weren't there. A
 * status's goes on filtering, and shows no page. Someone who sees only some
 * of the options (`optionsPartly`) can't tell one gone from one not theirs to see.
 */
function filterOfGoneOption(filter: { propertyId: string; operator?: string; value?: unknown }, property: { type: string; config?: unknown } | undefined): boolean {
  if (!property?.config || (property.type !== "select" && property.type !== "multi_select") || !COMPARES.has(String(filter.operator))) return false;
  const options = listOf((property.config as OptionSettings)?.options), partly = (property.config as OptionSettings)?.optionsPartly === true;
  return (Array.isArray(filter.value) ? filter.value : [filter.value]).some((value) => {
    if (typeof value !== "string" || !value.trim()) return false;
    const gone = goneOptionNow(property.config, value), lower = value.toLowerCase();
    if (gone) return gone.now === undefined;
    return !partly && !options.some((option) => option.id.toLowerCase() === lower || option.name.toLowerCase() === lower);
  });
}

/** Whether a view's rule isn't there: its property has another type since, by which it says nothing, or it names an option that is gone. */
export function ruleNotThere(filter: { propertyId: string; operator?: string; value?: unknown }, property: { type: string; config?: unknown } | undefined): boolean {
  return !!property && (!ruleOfType({ operator: String(filter.operator), value: filter.value }, property) || filterOfGoneOption(filter, property));
}

function groupWithout(group: QueryFilterGroup, byId: ReadonlyMap<string, OptionProperty>): QueryFilterGroup {
  return { ...group, filters: (group.filters ?? []).filter((filter) => !ruleNotThere(filter, byId.get(filter.propertyId))),
    ...(group.groups ? { groups: group.groups.map((child) => groupWithout(child, byId)).filter((child) => child.filters.length || child.groups?.length) } : {}) };
}

/** A view's settings without the rules that aren't there (ruleNotThere). */
export function withoutRulesNotThere<C extends Pick<QueryViewConfig, "filterGroup" | "filters" | "quickFilters">>(config: C, properties: Iterable<OptionProperty>): C {
  const byId = new Map([...properties].map((property) => [property.id, property]));
  const kept = (term: QueryFilter | QueryFilterGroup) => !("propertyId" in term) || !ruleNotThere(term, byId.get(term.propertyId));
  return { ...config,
    ...(config.filterGroup ? { filterGroup: groupWithout(config.filterGroup, byId) } : {}),
    ...(Array.isArray(config.filters) ? { filters: config.filters.filter(kept) } : {}),
    ...(Array.isArray(config.quickFilters) ? { quickFilters: config.quickFilters.filter(kept).map((term) => "propertyId" in term ? term : groupWithout(term, byId)) } : {}) };
}

/**
 * A view's quick filters that are there, and what is saved as they change:
 * those that aren't (ruleNotThere) stay saved behind them, for when they are
 * again, but for one whose property is filtered anew.
 */
export function quickFiltersThere<F extends object>(filters: readonly F[], properties: Iterable<OptionProperty>): { quick: F[]; saved(next: F[]): F[] } {
  const byId = new Map([...properties].map((property) => [property.id, property]));
  const propertyOf = (filter: F) => (filter as { propertyId?: string }).propertyId;
  const gone = filters.filter((filter) => { const id = propertyOf(filter); return id !== undefined && ruleNotThere(filter as F & { propertyId: string }, byId.get(id)); });
  return {
    quick: gone.length ? filters.filter((filter) => !gone.includes(filter)) : filters as F[],
    saved: (next) => [...next, ...gone.filter((filter) => !next.some((one) => propertyOf(one) === propertyOf(filter)))],
  };
}

/** A filter's options as its editor shows them: one that is gone as the option of its name there is now, while there is one. */
export function chosenOptionsNow(config: unknown, chosen: ReadonlySet<string>): Set<string> {
  return new Set([...chosen].map((id) => goneOptionNow(config, id)?.now ?? id));
}
