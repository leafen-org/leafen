import type { Page } from "@/lib/types";

/** The rows above a row, nearest first, by the sub-item parent each names; a chain that comes back on itself stops. */
function rowsAbove(pagesById: Readonly<Record<string, Page | undefined>>, rowId: string) {
  const above: string[] = [], seen = new Set([rowId]);
  for (let id = pagesById[rowId]?.subitemParentId; id && !seen.has(id); id = pagesById[id]?.subitemParentId) {
    seen.add(id);
    above.push(id);
  }
  return above;
}

/** Why a Parent item or Sub-items pick would put a row under itself. */
export type SubitemPickCycle = "self" | "related" | "loop";

/**
 * Whether picking `pickedId` as the row's Parent item, or as one of its
 * Sub-items, would put a row under itself, and how: the row itself; a row
 * already right over or under it ("related" — its own sub-item as its
 * parent, its own parent as its sub-item); or one further over or under it
 * ("loop"). The server refuses each too; the picker says why before
 * sending.
 */
export function subitemPickCycle(pagesById: Readonly<Record<string, Page | undefined>>, rowId: string, pickedId: string,
  side: "parent" | "children"): SubitemPickCycle | null {
  if (pickedId === rowId) return "self";
  const [lower, upper] = side === "parent" ? [pickedId, rowId] : [rowId, pickedId];
  const above = rowsAbove(pagesById, lower);
  const at = above.indexOf(upper);
  return at < 0 ? null : at === 0 ? "related" : "loop";
}
