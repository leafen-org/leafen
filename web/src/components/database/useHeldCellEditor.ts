import { useContext, useEffect, useLayoutEffect, useReducer, useRef, useState, type RefObject } from "react";
import type { GraphRow } from "@/contentGraph";
import { standBack, type CellPickerHold } from "./cellPickerHold";
import { HeldRowSourceContext } from "./heldRowSource";
import { dropCaretsLeftInRows } from "./rowsCaret";
import { lineRowId } from "./viewGroupLines";

/** How a row of the table was last drawn, to draw it again out of sight. */
export type HeldRowDrawing<T> = { key: string; item: T; displayIndex: number; index: number };

type Held<T> = { line: string; box: HTMLElement; at?: { top: number; left: number }; drawn?: HeldRowDrawing<T>; seen: boolean; out: boolean; gone?: boolean;
  /** Held by a picker open from it, not by its field's focus. */
  picker?: boolean };

const FIELD = "input, textarea, [contenteditable=\"true\"]";
const ROW = "[data-table-line], [data-timeline-table-line]";
const lineOf = (row: HTMLElement | null | undefined) => row?.dataset.tableLine ?? row?.dataset.timelineTableLine;

// The row line whose value's editor over its cell holds `target`, a phone's too.
function editorRow(target: EventTarget | null) {
  if (!(target instanceof HTMLElement) || !target.matches(FIELD)) return null;
  return target.closest("[data-cell-editor]")?.closest<HTMLElement>(ROW) ?? null;
}

// An editor box no more held: over its own cell when it opens next.
function release(held: { box: HTMLElement } | null) {
  if (!held) return;
  delete held.box.dataset.cellEditorHeld;
  standBack(held.box);
}

/**
 * A value's editor over a table's cell stays where it opened while its row
 * moves away (a sort its new value changes, another group) or leaves the view
 * (a filter it no longer meets), by its own first digit or pick or by someone
 * else's edit, still taking what is typed or picked: a field in the cell, and
 * a window opened from it — a tag's, a person's, a relation's, a date's, a
 * file's, a formula's (`hold`, cellPickerHold.ts). The table draws the row on
 * while it holds the editor, out of sight where the view has none
 * (`outOfView`), as its row is now, and stands the editor back where it opened
 * (--cell-editor-hold-x, -y); the moved row's cell shows its value
 * meanwhile (`movedColumn`): a number moved to line 6 shows there under the
 * box still on line 1. A row gone from the rows the table is drawn from —
 * trashed, archived, deleted, by an automation or someone else — takes its
 * editor with it. A row under two groups holds it on the line it opened on
 * (viewGroupLines.ts). A table's and a timeline's table's (TableGrid,
 * TimelineTableRows); a card's and a list row's stands over its view
 * (CardValueEditorHost).
 */
export function useHeldCellEditor<T>(listRef: RefObject<HTMLElement | null>) {
  const inSource = useContext(HeldRowSourceContext);
  const held = useRef<Held<T> | null>(null);
  // Each line as drawn last, for one held before another drawing.
  const lines = useRef(new Map<string, HeldRowDrawing<T>>());
  const [, redraw] = useReducer((count: number) => count + 1, 0);
  // The held editor's row and column ("row\ncolumn") while it stands back from its cell, else "".
  const [moved, setMoved] = useState("");
  const [{ letGo, take }] = useState(() => ({
    take(row: HTMLElement, box: HTMLElement, picker: boolean) {
      release(held.current);
      standBack(box);
      const line = lineOf(row) ?? "", at: Held<T> = { line, box, seen: true, out: false, drawn: lines.current.get(line), picker };
      held.current = at;
      // Where it opened, read once the frame is laid out rather than laying
      // it out early at the press (fitCellEditor), before any key moves it.
      if (typeof ResizeObserver === "undefined") return at;
      const laidOut = new ResizeObserver(() => {
        laidOut.disconnect();
        if (held.current === at && row.isConnected) at.at = { top: row.offsetTop, left: row.offsetLeft };
      });
      laidOut.observe(row);
      return at;
    },
    letGo(was: Held<T>) {
      if (held.current !== was) return;
      held.current = null;
      release(was);
      setMoved("");
      if (was.out) redraw();
    },
  }));
  // A window opened from a cell holds its row till it closes.
  const [hold] = useState<CellPickerHold>(() => (opener: Element | null | undefined) => {
    const box = opener?.closest<HTMLElement>("[data-cell-editor]"), row = box?.closest<HTMLElement>(ROW);
    if (!box || !row || !listRef.current?.contains(row)) return undefined;
    const at = take(row, box, true);
    return () => letGo(at);
  });
  useEffect(() => {
    const list = listRef.current;
    if (!list) return undefined;
    const onFocusIn = (event: FocusEvent) => {
      const row = editorRow(event.target);
      // Given back to the same editor once its row moved in the page: it stays where it opened.
      const box = (event.target as HTMLElement).closest<HTMLElement>("[data-cell-editor]");
      if (!row || !box || (held.current?.line === lineOf(row) && !held.current?.picker)) return;
      take(row, box, false);
      // Marked while held, its row out of sight though the focus is lost a moment as its row is moved.
      box.dataset.cellEditorHeld = "true";
    };
    const onFocusOut = (event: FocusEvent) => {
      const was = held.current;
      if (!was || was.picker || lineOf(editorRow(event.target)) !== was.line) return;
      // A row moved in the page gives the focus back in the same drawing.
      queueMicrotask(() => { if (lineOf(editorRow(document.activeElement)) !== was.line) letGo(was); });
    };
    list.addEventListener("focusin", onFocusIn);
    list.addEventListener("focusout", onFocusOut);
    // An editor left leaves no caret in the rows (rowsCaret.ts).
    const stopCarets = dropCaretsLeftInRows(list);
    return () => {
      list.removeEventListener("focusin", onFocusIn);
      list.removeEventListener("focusout", onFocusOut);
      stopCarets();
    };
  }, [letGo, listRef, take]);
  // Stood back where it opened, in the drawing that moved its row, before it is painted;
  // its row's cell, then left without it, drawn again with its value in the same frame.
  useLayoutEffect(() => {
    // Its row gone from its source, the editor went with it this drawing: held no more.
    if (held.current?.gone) {
      release(held.current);
      held.current = null;
      if (moved) setMoved("");
      return;
    }
    const now = held.current, opened = now?.at;
    const row = now?.box.isConnected ? now.box.closest<HTMLElement>(ROW) : null;
    const x = opened && row ? opened.left - row.offsetLeft : 0, y = opened && row ? opened.top - row.offsetTop : 0;
    if (now && opened && row) standBack(now.box, x, y);
    const column = now?.box.closest<HTMLElement>("[data-table-cell]")?.dataset.colIndex;
    // A window's cell shows its value itself.
    const away = now && !now.out && !now.picker && (x || y) && column !== undefined ? `${now.line}\n${column}` : "";
    if (away !== moved) setMoved(away);
  });
  return {
    /** Holds the row a window opens from (CellPickerHoldContext). */
    hold,
    /** A drawing of the table begins: which rows it draws is yet to be seen. */
    begin() {
      lines.current = new Map();
      if (held.current) held.current.seen = false;
    },
    /** A row's line drawn in the view, kept to draw it on out of sight once the view has it no more. */
    drawn(line: string, drawing: HeldRowDrawing<T>) {
      lines.current.set(line, drawing);
      const at = held.current;
      if (at?.line !== line) return;
      at.drawn = drawing;
      at.seen = true;
    },
    /** The column of `line` whose editor stands back where it opened, its cell showing the value under it. */
    movedColumn(line: string): number | undefined {
      const at = moved.lastIndexOf("\n");
      return moved && moved.slice(0, at) === line ? Number(moved.slice(at + 1)) : undefined;
    },
    /** The row holding the editor that this drawing's view has no more: as last drawn, and as it is now (`row`), what was picked in it since. */
    outOfView(): HeldRowDrawing<T> & { row?: GraphRow } | null {
      const at = held.current;
      if (at) at.out = !at.seen && Boolean(at.drawn);
      const row = at?.out ? inSource?.(lineRowId(at.line)) : undefined;
      if (at?.out && inSource && !row) at.gone = true;
      return at?.out && !at.gone ? { ...at.drawn!, row } : null;
    },
  };
}
