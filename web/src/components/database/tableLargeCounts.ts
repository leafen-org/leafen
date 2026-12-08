import { tableCalculation, tableCalculationCounts } from "./tableCalculationModel";

// A table's foot, and a timeline's table's, shows a column's counts over 99
// as "99+" once that column's "큰 수를 99+로 표시" switch is on. Notion keeps
// the switch on the column's calculation (its view's aggregation for the
// property, with enforceMaxAggregationLimit — seen 2026-12-07 in Chrome, two
// tabs at different times): one column's switch leaves the other columns' as
// they are; it goes with a count — turned on under a column counting nothing
// it picks the count of all, and under a column showing another calculation
// (a sum, a percent, a date) it is off and can't be turned on; and any
// calculation picked for the column, the same one again too, starts with it
// off. The view keeps the switches as `limitLargeCountsBy` {propertyId:
// true}. A view kept before each column had its own has one
// `limitLargeCounts` for all of them: it reads as every counting column's
// switch on, and becomes theirs at the next change to a column's calculation
// or switch.

type ViewConfigLike = Readonly<Record<string, unknown>>;

const BY = "limitLargeCountsBy";
const ALL = "limitLargeCounts";

function calculationsOf(config: ViewConfigLike): Readonly<Record<string, unknown>> {
  return config.calculations && typeof config.calculations === "object" ? config.calculations as Record<string, unknown> : {};
}

function switchesOf(config: ViewConfigLike): Readonly<Record<string, unknown>> {
  return config[BY] && typeof config[BY] === "object" ? config[BY] as Record<string, unknown> : {};
}

/**
 * A column's 99+ switch as its count menu shows it: on while the column
 * counts with it on, `fixed` while the column shows a calculation that
 * isn't a count.
 */
export function tableLargeCountsSwitch(config: ViewConfigLike, propertyId: string): { on: boolean; fixed: boolean } {
  const calculation = tableCalculation(calculationsOf(config)[propertyId]);
  if (!calculation) return { on: false, fixed: false };
  if (!tableCalculationCounts(calculation)) return { on: false, fixed: true };
  return { on: switchesOf(config)[propertyId] === true || config[ALL] === true, fixed: false };
}

/** The view with an earlier view's one switch made into its counting columns' own. */
function withOwnSwitches(config: ViewConfigLike): Record<string, unknown> {
  const next: Record<string, unknown> = { ...config };
  if (config[ALL] !== true) return next;
  const switches: Record<string, unknown> = { ...switchesOf(config) };
  for (const [propertyId, kept] of Object.entries(calculationsOf(config))) {
    const calculation = tableCalculation(kept);
    if (calculation && tableCalculationCounts(calculation)) switches[propertyId] = true;
  }
  delete next[ALL];
  next[BY] = switches;
  return next;
}

function withSwitch(config: Record<string, unknown>, propertyId: string, on: boolean) {
  const switches: Record<string, unknown> = { ...switchesOf(config) };
  if (on) switches[propertyId] = true;
  else delete switches[propertyId];
  if (Object.keys(switches).length) config[BY] = switches;
  else delete config[BY];
  return config;
}

/**
 * Turns a column's 99+ switch on or off: on under a column counting
 * nothing, its count of all too; a column showing another calculation keeps
 * its switch off.
 */
export function tableConfigAfterLargeCounts(config: ViewConfigLike, propertyId: string, on: boolean) {
  const calculation = tableCalculation(calculationsOf(config)[propertyId]);
  if (calculation && !tableCalculationCounts(calculation)) return { ...config };
  const next = withOwnSwitches(config);
  if (on && !calculation) next.calculations = { ...calculationsOf(config), [propertyId]: "count_all" };
  return withSwitch(next, propertyId, on);
}

/** A column's calculation picked or taken away: its 99+ switch starts off. */
export function tableConfigWithSwitchOff(config: ViewConfigLike, propertyId: string) {
  return withSwitch(withOwnSwitches(config), propertyId, false);
}
