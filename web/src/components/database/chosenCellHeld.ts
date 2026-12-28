import { useEffect, useRef, type RefObject } from "react";
import { raiseHeldEditor } from "./heldEditorOverWindow";
import { cellTextField, fitCellEditor, noteCellHeight } from "./tableCellKeys";
import { cellLineName, cellOnNamedLine } from "./tableCellLine";
import { keepsViewChoice, VIEW_ADD_PRESS, VIEW_CHOICE_KEEPING_PRESS, VIEW_CHOICE_ROOT } from "./viewChoiceSteps";
import { escapeForWindowOver } from "./viewWindowEscape";
import { fieldEnter, fieldEscape, imeComposing, imeStarting } from "@/lib/fieldKeyBoundary";
import { shortcutModifierHeld } from "@/lib/keyboardShortcuts";
import { layerOpenOver } from "@/lib/overlayLayer";

/**
 * A table's chosen cell held apart from the focus: drawn chosen while the focus is on one of its view's
 * controls that keep a choice (VIEW_CHOICE_KEEPING_PRESS: a toolbar control that opens a window, a filter
 * pill, "N개 더 보기", the chosen view tab) or in the window that control opened, the keys that control doesn't
 * take going on to the cell. A row ticked and a filter pill ringed after Escape closed its window, Enter opens
 * the pill's window with the row's title cell drawn chosen under it, and Escape closes the window, the ring back
 * on the pill and the title cell still chosen; then ↓ chooses the cell under it, the ring staying, a letter goes
 * into the held title, and Escape chooses the cell's row, the ring gone. Enter on the ringed pill
 * with a title or text cell held opens the pill's window and draws the held cell's editor open as well, the
 * focus in the window: a letter typed goes into the window's field, the first Escape closes the editor, the
 * window staying, and the second the window, the ring back on the pill and the cell still held.
 * A window that leaves the focus on the page as it closes (⚡'s, by Escape)
 * leaves the cell chosen there too, taking the page's keys: ↓ chooses the
 * cell under it and a letter goes into it.
 */
export function holdChosenCell(cell: HTMLElement) {
  const grid = cell.closest('[role="grid"]');
  for (const other of grid?.querySelectorAll<HTMLElement>("[data-cell-held]") ?? []) {
    if (other !== cell) delete other.dataset.cellHeld;
  }
  cell.dataset.cellHeld = "true";
  if (grid) holding.set(grid, cell);
}

// By table, the cell it holds, its row gone from the table with it too.
const holding = new WeakMap<Element, HTMLElement>();

/**
 * Keeps the cell the table `grid` holds on the line named `line`
 * (viewGroupLines.ts) as its rows move: the one drawn there now, `keepDrawn`
 * where a long table leaves that line undrawn; none, and the cell is let go.
 * A choice held as a sort or a filter is picked in the window over it is on
 * its line, as any of this person's own changes leaves it.
 */
export function holdOnLine(grid: HTMLElement, line: string | undefined, keepDrawn: (line: string) => void) {
  const left = holding.get(grid);
  if (!left) return;
  let frames = 0;
  const hold = () => {
    if (holding.get(grid) !== left) return;
    const cell = cellOnNamedLine(grid, line, left.dataset.colIndex ?? "");
    if (cell) holdChosenCell(cell);
    else if (line === undefined || (frames += 1) === 10) letHeldCellGo(grid);
    else {
      if (frames === 1) keepDrawn(line);
      window.requestAnimationFrame(hold);
    }
  };
  hold();
}

/** The line the cell the table `grid` holds stands on, or stood on as its row left the table. */
export function heldCellLine(grid: HTMLElement): string | undefined {
  const cell = holding.get(grid);
  return cell && cellLineName(cell);
}

/** Lets the cell the table `grid` holds go, neither drawn chosen nor taking the keys. */
export function letHeldCellGo(grid: Element) {
  const cell = holding.get(grid);
  holding.delete(grid);
  if (cell) delete cell.dataset.cellHeld;
}

// One of the view's own controls that keep its choice, around the table `grid`; with `orAdd` its "+" too (VIEW_ADD_PRESS).
function keepingControl(at: EventTarget | null, grid: HTMLElement, orAdd = false) {
  const control = at instanceof Element ? at.closest<HTMLElement>(orAdd ? `${VIEW_CHOICE_KEEPING_PRESS}, ${VIEW_ADD_PRESS}` : VIEW_CHOICE_KEEPING_PRESS) : null;
  return control?.closest("[data-database-view]")?.contains(grid) ? control : null;
}

// The focus on the page itself, as a window that gives it to no control leaves it.
const onPage = (at: EventTarget | null) => !at || at === document.body || at === document.documentElement;

// The keys a ringed control leaves to the held cell: what types into it,
// clears it, moves the choice from it or lets it go (Enter, Space and Tab are
// the control's own).
function goesToCell(event: KeyboardEvent) {
  if (shortcutModifierHeld(event)) return false;
  // An input method's first key starts typing into the cell; its keys after it are the composition's.
  if (imeComposing(event)) return imeStarting(event);
  if (event.key.length === 1) return event.key !== " ";
  return event.key === "Backspace" || event.key === "Delete" || event.key === "Escape"
    || event.key === "ArrowUp" || event.key === "ArrowDown" || event.key === "ArrowLeft" || event.key === "ArrowRight";
}

// The held cell's editor drawn open without the focus, as its link window
// draws it (data-field-held, RichTextCellToolbar), over the control's window
// (heldEditorOverWindow.ts); how to close it, or null for a value edited
// otherwise (a choice's picker, a number's box).
function drawEditorOpen(cell: HTMLElement) {
  const field = cell.dataset.cellTyping === "text" ? cellTextField(cell) : null;
  if (!field) return null;
  noteCellHeight(cell);
  field.dataset.fieldHeld = "true";
  const lower = raiseHeldEditor(cell);
  if (!lower) fitCellEditor(cell);
  return () => { lower?.(); delete field.dataset.fieldHeld; };
}

/**
 * Holds the chosen cell of the table `grid` as the focus leaves it for its
 * view's control that keeps a choice (a press on it, or the focus put there),
 * lets it go at a press anywhere that keeps no view's choice or once a cell
 * takes the focus again, and hands it the keys typed on that control, or on
 * the page itself with no window open over it.
 */
export function useChosenCellHeld(gridRef: RefObject<HTMLElement | null>) {
  useEffect(() => {
    const grid = gridRef.current;
    if (!grid) return;
    const held = () => {
      const cell = grid.querySelector<HTMLElement>("[data-cell-held]");
      return cell?.isConnected ? cell : null;
    };
    // The held cell's editor drawn open by Enter on its control, until the
    // first Escape, a press or the cell let go.
    let closeEditor: (() => void) | null = null;
    const shutEditor = () => {
      window.removeEventListener("keydown", escape, true);
      const close = closeEditor;
      closeEditor = null;
      close?.();
    };
    // Ahead of the window's own Escape, which then closes it the next time.
    const escape = (event: KeyboardEvent) => {
      if (!fieldEscape(event) || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      shutEditor();
    };
    const letGo = () => {
      shutEditor();
      letHeldCellGo(grid);
    };
    // The press now, and whether it keeps the view's choice, as read before it acts: a view tab's
    // press shows another view, its tab then the chosen one, which a choice is kept for.
    let pressed: Element | null = null, pressKeeps = false;
    const press = (event: PointerEvent) => {
      pressed = event.target instanceof Element ? event.target : null;
      pressKeeps = Boolean(pressed && keepsViewChoice(pressed));
      window.requestAnimationFrame(() => { pressed = null; });
      shutEditor();
      // A row's "열기" into the side peek lets the cell go, as before it kept ticked rows for the peek.
      if (held() && !(pressed && pressKeeps && !pressed.closest('[data-table-row-open="side"]'))) letGo();
      const cell = document.activeElement;
      if (!(cell instanceof HTMLElement && cell.matches("[data-table-cell]") && grid.contains(cell))) return;
      // One that leaves the focus where it was ("N개 더 보기", the view bar's "+", data-press-keeps-focus) holds
      // the cell at once: its window takes the focus from the cell itself, and gives it back as it closes.
      if (pressed?.closest("[data-press-keeps-focus]") && keepingControl(pressed, grid, true)) holdChosenCell(cell);
    };
    // A press on such a control takes the focus to it, or in WebKit to nowhere; one that kept no
    // choice as it went down (another view's tab) holds nothing.
    const left = (event: FocusEvent) => {
      const cell = event.target instanceof HTMLElement && event.target.matches("[data-table-cell]") ? event.target : null;
      if (cell && (!pressed || pressKeeps) && keepingControl(event.relatedTarget ?? pressed, grid)) holdChosenCell(cell);
    };
    // The cell takes the key as its own, chosen again; from a control, moved on
    // by an arrow, the choice goes on held, the ring staying on the control.
    const pass = (event: KeyboardEvent, cell: HTMLElement, control: HTMLElement | null) => {
      cell.focus({ preventScroll: true });
      const copy = new KeyboardEvent("keydown", { key: event.key, code: event.code, shiftKey: event.shiftKey,
        repeat: event.repeat, bubbles: true, cancelable: true });
      cell.dispatchEvent(copy);
      if (copy.defaultPrevented) event.preventDefault();
      const chosen = document.activeElement;
      if (control && event.key.startsWith("Arrow") && chosen instanceof HTMLElement && chosen.matches("[data-table-cell]") && grid.contains(chosen)) {
        control.focus({ preventScroll: true });
      }
    };
    // From the page itself, ahead of the page's own keys (its blocks, a view's first row), while no window is open
    // over the table (one open keeps its keys and Escape, viewWindowEscape.ts).
    const pageKey = (event: KeyboardEvent) => {
      const cell = held();
      if (!cell || !onPage(event.target) || event.defaultPrevented || !goesToCell(event) || layerOpenOver(grid)) return;
      event.preventDefault();
      event.stopPropagation();
      pass(event, cell, null);
    };
    const keyDown = (event: KeyboardEvent) => {
      const cell = held(), control = cell && keepingControl(event.target, grid);
      if (!cell || !control || event.target !== control || event.defaultPrevented) return;
      // Enter is the control's own, its window opening, and draws the cell's editor open too.
      if (fieldEnter(event) && !event.metaKey && !event.ctrlKey && !event.altKey && !event.shiftKey) {
        shutEditor();
        closeEditor = drawEditorOpen(cell);
        if (closeEditor) window.addEventListener("keydown", escape, true);
        return;
      }
      // A window open over the view takes Escape first, the cell staying held (viewWindowEscape.ts).
      if (!goesToCell(event) || event.key === "Escape" && escapeForWindowOver(grid, event)) return;
      pass(event, cell, control);
    };
    document.addEventListener("pointerdown", press, true);
    grid.addEventListener("focusout", left);
    grid.addEventListener("focusin", letGo);
    window.addEventListener("keydown", pageKey, true);
    window.addEventListener("keydown", keyDown);
    return () => {
      shutEditor();
      document.removeEventListener("pointerdown", press, true);
      grid.removeEventListener("focusout", left);
      grid.removeEventListener("focusin", letGo);
      window.removeEventListener("keydown", pageKey, true);
      window.removeEventListener("keydown", keyDown);
    };
  }, [gridRef]);
  // A chosen cell is its view's: another view shown in the table's place, by
  // its tab, its "N개 더 보기" list or a key, lets it go, the cell neither drawn
  // chosen nor taking the keys.
  const shownView = useRef<string | null>(null);
  useEffect(() => {
    const grid = gridRef.current;
    const view = grid?.closest(`[${VIEW_CHOICE_ROOT}]`)?.getAttribute(VIEW_CHOICE_ROOT) ?? null;
    const was = shownView.current;
    shownView.current = view;
    if (!grid || was === null || view === was) return;
    letHeldCellGo(grid);
    const active = document.activeElement;
    if (active instanceof HTMLElement && active.matches("[data-table-cell]") && grid.contains(active)) active.blur();
  });
}
