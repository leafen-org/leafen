import type { DbProperty, Page } from "@/lib/types";
import type { FormulaValue } from "./formulaSyntax";
import { FormulaPropertyResult, formatFormulaValue } from "./formulaValues";
import { rollupShownFunction } from "./rollupPolicy";

// The rollups whose related values are being read now, by page: a rollup
// reaching itself through its related pages reads as no values there.
const reading = new Set<string>();

/**
 * A rollup that shows its related values as a formula reads it: a list of
 * each related page's value of the rolled-up property in the relation's
 * order, read there as prop reads it (`read`) — a number a number, a checkbox
 * true or false, an option its name, a date a date, a page or a person itself
 * — so prop("R").sum adds the numbers and map and first take them one by one.
 * A value that is a list (a multi-select, people, pages) puts its items in
 * the list, an empty one none; a single value left empty is an empty item.
 * "고유한 값 표시" keeps each item once. The cell still shows the values
 * joined. The server reads it the same way (database_formula_rollup_originals.go).
 */
export function formulaRollupOriginals(page: Page, rollup: DbProperty, related: readonly Page[],
  read: (page: Page, propertyId: string) => FormulaValue | FormulaPropertyResult): FormulaValue[] {
  const items: FormulaValue[] = [];
  const key = `${page.id}\u0000${rollup.id}`, targetId = String(rollup.config?.rollupTargetPropertyId ?? "");
  if (reading.has(key) || !targetId) return items;
  const unique = rollupShownFunction(rollup.config) === "show_unique", seen = new Set<string>();
  const add = (item: FormulaValue) => {
    if (unique) {
      const text = formatFormulaValue(item);
      if (seen.has(text)) return;
      seen.add(text);
    }
    items.push(item);
  };
  reading.add(key);
  try {
    for (const relatedPage of related) {
      const given = read(relatedPage, targetId);
      const value = given instanceof FormulaPropertyResult ? given.value : given;
      if (Array.isArray(value)) value.forEach(add);
      else add(value ?? "");
    }
  } finally {
    reading.delete(key);
  }
  return items;
}
