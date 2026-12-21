import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent, type RefObject } from "react";
import { nextTableCell, type TablePart } from "./tableInteractionModel";
import { cellRow } from "./tableCellLine";
import { tablePasteArea } from "./tableCellPaste";
import { rangeAfterMove, rangeCells, rangeOf, type CellPoint, type CellRange, type RangeCells } from "./tableCellRangeModel";
import type { LinesMoved } from "./linesMoved";
import { chordLetter, primaryModifier } from "@/lib/keyboardShortcuts";
import { useViewSwitchLetsGo } from "./viewPanel";
import { arrowAlongRow } from "@/lib/readingDirection";

export type { CellPoint, RangeCells };

function cellAt(grid: HTMLElement | null, lines: readonly string[], x: number, y: number): CellPoint | null {
  const cell = document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-table-cell]");
  if (!cell || !grid?.contains(cell)) return null;
  const row = cellRow(cell, lines), column = Number(cell.dataset.colIndex);
  return row >= 0 && Number.isFinite(column) ? { row, column } : null;
}

const ARROWS = new Set(["ArrowDown", "ArrowLeft", "ArrowRight", "ArrowUp"]);

/**
 * A table's range of cells: Shift and the arrow keys grow it from the chosen
 * cell, which keeps its ring, and pressing a cell and moving onto others makes
 * one; its other cells take the chosen cell's faint blue. Escape turns it into
 * its rows chosen, Delete and Backspace clear its cells (one ⌘Z), ⌘C copies
 * them, ⌘X copies and clears them, a letter writes the chosen cell alone. The
 * chosen cell's corner dot pulled up or down gives its value to the cells it
 * passes over, which then are the range; a paste's cells are too (paste). A
 * table's and a timeline's table's ranges are this one piece. A range keeps to
 * the part of the table its chosen cell stands in, a grouped table's group
 * (`part`, tablePart): the keys stop at its edge and the pointer over another
 * group's rows is not followed. Another view shown in its place lets it go,
 * the new view and the one come back to drawing none (useViewSwitchLetsGo):
 * its lines are that view's, another's rows standing on them.
 * It is held by its rows' and its columns' names (tableCellRangeModel.ts):
 * rows someone else brings in, takes away or moves change none of the rows it
 * covers, and a press held meanwhile goes on from the cell it began on. This
 * person's own change leaves it on its lines (`moved`, linesMoved.ts).
 */
export function useTableCellRange(options: {
  gridRef: RefObject<HTMLElement | null>;
  /** The table's lines in order (viewGroupLines.ts), and its columns' properties. */
  lines: readonly string[];
  columns: readonly string[];
  moved: RefObject<LinesMoved>;
  /** The lines of the part of the table a line stands in. */
  part(line: number): TablePart;
  focusCell(row: number, column: number): void;
  onRows(rows: readonly number[]): void;
  onClear(cells: RangeCells): void;
  onCopy(cells: RangeCells): void;
  onFill(from: CellPoint, rows: readonly number[]): void;
}) {
  const [range, setRange] = useState<CellRange | null>(null);
  const latest = useRef(options);
  latest.current = options;
  const stopDrag = useRef<(() => void) | null>(null);
  useEffect(() => () => stopDrag.current?.(), []);
  useViewSwitchLetsGo(options.gridRef, () => { stopDrag.current?.(); setRange(null); });
  const { lines, columns, moved } = options, columnsKey = columns.join("\n");
  useLayoutEffect(() => {
    const { before, here } = moved.current;
    // Read as it is by then: another view shown in the table's place let it go just before.
    if (range && before !== lines) setRange((current) => current && rangeAfterMove(current, before, lines, here));
  }, [lines, moved]); // eslint-disable-line react-hooks/exhaustive-deps
  // Within the lines of its part as they are now: a paste's rows still to come, or taken back by ⌘Z, are no lines of it.
  const cells = useMemo(() => range && rangeCells(range, lines, columnsKey.split("\n"), latest.current.part), [range, lines, columnsKey]);
  // Its rows, where others stand among them, by their places: each cell drawn asks, and walked them all.
  const scattered = useMemo(() => cells && !cells.whole ? new Set(cells.rows) : null, [cells]);

  const make = (anchor: CellPoint, focus: CellPoint) => setRange(rangeOf(anchor, focus, latest.current.lines, latest.current.columns));

  function inRange(row: number, column: number) {
    return Boolean(cells && column >= cells.left && column <= cells.right && row >= cells.rows[0] && row <= cells.rows[cells.rows.length - 1]
      && (!scattered || scattered.has(row)));
  }

  /** Handles a key on a chosen cell; true when the range took it. */
  function keyDown(event: KeyboardEvent<HTMLElement>, row: number, column: number) {
    const command = primaryModifier(event);
    if (event.shiftKey && !command && !event.altKey && ARROWS.has(event.key)) {
      const from = cells ?? { anchor: { row, column }, focus: { row, column } };
      const { first, end } = latest.current.part(from.anchor.row);
      // ← and → as the screen shows the columns, as a chosen cell's arrows do (chosenCellAfterKey).
      const step = arrowAlongRow(event.key, event.currentTarget) as "ArrowDown" | "ArrowLeft" | "ArrowRight" | "ArrowUp";
      const focus = nextTableCell({ ...from.focus, first, rows: end, columns: latest.current.columns.length, key: step });
      event.preventDefault();
      make(from.anchor, focus);
      return true;
    }
    if (!cells) {
      // A chosen cell copies its value as shown when ⌘C is pressed on the cell itself
      // rather than on words being edited in it; ⌘X copies it and clears it.
      const letter = chordLetter(event);
      if (command && !event.shiftKey && !event.altKey && (letter === "c" || letter === "x") && event.target === event.currentTarget) {
        const cell = { rows: [row], left: column, right: column };
        latest.current.onCopy(cell);
        if (letter === "x") latest.current.onClear(cell);
        return stop(event);
      }
      return false;
    }
    if (event.key === "Escape" && !command && !event.shiftKey) {
      latest.current.onRows(cells.rows);
    } else if ((event.key === "Delete" || event.key === "Backspace") && !command && !event.shiftKey && !event.altKey) {
      latest.current.onClear(cells);
      return stop(event);
    } else if (command && !event.shiftKey && !event.altKey && (chordLetter(event) === "c" || chordLetter(event) === "x")) {
      // ⌘X copies them and clears them as Delete does, the range staying.
      latest.current.onCopy(cells);
      if (chordLetter(event) === "x") latest.current.onClear(cells);
      return stop(event);
    } else if (command || event.key === "Shift" || event.key === "Meta" || event.key === "Control" || event.key === "Alt") {
      // ⌘Z and the other commands leave it.
      return false;
    }
    setRange(null);
    return event.key === "Escape" ? stop(event) : false;
  }

  function stop(event: KeyboardEvent<HTMLElement>) {
    event.preventDefault();
    event.stopPropagation();
    return true;
  }

  // Pressing a cell lets any range go; moving on to another cell while
  // pressed makes one from it, the pressed cell chosen.
  function pointerDown(event: PointerEvent<HTMLElement>, row: number, column: number) {
    if (event.button !== 0 || event.pointerType !== "mouse" || event.shiftKey || event.metaKey || event.ctrlKey) return;
    setRange(null);
    follow(event, row, (from, at) => {
      if (at.row === from && at.column === column) return;
      window.getSelection()?.removeAllRanges();
      const active = document.activeElement as HTMLElement | null;
      if (!active?.matches("[data-table-cell]")) latest.current.focusCell(from, column);
      make({ row: from, column }, at);
    });
  }

  function fillPointerDown(event: PointerEvent<HTMLElement>, row: number, column: number) {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    // The lines it passed over as they then stood: one that comes among them later takes no value.
    let passed = new Set<string>();
    follow(event, row, (from, at) => {
      passed = new Set(latest.current.lines.slice(Math.min(from, at.row), Math.max(from, at.row) + 1));
      make({ row: from, column }, { row: at.row, column });
    }, (from) => {
      const rows = latest.current.lines.flatMap((line, at) => at !== from && passed.has(line) ? [at] : []);
      if (rows.length) latest.current.onFill({ row: from, column }, rows);
    });
  }

  // The pointer pressed on a line's cell, followed over the cells of that line's part of the table; where the line
  // stands now is told with each, the rows over it coming and going meanwhile, and the press ends with its row.
  function follow(event: PointerEvent<HTMLElement>, row: number, move: (from: number, at: CellPoint) => void, done?: (from: number) => void) {
    stopDrag.current?.();
    const pointerId = event.pointerId, line = latest.current.lines[row];
    const onMove = (next: globalThis.PointerEvent) => {
      if (next.pointerId !== pointerId || (next.buttons & 1) === 0) return;
      const { gridRef, lines } = latest.current, at = cellAt(gridRef.current, lines, next.clientX, next.clientY), from = lines.indexOf(line);
      if (!at || from < 0) return;
      const part = latest.current.part(from);
      if (at.row >= part.first && at.row < part.end) move(from, at);
    };
    const onUp = (next: globalThis.PointerEvent) => {
      if (next.pointerId !== pointerId) return;
      stopDrag.current?.();
      const from = latest.current.lines.indexOf(line);
      if (from >= 0) done?.(from);
    };
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", onUp);
    stopDrag.current = () => {
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
      window.removeEventListener("pointercancel", onUp);
      stopDrag.current = null;
    };
  }

  /** A range starts at the chosen cell; another cell chosen lets it go. */
  function chosen(row: number, column: number) {
    if (range && (range.anchor.line !== latest.current.lines[row] || range.anchor.column !== latest.current.columns[column])) setRange(null);
  }

  /**
   * Where a paste on the chosen cell goes (tablePasteArea): over the range, or
   * from the cell; the cells it fills become the range, rows it makes past the
   * part's last line too as they come (rangeCells). `rows` are the lines each of
   * its lines is written on: the range's own rows first, then those under them.
   */
  function paste(row: number, column: number, copied: readonly (readonly string[])[]) {
    const area = tablePasteArea(copied, { row, column }, cells);
    const covered = cells?.rows ?? [row], { end } = latest.current.part(area.row), last = covered[covered.length - 1];
    const rows = [...covered, ...Array.from({ length: Math.max(0, end - last - 1) }, (_, at) => last + 1 + at)].slice(0, area.lines.length);
    const bottom = area.lines.length > rows.length ? end - 1 + area.lines.length - rows.length : rows[rows.length - 1];
    const right = Math.min(latest.current.columns.length - 1, area.column + Math.max(1, ...area.lines.map((line) => line.length)) - 1);
    // The chosen cell stays the range's own end where the paste covers it; else the paste's first cell is chosen.
    const inside = row >= area.row && row <= bottom && column >= area.column && column <= right;
    if (!inside) latest.current.focusCell(area.row, area.column);
    const anchor = inside ? { row, column } : { row: area.row, column: area.column };
    const focus = { row: anchor.row === area.row ? bottom : area.row, column: anchor.column === area.column ? right : area.column };
    if (focus.row === anchor.row && focus.column === anchor.column) setRange(null);
    // Over a range with others' rows among its own, its own stay the range.
    else if (!cells || cells.whole || area.lines.length !== covered.length) make(anchor, focus);
    return { ...area, rows };
  }

  return { cells, inRange, keyDown, pointerDown, fillPointerDown, paste, chosen, clear: () => setRange(null) };
}
