import type { DbProperty } from "@/lib/types";
import { inPublicOrder } from "./propertyPublicOrder";
import { formulaValueTypeOf } from "./formulaTypes";
import { formulaPropertyTypes } from "./formulaPropertyTypes";
import { CHART_DATE_TYPES } from "./chartViewSettings";
import { isRollupDateResult } from "./computedDateValue";
import { NUMERIC_ROLLUP_FUNCTIONS } from "./databaseFilterLabels";
import { rollupShowsValues } from "./rollupPolicy";

/** What a formula gives, a list's items' kind for a list: "number", "date", "text", "checkbox" and the like. */
export function chartFormulaValueType(property: DbProperty, properties: readonly DbProperty[]) {
  const config = (property.config ?? {}) as Record<string, unknown>;
  const result = formulaValueTypeOf(String(config.formula ?? config.expression ?? ""), formulaPropertyTypes(properties));
  const family = result?.type === "array" ? result.items : result?.type;
  return family === "boolean" ? "checkbox" : family;
}

/**
 * Whether a chart's axis property runs along dates, a date property's or a
 * formula's or rollup's that gives dates: one boundary for its units menu,
 * its "기존 → 신규" sort and its groups.
 */
export function chartDateAxis(property: DbProperty | undefined, properties: readonly DbProperty[]) {
  if (!property) return false;
  if (CHART_DATE_TYPES.has(property.type)) return true;
  if (property.type === "formula") return chartFormulaValueType(property, properties) === "date";
  return isRollupDateResult(property);
}

/**
 * Whether a chart's axis property runs along numbers, a number property's or
 * a formula's that gives numbers or a rollup's that counts or calculates:
 * names the chart writes out as text, as its dates' (ChartCartesian).
 */
export function chartNumberAxis(property: DbProperty | undefined, properties: readonly DbProperty[]) {
  if (!property) return false;
  if (property.type === "number") return true;
  if (property.type === "formula") return chartFormulaValueType(property, properties) === "number";
  const rollupFunction = (property.config as { rollupFunction?: unknown } | undefined)?.rollupFunction;
  return property.type === "rollup" && typeof rollupFunction === "string" && NUMERIC_ROLLUP_FUNCTIONS.has(rollupFunction)
    && !rollupShowsValues(property.config as Parameters<typeof rollupShowsValues>[0]);
}

/**
 * What a chart's settings read its X axis as (chartSettings): "date" along
 * dates; "rollup_date" for a rollup's dates, which group by how near today
 * until a unit is picked, as the chart draws them whatever unit the
 * views API was given; else its type.
 */
export function chartAxisKind(property: DbProperty | undefined, properties: readonly DbProperty[]) {
  if (!chartDateAxis(property, properties)) return property?.type;
  return property?.type === "rollup" ? "rollup_date" : "date";
}

/**
 * The X axis a chart starts with, as a new chart and a table made a
 * chart pick it: the first select, status or multi-select, whatever comes
 * before it; else the first date, person or number, whichever comes first —
 * a date by day, as its settings name it ("Due (일별)", drawn along days with
 * a label a week); else, with none of those, the first of `properties` at
 * all, which are those a chart can run along — a checkbox, text, who or
 * when made a row, the title alike. "First" is in the order the API lists
 * the properties, by their IDs, which no screen shows (inPublicOrder) — the
 * title's, of five letters, after every other; those not told it keep the
 * order given.
 */
export function chartFirstAxis<T extends { type: string }>(properties: readonly T[]): { property: T; dateBy?: "day" } | undefined {
  const ordered = inPublicOrder(properties);
  const option = ordered.find((property) => property.type === "select" || property.type === "status" || property.type === "multi_select");
  if (option) return { property: option };
  const counted = ordered.find((property) => property.type === "date" || property.type === "person" || property.type === "number");
  if (counted?.type === "date") return { property: counted, dateBy: "day" };
  const first = counted ?? ordered[0];
  return first && { property: first };
}

/** The result family recorded when a formula is picked; rendering reads current computed values. */
function formulaGroup(property: DbProperty, properties: readonly DbProperty[]) {
  const type = chartFormulaValueType(property, properties);
  if (type === "number") return { type, sort: { type: "ascending" }, range_start: -1, range_end: -1, range_size: -1 };
  if (type === "date") return { type, sort: { type: "ascending" }, group_by: "month" };
  if (type === "text") return { type, sort: { type: "ascending" }, group_by: "exact" };
  if (type === "checkbox") return { type, sort: { type: "manual" } };
  return undefined;
}

/**
 * Choosing a new X property resets its order, visibility, natural sort and a
 * status's groups: bars and lines sort the chart by hand along a select's or a
 * person's, "manual" even after a sort by value, and the X axis's own way
 * along dates and a status's options, x_ascending; a donut keeps its own sort,
 * its axis's ascending along dates and a status. Along a select or a person
 * the axis says whether it leaves out its empty groups — as the chart's own "0
 * 값 생략" in bars and lines, and always true in a donut
 * (chartAxisHideEmptyGroups); along dates or a status it says nothing until
 * that switch is used (notion_view_chart_screen_fields.go). `chartType` is the
 * chart's (chartViewSettings.ts normalizedChartType), none for an axis started
 * apart from a pick (chartStartedAxisPatch).
 */
export function chartGroupChangePatch(property: DbProperty, properties: readonly DbProperty[], chartType?: string) {
  const computed = property.type === "formula" ? formulaGroup(property, properties) : undefined;
  const manual = ["select", "multi_select", "checkbox", "person", "created_by", "last_edited_by"].includes(property.type)
    || property.type === "formula" && (!computed || computed.type === "checkbox");
  const ascending = CHART_DATE_TYPES.has(property.type) || property.type === "status";
  const donut = chartType === "donut";
  return {
    chartGroupBy: property.id, chartGroupOrder: undefined, chartHiddenGroups: undefined,
    chartGroupSort: donut && ascending ? "ascending" as const : undefined,
    ...(donut ? {} : { chartSort: manual ? undefined : "x_ascending" as const }),
    chartAxisHideEmptyGroups: donut && !ascending ? true : undefined,
    chartFormulaGroup: computed, chartStatusBy: undefined as "group" | undefined,
    chartAxisRanges: screenNumberGrouping(property, computed),
  };
}

/**
 * What picking a chart's X axis does to its Y axis: the title draws each row,
 * as tall as its value of the first property holding numbers in the order its
 * settings list them (`numbers`, by name), whatever the Y axis showed; any
 * other property after a chart drawing each row counts the rows again; else
 * the Y axis stays as it was.
 */
export function chartRowsPatch(property: DbProperty, numbers: readonly string[], aggregate: string): Record<string, unknown> {
  if (property.type === "title") return numbers[0] ? { chartAggregate: "value", chartAggregateBy: numbers[0] } : {};
  return aggregate === "value" ? { chartAggregate: undefined, chartAggregateBy: undefined } : {};
}

/**
 * How numbers picked on the screen split, a number's or a formula's of
 * numbers, as the views API reads them: each value, with no ranges
 * (notion_view_number_grouping.go). None for any other.
 */
function screenNumberGrouping(property: DbProperty, computed?: { type: string }) {
  return property.type === "number" || computed?.type === "number" ? { property: property.id, group_by: "unique" } : undefined;
}

/**
 * The X axis a number chart starts when it becomes a chart of another type, as
 * a new chart's (chartFirstAxis), whatever axis it had before: its property by
 * hand, its order, hidden groups and units reset as a pick of it resets them —
 * the chart's own sort kept (chartTypeChangePatch). `groupable` are the
 * properties an axis can run along.
 */
export function chartStartedAxisPatch(groupable: readonly DbProperty[], properties: readonly DbProperty[]): Record<string, unknown> {
  const first = chartFirstAxis(groupable);
  if (!first) return {};
  const axis: Record<string, unknown> = { ...chartGroupChangePatch(first.property, properties), chartDateBy: first.dateBy };
  delete axis.chartSort;
  delete axis.chartAxisHideEmptyGroups;
  return axis;
}

/**
 * Choosing what a chart stacks by resets its stacked groups' order, visibility, sort and units, as its X axis's, and
 * says how the stacks are drawn where nothing did: group_style "normal".
 */
export function chartStackChangePatch(property: DbProperty | undefined, properties: readonly DbProperty[], groupStyle?: unknown) {
  return {
    ...(property && typeof groupStyle !== "string" ? { chartGroupStyle: "normal" } : {}),
    chartStackBy: property?.id, chartStackOrder: undefined, chartHiddenStackGroups: undefined, chartHideEmptyStackGroups: undefined,
    chartStackSort: undefined,
    chartStackFormulaGroup: property?.type === "formula" ? formulaGroup(property, properties) : undefined,
    chartStackRanges: property && screenNumberGrouping(property, property.type === "formula" ? formulaGroup(property, properties) : undefined),
    chartStackDateBy: undefined as string | undefined, chartStackStatusBy: undefined as "group" | undefined,
  };
}
