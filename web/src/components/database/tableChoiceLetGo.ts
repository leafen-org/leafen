import { lineGroup } from "./viewGroupLines";
import { cellOnNamedLine } from "./tableCellLine";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { chooseCellByKey } from "./tableCellReveal";

/**
 * Lets a table's chosen cell go because its row went by someone else's hand —
 * trashed, moved away, out of the view by a value they gave it, or past the
 * rows the table first shows by those they made — the focus staying in the
 * table: on the table itself, where Delete, a letter and a paste write
 * nothing, no other row having been chosen. The arrows go on from where the
 * row stood among the table's lines then (`before`), in the column it was
 * chosen in: ↓ to the nearest row that stood under it and still shows (`now`),
 * ↑ to the nearest over it, in its group; where that side has none, to the
 * other's.
 */
export function letGoIntoTable(grid: HTMLElement, gone: { line: string; column: number }, before: readonly string[], now: () => readonly string[]) {
  const group = lineGroup(gone.line), at = before.indexOf(gone.line);
  const near = (shown: ReadonlySet<string>, step: 1 | -1) => {
    for (let index = at + step; at >= 0 && index >= 0 && index < before.length && lineGroup(before[index]) === group; index += step) {
      if (shown.has(before[index])) return before[index];
    }
    return null;
  };
  const keyDown = (event: KeyboardEvent) => {
    if (event.target !== grid || event.defaultPrevented || event.shiftKey || event.altKey || event.metaKey || event.ctrlKey || imeComposing(event)
      || !event.key.startsWith("Arrow")) return;
    const shown = new Set(now()), first = event.key === "ArrowUp" ? -1 : 1, line = near(shown, first) ?? near(shown, first === 1 ? -1 : 1);
    const cell = line && cellOnNamedLine(grid, line, gone.column);
    if (!cell) return;
    event.preventDefault();
    event.stopPropagation();
    chooseCellByKey(cell);
  };
  const left = (event: FocusEvent) => {
    if (event.target !== grid) return;
    grid.removeEventListener("keydown", keyDown);
    grid.removeEventListener("focusout", left);
    grid.removeAttribute("tabindex");
    grid.style.removeProperty("outline");
  };
  grid.tabIndex = -1;
  // Nothing is chosen: the table it waits on draws no edge.
  grid.style.outline = "none";
  grid.addEventListener("keydown", keyDown);
  grid.addEventListener("focusout", left);
  grid.focus({ preventScroll: true });
}
