import { useEffect, useLayoutEffect, type Dispatch, type SetStateAction } from "react";
import type { GraphProperty } from "@/contentGraph";

/** Where a table's column menu is open: its property, its place, the head (or cell) that opened it and how it closes. */
export type TablePropertyMenuAt = {
  propertyId: string; left: number; top: number; headerTop?: number;
  edges: { left: number; right: number }; trigger: HTMLElement; returnFocus: boolean; editing?: boolean;
  settingsOnly?: boolean; frameWidth?: number;
};

/**
 * An open column menu's upkeep. The property going away closes it. While it
 * is open, the head it came from keeps the lit background a pointer gives it,
 * wherever the pointer goes, so the column it belongs to shows. A rollup
 * cell's settings form lights no head.
 */
export function useTablePropertyMenuUpkeep(menu: TablePropertyMenuAt | null, property: GraphProperty | undefined,
  setMenu: Dispatch<SetStateAction<TablePropertyMenuAt | null>>) {
  useEffect(() => { if (menu && !property) setMenu(null); }, [menu, property, setMenu]);
  const head = menu && !menu.settingsOnly ? menu.trigger : null;
  // Set before the menu's first paint, so the head lights in the frame the menu opens in.
  useLayoutEffect(() => {
    if (!head) return;
    head.setAttribute("aria-expanded", "true");
    return () => head.removeAttribute("aria-expanded");
  }, [head]);
}
