import { useDeferredValue, useMemo, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { GraphProperty, GraphRow } from "@/contentGraph";
import type { DbProperty, Page } from "@/lib/types";
import { cappedCount } from "@/lib/countCap";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { nativeBoardQueryBounds } from "./boardViewModel";
import { boardConfigWithGroupCounts, boardGroupCountHidden } from "./boardGroupSettings";
import { galleryPresentationProperty } from "./galleryViewModel";
import { CalculationMenu } from "./TableCalculationMenu";
import { tableCalculation, tableCalculationGroups, tableCalculationResult, type TableCalculation, type TableCalculationGroup } from "./tableCalculationModel";
import { tableRowPage } from "./tableGridRowCells";
import { computedWaits } from "./computedReach";
import { useDatabasesComing } from "@/lib/databasesComing";
import sheet from "./databaseSheet";
import styles from "./boardGroupCalculation.module.css";

/*
 * A board's group heads' calculation, one for the view: a head's count
 * pressed opens "수", "비율(%)", "추가 옵션" and "날짜", each calculation in them but
 * "모두 세기" opening the properties it counts, and the one picked shows in
 * every head in the count's place ("US$350.00", an empty group's "US$0.00"),
 * in the count's color; "집계 숨기기" hides it and "집계 표시" shows the count again
 * (boardConfigWithGroupCounts). Its calculations and values are the table
 * foot's (tableCalculationModel.ts).
 */

const summaryBounds = { formula: nativeBoardQueryBounds.formula, projection: nativeBoardQueryBounds.formula.rollup };
const GROUP_ORDER: readonly TableCalculationGroup["key"][] = ["count", "percent", "more", "date"];

/** The calculation a board's heads show as its settings keep it, as "<calculation>:<property>"; none for the count. */
function groupCalculationKey(config: Readonly<Record<string, unknown>>, properties: readonly GraphProperty[]) {
  const kept = config.groupCalculation as { calculation?: unknown; propertyId?: unknown } | undefined;
  const calculation = tableCalculation(kept?.calculation);
  const property = typeof kept?.propertyId === "string" ? properties.find(({ id }) => id === kept.propertyId) : undefined;
  return calculation && calculation !== "count_all" && property && tableCalculationGroups(property.type).some(({ items }) => items.includes(calculation))
    ? `${calculation}:${property.id}` : "";
}

/** The menu's groups: each calculation some property's type offers, in the table's order, "모두 세기" first. */
function groupCalculationGroups(properties: readonly GraphProperty[]): TableCalculationGroup[] {
  return GROUP_ORDER.map((key) => {
    const items = new Set<TableCalculation>(key === "count" ? ["count_all"] : []);
    for (const property of properties) tableCalculationGroups(property.type).find((group) => group.key === key)?.items.forEach((item) => items.add(item));
    return { key, items: [...items] };
  }).filter((group) => group.items.length > 0);
}

/** What a group head shows where its count is, and the press on it that opens the menu. */
export type BoardGroupCount = { text(key: string, count: number): string; open?(key: string, element: HTMLElement): void; openKey?: string };

export function useBoardGroupCounts({ config, properties, columns, workspaceId, pagesById, propertiesByDatabaseId, fixed, write }: {
  config: Readonly<Record<string, unknown>>;
  properties: readonly GraphProperty[];
  columns: readonly { key: string; rows: readonly GraphRow[] }[];
  workspaceId: string;
  pagesById: Readonly<Record<string, Page>>;
  propertiesByDatabaseId: Readonly<Record<string, readonly DbProperty[]>>;
  fixed: boolean;
  write(config: Record<string, unknown>): void;
}): { shown: BoardGroupCount; hidden(key: string): boolean; toggle(key: string): void; menu: ReactNode } {
  const chosen = groupCalculationKey(config, properties), whole = config.groupCountsWhole === true;
  // Worked out behind the press that changed what it counts, as the table's foot is (TableSummaryRow).
  const coming = useDatabasesComing();
  const counting = useDeferredValue(useMemo(() => ({ chosen, columns, properties, pagesById, propertiesByDatabaseId, whole, coming }),
    [chosen, columns, coming, properties, pagesById, propertiesByDatabaseId, whole]));
  const values = useMemo(() => {
    const byKey = new Map<string, string>(), at = counting.chosen.indexOf(":");
    const property = at < 0 ? undefined : counting.properties.find(({ id }) => id === counting.chosen.slice(at + 1));
    if (!property) return byKey;
    const shown = galleryPresentationProperty(property, 0);
    const environment = { properties: counting.properties.map(galleryPresentationProperty), bounds: summaryBounds,
      propertiesByDatabaseId: counting.propertiesByDatabaseId, pagesById: counting.pagesById as Record<string, Page>, limitLargeCounts: !counting.whole };
    const calculation = counting.chosen.slice(0, at) as TableCalculation, percent = calculation.startsWith("percent_");
    for (const column of counting.columns) {
      // A percent of no cards is none: an empty group shows nothing there.
      if (percent && column.rows.length === 0) { byKey.set(column.key, ""); continue; }
      const pages = column.rows.map((row) => tableRowPage(row, counting.properties, workspaceId));
      // Nor does one whose cards wait for a database the property began to read, till it comes.
      if (counting.coming.size > 0 && pages.some((page) => computedWaits(page, shown, counting.propertiesByDatabaseId as Record<string, DbProperty[]>,
        counting.coming, summaryBounds.projection))) { byKey.set(column.key, ""); continue; }
      byKey.set(column.key, tableCalculationResult(calculation, property, pages, environment)?.value ?? "");
    }
    return byKey;
  }, [counting, workspaceId]);
  const [open, setOpen] = useState<{ key: string; element: HTMLElement } | null>(null);
  const menu = open ? <BoardGroupCalculationMenu opener={open.element} config={config} properties={properties} chosen={chosen} whole={whole}
    write={write} onClose={() => setOpen(null)} /> : null;
  return {
    shown: {
      text: (key, count) => chosen ? values.get(key) ?? "" : whole ? String(count) : cappedCount(count),
      open: fixed ? undefined : (key, element) => setOpen((current) => current?.key === key ? null : { key, element }),
      openKey: open?.key,
    },
    hidden: (key) => boardGroupCountHidden(config, key),
    toggle: (key) => { if (!fixed) write(boardConfigWithGroupCounts(config, boardGroupCountHidden(config, key))); },
    menu,
  };
}

/** The menu a pressed count opens. */
function BoardGroupCalculationMenu({ opener, config, properties, chosen, whole, write, onClose }: {
  opener: HTMLElement;
  config: Readonly<Record<string, unknown>>;
  properties: readonly GraphProperty[];
  chosen: string;
  whole: boolean;
  write(config: Record<string, unknown>): void;
  onClose(): void;
}) {
  const { t } = useTranslation("tableView");
  const menuRef = useRef<HTMLDivElement>(null), openerRef = useRef<HTMLElement | null>(null);
  openerRef.current = opener;
  // Right under the count, touching it, from its start; Escape or a press beside it closes it.
  const place = usePopoverPlacement(menuRef, (size, viewport) => placeAround(popoverRectOf(opener)
    ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { align: "start", gap: 0 }), [opener], undefined,
  { kind: "menu", onEscape: onClose, onOutsidePress: onClose, returnFocusRef: openerRef, inside: () => [opener] });
  const groups = useMemo(() => groupCalculationGroups(properties), [properties]);
  const choices = useMemo(() => Object.fromEntries(groups.flatMap((group) => group.items).filter((item) => item !== "count_all")
    .map((item) => [item, properties.filter((property) => tableCalculationGroups(property.type).some((group) => group.items.includes(item)))
      .map((property) => ({ key: `${item}:${property.id}`, label: property.name }))])), [groups, properties]);
  function pick(key: string) {
    onClose();
    const at = key.indexOf(":");
    write({ ...config, groupCalculation: at < 0 ? undefined : { calculation: key.slice(0, at), propertyId: key.slice(at + 1) } });
  }
  return createPortal(<div ref={menuRef} className={sheet.summaryMenu} style={{ position: "fixed", ...popoverPlacementStyle(place) }} data-board-group-calculation-menu>
    <CalculationMenu label={t("calculate")} leading={[]} groups={groups} choices={choices} litOnOpen
      picked={chosen ? chosen.slice(0, chosen.indexOf(":")) : "count_all"} pickedChoice={chosen || undefined}
      largeCounts={{ on: !whole, set: (limit) => write({ ...config, groupCountsWhole: limit ? undefined : true }) }} onPick={pick} />
  </div>, document.body);
}

/** A group head's count, or the calculation picked in its place; pressed, the menu to pick one. */
export function BoardGroupCountButton({ count, groupKey, shown }: { count: number; groupKey: string; shown?: BoardGroupCount }) {
  const text = shown ? shown.text(groupKey, count) : cappedCount(count), open = shown?.open;
  if (!open) return <span className={sheet.boardCount} data-board-group-count>{text}</span>;
  return <button type="button" aria-haspopup="menu" aria-expanded={shown?.openKey === groupKey}
    className={`${sheet.boardCount} ${styles.countButton}`} data-board-group-count onClick={(event) => open(groupKey, event.currentTarget)}>{text}</button>;
}
