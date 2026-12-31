import { rollupClosed } from "@/lib/closedDatabase";
import type { DbProperty, Page } from "@/lib/types";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import { evaluateFormulaRun, evaluateRollupCheckboxes, evaluateRollupWithComputedDisplay, formulaDisplay, type FormulaBounds } from "./formula";
import { rolledUpPageIds, rollupMayShowCheckboxes, rollupOptionValues, unreadableRelationIds, valueAsIds } from "./rollup";
import { rollupShownText } from "./rollupDateDisplay";
import { rollupShownFunction } from "./rollupPolicy";
import { rollupFormatProperty, rollupNumberShown, rollupNumberText } from "./rollupNumberDisplay";
import { isComputedProperty, isEmptyRowProperty, pageHidesProperty } from "./rowPropertiesModel";
import { valueAsRead } from "./valueAsRead";

/** What a page's computed values are worked out from (PropValue's PropertyValueReadContext). */
export type ComputedValueContext = {
  bounds: FormulaBounds;
  hydratedRelationTargetIds: ReadonlySet<string>;
  pagesById: Readonly<Record<string, Page>>;
  propsByDatabaseId: Readonly<Record<string, readonly DbProperty[]>>;
};

/**
 * Whether a page's property shows nothing, as its "비어있을 때 숨기기" reads it: a
 * value holding nothing; a checkbox, or a formula giving one, left unticked;
 * a formula or rollup showing nothing — empty text, no pages — where its 0
 * is something. A formula or rollup is worked out as its value is drawn
 * (PropValue), from `context`; without it, or before its related database is
 * known, it shows something.
 */
export function rowPropertyShowsNothing(row: Page, prop: DbProperty, context?: ComputedValueContext): boolean {
  if (prop.type === "checkbox") return !valueAsRead(row, prop);
  if (!isComputedProperty(prop)) return isEmptyRowProperty(row, prop);
  if (!context) return false;
  return prop.type === "formula" ? formulaShowsNothing(row, prop, context) : rollupShowsNothing(row, prop, context);
}

/** Whether a database's page hides a property, by its "속성 표시 여부" and what it shows. */
export function isHiddenRowProperty(row: Page, prop: DbProperty, context?: ComputedValueContext) {
  return pageHidesProperty(prop, () => rowPropertyShowsNothing(row, prop, context));
}

function formulaShowsNothing(row: Page, prop: DbProperty, context: ComputedValueContext) {
  const props = (context.propsByDatabaseId[prop.databaseId] ?? []) as DbProperty[];
  const pagesById = context.pagesById as Record<string, Page>;
  const propsByDb = context.propsByDatabaseId as Record<string, DbProperty[]>;
  const ran = evaluateFormulaRun({ row, prop, props, pagesById, propsByDb, bounds: context.bounds });
  // One reading itself shows its "오류" (FormulaErrorValue).
  if (ran.run?.key === "cycle") return false;
  const display = formulaDisplay(row, prop, context.bounds, untitledPageDisplayTitle("page"), () => ran.value);
  if (display.checked !== undefined) return !display.checked;
  return !display.checks?.length && !display.people?.length && !display.pages?.length && display.number === undefined && !display.text;
}

function rollupShowsNothing(row: Page, prop: DbProperty, context: ComputedValueContext) {
  const sourceProps = (context.propsByDatabaseId[prop.databaseId] ?? []) as DbProperty[];
  const pagesById = context.pagesById as Record<string, Page>;
  const propsByDb = context.propsByDatabaseId as Record<string, DbProperty[]>;
  const relationProp = sourceProps.find((item) => item.id === prop.config?.rollupRelationPropertyId);
  // A rollup whose relation is gone says so, and one reaching pages out of its reader's sight says that; one through a
  // database closed to them holds no value.
  if (!relationProp) return false;
  if (rollupClosed(prop, propsByDb, sourceProps, row)) return true;
  const targetDbId = relationProp.config?.relationDatabaseId ?? relationProp.databaseId;
  const targetProps = propsByDb[targetDbId];
  const target = targetProps?.find((property) => property.id === prop.config?.rollupTargetPropertyId);
  if (!targetProps || prop.config?.rollupTargetPropertyId && !target) return false;
  if (unreadableRelationIds(valueAsIds(row.properties?.[relationProp.id], context.bounds.rollup), pagesById,
    context.hydratedRelationTargetIds).length > 0) return false;
  const shownFunction = rollupShownFunction(prop.config) ?? "show_original";
  if ((shownFunction === "show_original" || shownFunction === "show_unique")
    && rolledUpPageIds(row, relationProp, target, pagesById, context.bounds.rollup)?.length) return false;
  if (rollupOptionValues(row, prop, relationProp, target, pagesById, context.bounds.rollup)?.length) return false;
  if (rollupMayShowCheckboxes(targetProps, prop) && evaluateRollupCheckboxes({
    row, prop, sourceProps, targetProps, pagesById, propsByDb, bounds: context.bounds,
  })?.length) return false;
  const text = rollupShownText(prop.config?.rollupFunction, evaluateRollupWithComputedDisplay({
    row, prop, sourceProps, targetProps, pagesById, propsByDb, bounds: context.bounds,
  }));
  const presentation = target ? rollupFormatProperty(target, targetProps, propsByDb) : undefined;
  return !rollupNumberShown(prop, text, presentation) && !rollupNumberText(prop.config?.rollupFunction, text, presentation, context.bounds.rollup);
}
