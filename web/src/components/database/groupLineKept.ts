import { lineGroup } from "./viewGroupLines";

/**
 * The line a choice left on `place` stands on among the table's `lines` once
 * its row moved or went, `before` the lines it was chosen among: in a grouped
 * table the same line of the group it stood in, counted among that group's
 * lines — the group's last where it has fewer now — so a value sending the
 * row to another group, above or below, leaves the choice in its group, and
 * one emptying its group, which goes from the table then, leaves none chosen;
 * in a table with no groups the same line of the table, its last past the
 * end. -1 where none is chosen.
 */
export function groupLineKept(place: { line: string; row: number }, before: readonly string[], lines: readonly string[]): number {
  if (!lines.length) return -1;
  const group = lineGroup(place.line);
  if (group !== undefined) {
    const at = before[place.row] === place.line ? place.row : before.indexOf(place.line);
    const nth = at < 0 ? -1 : linesOfGroup(before, group).indexOf(at);
    const now = linesOfGroup(lines, group);
    if (nth >= 0) return now.length ? now[Math.min(nth, now.length - 1)] : -1;
  }
  return Math.min(place.row, lines.length - 1);
}

function linesOfGroup(lines: readonly string[], group: string) {
  const found: number[] = [];
  lines.forEach((line, index) => { if (lineGroup(line) === group) found.push(index); });
  return found;
}
