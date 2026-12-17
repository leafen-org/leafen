import { useContext, useLayoutEffect, useRef, type RefObject } from "react";
import { rowChangedHere, viewArrangedHere } from "@/lib/rowsChangedHere";
import { HeldRowSourceContext, type HeldRowSource } from "./heldRowSource";
import { lineGroup, lineRowId } from "./viewGroupLines";

/** A table's lines as they were drawn before these, and whether this person's own change is all that moved them. */
export type LinesMoved = { before: readonly string[]; here: boolean };

/**
 * Whether the rows changed here are all that came, went or moved between two
 * drawings of a table's lines: the other lines read the same in both. One
 * change of someone else's among them, and the lines moved by their hand.
 */
function onlyRowsChangedHere(before: readonly string[], lines: readonly string[], source: HeldRowSource | null) {
  const known = new Map<string, boolean>();
  const here = (line: string) => {
    const rowId = lineRowId(line);
    let own = known.get(rowId);
    if (own === undefined) known.set(rowId, own = rowChangedHere(rowId, source ? { row: source(rowId) } : undefined));
    return own;
  };
  let was = 0, now = 0;
  while (was < before.length || now < lines.length) {
    if (was < before.length && now < lines.length && before[was] === lines[now]) { was += 1; now += 1; }
    else if (was < before.length && here(before[was])) was += 1;
    else if (now < lines.length && here(lines[now])) now += 1;
    else return false;
  }
  return true;
}

/**
 * A table's lines (viewGroupLines.ts) as they change from one drawing to the
 * next, said once for what is chosen in it: its chosen cell
 * (useChosenCellOutlivesRow) and its range of cells (useTableCellRange), whose
 * own effects on `lines` read it after this one. An order this person gave the
 * view counts once, for the first lines it moves.
 */
export function useLinesMoved(lines: readonly string[]): RefObject<LinesMoved> {
  const source = useContext(HeldRowSourceContext);
  const drawn = useRef(lines), moved = useRef<LinesMoved>({ before: lines, here: true }), arranged = useRef<number | null>(null);
  useLayoutEffect(() => {
    const before = drawn.current;
    drawn.current = lines;
    const order = viewArrangedHere();
    let here = onlyRowsChangedHere(before, lines, source);
    if (!here && order !== null && order !== arranged.current) {
      arranged.current = order;
      here = true;
    }
    moved.current = { before, here };
  }, [lines, source]);
  return moved;
}

/** Where a line stands among `lines`: itself, or, its row under another group now, that row's first line; -1 where the row shows no more. */
export function lineNow(line: string, lines: readonly string[]): number {
  const at = lines.indexOf(line);
  if (at >= 0 || lineGroup(line) === undefined) return at;
  const rowId = lineRowId(line);
  return lines.findIndex((candidate) => lineRowId(candidate) === rowId);
}
