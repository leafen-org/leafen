// What an ODS made of a workbook leaves out, said to the person in a line:
// each kind with how many, in the order a person would look for them.
import { t, type MessageKey } from "../i18n";
import type { Left } from "./xlsxBook";
import { listed } from "../joined";

const kinds: [keyof Left, MessageKey][] = [
  ["charts", "ods.charts"], ["pictures", "ods.pictures"], ["conditional", "ods.conditional"], ["validation", "ods.validation"], ["pivots", "ods.pivots"],
  ["sparklines", "ods.sparklines"], ["tables", "ods.tables"], ["formulas", "ods.formulas"],
];

/** The line saying what isn't in the ODS, the password of a workbook kept shut by one (`shut`) first; empty where everything is. */
export function leftSaid(left: Left, shut = false): string {
  const list = [...(shut ? [t("ods.password")] : []), ...kinds.filter(([kind]) => left[kind] > 0).map(([kind, key]) => t(key, { count: left[kind] }))];
  return list.length ? t("ods.left", { list: listed(list) }) : "";
}
