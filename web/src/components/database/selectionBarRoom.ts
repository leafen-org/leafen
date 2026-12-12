import { createContext } from "react";

/**
 * The room a selected rows' bar gives its property buttons, measured by the
 * bar (TableSelectionToolbar): from its start to 8px before the first of the
 * view's tools it floats beside, less its count, "move to trash" and "…" with
 * their lines. Null until measured, or where no tool stands beside it: then
 * the buttons take the bar's widest.
 */
export const SelectionBarRoomContext = createContext<number | null>(null);

/** The space a bar keeps before the view's first tool. */
export const SELECTION_BAR_TOOLS_GAP = 8;

/**
 * Where a bar's start is, and the edge of the first view tool facing it, both
 * counted along the reading direction: the room between them. A tool hidden
 * (no box) or behind the bar's start is not beside it.
 */
export function roomBesideTools(tools: HTMLElement | null, sign: 1 | -1, barStart: number) {
  if (!tools) return null;
  let edge = Infinity;
  for (const tool of tools.querySelectorAll<HTMLElement>("button, [role=button]")) {
    const rect = tool.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) continue;
    const facing = sign === 1 ? rect.left : -rect.right;
    if (facing > barStart) edge = Math.min(edge, facing);
  }
  return Number.isFinite(edge) ? edge - SELECTION_BAR_TOOLS_GAP - barStart : null;
}
