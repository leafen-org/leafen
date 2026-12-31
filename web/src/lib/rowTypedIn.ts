import { useRef, useSyncExternalStore } from "react";
import type { GraphRow } from "@/contentGraph";
import { noteRowTypedHere } from "@/lib/rowsChangedHere";
import { replaceItems } from "@/lib/rowsReplaced";

/*
 * The row whose name or text is being typed in its field now, as it was when
 * that typing began. What is typed is the row's value at each key
 * (rowValuesTyped.ts), and a view's filters and groups read that value: a row
 * typed out of its filter, or into another group, left its field's place
 * mid-word and the rest of the word went nowhere. Until its field lets go of
 * the caret it stays where it stood — shown while its filter kept it as the
 * typing began, in the group it was in (viewRowProjection.ts,
 * tableGroupValues.ts) — and the views then place it again by its value
 * (useRowsAfterTyping).
 */
let held: { row: GraphRow; field: Element } | null = null;
// The row whose typing ended last, a new object each time.
let ended: { rowId: string } | null = null;
let listening = false;
const listeners = new Set<() => void>();

// A field with the caret, or a table's chosen cell taking an input method's letters itself (chosenCellText.ts).
function editable(element: Element | null): element is HTMLElement {
  return element instanceof HTMLElement && (element.isContentEditable || element.matches("input, textarea, [data-cell-takes-text]"));
}

function letGo() {
  if (!held) return;
  ended = { rowId: held.row.id };
  noteRowTypedHere(held.row.id);
  held = null;
  for (const listener of [...listeners]) listener();
}

function listen() {
  if (listening) return;
  listening = true;
  // A field moved with its row — sorted by the name typed — has the caret
  // again by the end of that drawing. Its own saving, as it is left, comes first.
  // A chosen cell's typing goes on in the cell's own field.
  const left = () => queueMicrotask(() => {
    if (held && (!held.field.isConnected || !held.field.contains(document.activeElement))) letGo();
  });
  for (const type of ["focusout", "focusin", "pointerdown"]) document.addEventListener(type, left);
}

/** Holds the row typed in, as it is before the change being written, till the field with the caret lets go of it. */
export function holdRowTypedIn(row: GraphRow | undefined): void {
  if (held && held.row.id === row?.id) return;
  letGo();
  const field = typeof document === "undefined" ? null : document.activeElement;
  if (!row || !editable(field)) return;
  listen();
  held = { row, field };
}

/** The row typed in now as its typing began, or none; with an ID, that row alone. */
export function rowTypedOn(rowId?: string): GraphRow | undefined {
  return held && (rowId === undefined || held.row.id === rowId) ? held.row : undefined;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/** The rows, the one whose typing just ended made anew among them, so each view places it again — its filters, sorts and groups. */
export function useRowsAfterTyping(rows: readonly GraphRow[]): readonly GraphRow[] {
  const last = useSyncExternalStore(subscribe, () => ended, () => null);
  const kept = useRef<{ ended: typeof ended; from?: readonly GraphRow[]; rows?: readonly GraphRow[] }>({ ended: last });
  if (kept.current.ended !== last) {
    const at = last ? rows.findIndex(({ id }) => id === last.rowId) : -1;
    kept.current = at < 0 ? { ended: last } : { ended: last, from: rows, rows: replaceItems(rows, new Map([[at, { ...rows[at] }]])) };
  }
  return kept.current.from === rows ? kept.current.rows! : rows;
}
