// A table's cells take the keys: a value's editor left with Escape or Enter
// keeps its cell chosen, the arrow keys move from it (TableGrid), Enter on a
// chosen cell edits its value, and typing on it starts editing with what was
// typed: a title's, a text's, a number's, a link's, an email's or a phone
// number's editor opens with it in place of the value, a choice's, a person's
// or a relation's picker opens with it in its search, and a checkbox, a date
// or files take no typing. Backspace and Delete clear a chosen cell's value,
// which the page's ⌘Z brings back.

import { requestPageUndo, requestPageUndoBegun } from "../editor/pageUndo";
import { editorCommandOwner } from "../editor/editorScope";
import { chordLetter, primaryModifier, shortcutModifierHeld } from "@/lib/keyboardShortcuts";
import { focusOpener } from "@/lib/overlayLayer";
import { sheetGivesFocusBackFor } from "../shell/sheetFocusReturn";
import { liveCellField } from "./RichTextCellShown";
import { CELL_CONTROL, keepCellChosen } from "./tableCellKeptChosen";
import { carryChoiceWithRow } from "./tableChoiceCarried";
import { showFieldEnd } from "@/lib/fieldEnd";
import { fieldAsleep } from "@/lib/sleepingFields";
import { imeComposing } from "@/lib/fieldKeyBoundary";
import { keepPhoneCellBoxInSight } from "./phoneCellBoxInSight";
import { cellBoxIntoWindow } from "./cellBoxInWindow";
import { closeFieldForStep, noteLetterOpened, noteStep, steppedBackToChosen } from "./tableCellUndoneChoice";
import { releaseCellComposition } from "./cellCompositionRelease";
import { writeFieldWords } from "./cellFieldWords";
import { growWithWords, noteWrappedCell } from "./wrappedCellGrowth";
export { chooseCellByKey } from "./tableCellReveal";
export { keepCellChosen } from "./tableCellKeptChosen";
import { revealOpenedCell } from "./tableCellReveal";
import { pointersDown, whenPointersLetGo } from "@/lib/openingPress";
/**
 * ⌘Z and ⌘⇧Z in a cell's text step the page's history, where what was typed
 * is a step and the row made before it another: the first takes the words
 * back, the next the row. Whether the page took the step; a table on no
 * page's editor keeps its field's own.
 * Only the cell's own text: a window opened from it and drawn over the page
 * (the formula editor, a comment's field) hears its keys through the cell
 * but keeps its own ⌘Z while open.
 */
export function stepsPageHistory(cell: HTMLElement, event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey" | "target" | "isComposing">) {
  const key = chordLetter(event);
  if (!primaryModifier(event) || event.altKey || imeComposing(event) || (key !== "z" && key !== "y")) return false;
  if (!(event.target instanceof HTMLElement) || event.target === cell || !event.target.isContentEditable || !cell.contains(event.target)) return false;
  const pageId = cell.closest<HTMLElement>("[data-page-id]")?.dataset.pageId;
  if (!pageId) return false;
  // A field that holds the caret doesn't take a value from outside: the step closes
  // it, and the caret goes back into the cell at the end of what it now holds —
  // unless the step took back the letter that opened it on the chosen cell: the
  // cell stays chosen (tableCellUndoneChoice.ts).
  const field = event.target, redo = event.shiftKey || key === "y";
  const opened = closeFieldForStep(cell, field);
  // What it left is read two frames after the step began, its turn come (tableCellUndoneChoice.ts).
  const begun = requestPageUndoBegun(pageId, redo);
  if (begun) {
    const press = noteStep(cell, opened, redo);
    keepCellChosen(cell, false, true);
    void begun.then(() => window.requestAnimationFrame(() => window.requestAnimationFrame(() => {
      const chosen = cell.isConnected && document.activeElement === cell;
      if (!steppedBackToChosen(cell, chosen, press) && chosen) editChosenCell(cell);
    })));
    return true;
  }
  field.focus();
  return false;
}

/**
 * ⌘Z and ⌘⇧Z in a value's open editor, on none of its own fields, step the
 * history of the page holding the value, the editor staying open with what
 * the step left: a file dragged to another place goes back. A field keeps
 * its own. Whether the page took the step.
 */
export function editorStepsPageHistory(opener: HTMLElement | null, event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey" | "target" | "isComposing">) {
  const key = chordLetter(event);
  if (!primaryModifier(event) || event.altKey || imeComposing(event) || (key !== "z" && key !== "y")) return false;
  if (event.target instanceof HTMLElement && (event.target.isContentEditable || event.target.matches("input, textarea, select"))) return false;
  // The page whose editor the keys go to from where the editor was opened: a
  // peek's own for a value in a peek, else the page holding the table.
  const pageId = editorCommandOwner()?.getAttribute("data-editor-page") || opener?.closest<HTMLElement>("[data-page-id]")?.dataset.pageId;
  return Boolean(pageId) && requestPageUndo(pageId!, event.shiftKey || key === "y");
}

/**
 * A press into a cell's text that doesn't hold the caret yet leaves it at the
 * end of that text; the next press puts it there.
 * A row page's text value too, in a side peek, a centred one and the full
 * page.
 * Only the cell's own text: a press on its "열기" or its room reaches no text
 * of the page around the table.
 * A finger's quick second tap there, a double tap, leaves it so too (tableCellDoubleTap.ts).
 * A press that handed the writing to another field — the box a wiki's "⋯"
 * value is written in over its line (ValueEditorBox.tsx) — leaves that
 * field its own caret: the pressed text taking the caret back took the focus
 * from the box, which closed, and the next letters went to a line its first
 * letter had moved to the bar.
 */
export function caretAtEndOfPressedText(event: { button: number; target: EventTarget; currentTarget: Element }) {
  const field = event.target instanceof Element ? event.target.closest<HTMLElement>("[contenteditable=\"true\"]") : null;
  if (!field || !event.currentTarget.contains(field) || event.button !== 0 || field.contains(document.activeElement)) return;
  window.addEventListener("click", () => {
    const active = document.activeElement;
    if (active instanceof HTMLElement && !field.contains(active) && takesText(active)) return;
    const selection = window.getSelection();
    selection?.selectAllChildren(field);
    selection?.collapseToEnd();
  }, { once: true });
}

/**
 * Notes the height a table's cell takes for its value before that value is
 * written: its box then stands over the cell and gives it none, and the cell
 * keeps this height meanwhile (DatabaseTableRows `data-cell-rest`), so its row
 * and the rows under it stay where they are. Read before the box opens, as a
 * link's words give way to a field of one line, and with the cell let off its
 * row's height for the reading: a row a neighbour made tall follows it as it
 * is left shorter. A wrapped title or text then grows with its words
 * (wrappedCellGrowth.ts).
 */
export function noteCellHeight(cell: HTMLElement) {
  const editor = cell.querySelector<HTMLElement>(":scope > [data-cell-editor]");
  if (!editor || getComputedStyle(editor).position === "absolute") return;
  noteWrappedCell(cell);
  const { alignSelf } = cell.style;
  cell.style.alignSelf = "start";
  const { height } = getComputedStyle(cell);
  cell.style.alignSelf = alignSelf;
  cell.style.setProperty("--cell-rest", height);
  cell.dataset.cellRest = "true";
}

/**
 * Keeps the box a value is written in over its cell inside the window, 12px in from
 * its right and its left edge (cellBoxInWindow.ts), the table and the page first
 * rolled to a cell opened near their edge (tableCellReveal.ts); on a phone 12px over
 * its foot too, over the keyboard (phoneCellBoxInSight.ts). A box held open by a
 * window of its own (a phone's link sheet or equation, a ⌘K link window) keeps where
 * it stands as the focus comes back to it, until it is read again: let back over its
 * cell meanwhile, its caret was read there, past the table's visible end, and the
 * table rolled sideways to it.
 */
export function fitCellEditor(cell: HTMLElement) {
  const editor = cell.querySelector<HTMLElement>(":scope > [data-cell-editor]");
  if (!editor) return;
  const phone = Boolean(cell.closest('[data-phone="true"]'));
  if (phone) keepPhoneCellBoxInSight(editor);
  growWithWords(cell);
  // A box opening stands over its cell to be read; one held open by its own window keeps its place.
  const opening = !editor.querySelector("[data-field-held]");
  // Its value's own field taking the focus opens it; a picker's button the
  // press focuses does not, its window bringing the cell in as it opens
  // (PropertyCellMenu.tsx). A phone's cell comes in for either, as before.
  const active = document.activeElement;
  const written = phone || active instanceof HTMLElement && editor.contains(active) && active.matches('input, textarea, [contenteditable="true"]');
  if (opening && editor.style.getPropertyValue("--cell-editor-shift")) editor.style.removeProperty("--cell-editor-shift");
  // Read once the frame is laid out, as its size is first reported, not in a
  // frame callback before it: there the read laid out the page early, 9–11ms
  // after a new row's title took the focus on a page of 14,000 elements. The
  // shift, when it changes, is drawn in the same frame.
  if (typeof ResizeObserver === "undefined") return;
  const laidOut = new ResizeObserver(() => {
    laidOut.disconnect();
    // A cell opened near its room's edge or out of sight comes into it first (tableCellReveal.ts); under a press
    // still held, once it lets go, its box fitted again there.
    if (written && opening && editor.isConnected) {
      if (pointersDown()) whenPointersLetGo(() => { if (cell.isConnected) fitCellEditor(cell); });
      else revealOpenedCell(cell);
    }
    const was = parseFloat(editor.style.getPropertyValue("--cell-editor-shift")) || 0;
    const shifted = editor.isConnected && getComputedStyle(editor).position === "absolute";
    // Where the box stands over its cell, the shift it has taken back (toward its start: the left, or the right right to left).
    const rtl = shifted && getComputedStyle(editor).direction === "rtl";
    const box = editor.getBoundingClientRect(), left = box.left + (rtl ? -was : was);
    // The shift goes toward its start: a move to the right is a shift back, right to left a shift on.
    const moved = shifted ? cellBoxIntoWindow(left, box.width) : 0;
    const shift = rtl ? moved : -moved;
    if (Math.abs(shift - was) < 0.5) return;
    if (shift) editor.style.setProperty("--cell-editor-shift", `${shift}px`);
    else editor.style.removeProperty("--cell-editor-shift");
  });
  laidOut.observe(editor);
}

// Enter that writes a single value moves the choice down a row; a list's
// picker stays open on Enter, its Escape keeping the cell chosen.
const ENTER_MOVES_DOWN = new Set(["title", "rich_text", "number", "url", "email", "phone", "select", "status"]);

/** Whether Enter leaving this property type's editor moves the choice down a row. */
export function enterMovesDown(type: string) {
  return ENTER_MOVES_DOWN.has(type);
}

/** Whether a cell's field being written in shows no words: its text, or the box it is in. */
export function cellFieldBlank(field?: EventTarget | null) {
  const written = field instanceof Element ? field.closest<HTMLElement>('[contenteditable="true"]') ?? field : null;
  const words = written instanceof HTMLInputElement || written instanceof HTMLTextAreaElement ? written.value : written?.textContent ?? "";
  return !words.replace(/[\s\u200b\ufeff]/gu, "");
}

/**
 * Gives focus back to a cell's own button once its picker closes, unless the
 * table chose a cell meanwhile (`keepCellChosen`) — then the chosen cell keeps
 * it, no button ringed after a pick. A table counting its rows under them
 * gives it to the cell's row wherever its value moved it
 * (tableChoiceCarried.ts). A page's property value leaves it on the page, as
 * a closed menu's opener there does (focusOpener):
 * pickers opened by a press and closed by Escape leave no ring and
 * Enter then opens nothing, the focus on the body. A picker drawn as a touch
 * screen's sheet leaves it to the sheet (giveSheetFocusBack): on the body
 * once an option is chosen, on the cell when the shade closes it.
 */
export function restoreFocusUnlessChosen(element: HTMLElement | null) {
  if (sheetGivesFocusBackFor(element)) return;
  const tableCell = element?.closest<HTMLElement>("[data-table-cell]");
  if (tableCell) carryChoiceWithRow(tableCell, false, true);
  window.requestAnimationFrame(() => {
    const active = document.activeElement;
    // In a table its cell is chosen again, not its button ringed.
    const cell = element?.closest<HTMLElement>("[data-table-cell]");
    if (cell && (!active || active === document.body || active === element)) {
      cell.focus({ preventScroll: true });
      return;
    }
    if (active && active !== document.body) return;
    focusOpener(element);
  });
}

// What edits a cell's value: its text — a title's or a text's shown words
// wake into their editor first (RichTextCellShown) — else the control that
// opens its editor (a number's, a choice's) or changes it (a checkbox).
const CELL_TEXT = '[data-cell-editor] [contenteditable="true"], [data-cell-editor] [data-rich-cell-shown], [data-cell-editor] input:not([type="hidden"]):not([type="checkbox"])';

function cellText(cell: HTMLElement) {
  const text = cell.querySelector<HTMLElement>(CELL_TEXT);
  return text && liveCellField(text);
}

/** A cell's text field, its editor made now when its words were drawn asleep; null for a value edited otherwise. */
export const cellTextField = (cell: HTMLElement): HTMLElement | null => cellText(cell);

/**
 * A cell's text field where its editor is made already; null for one drawn
 * asleep, which nothing was typed in or over. Read as a cell is left: made as
 * the button went down, the editor took the place of the words pressed, and
 * the browser gave the focus to nothing.
 */
export function cellTextFieldAwake(cell: HTMLElement): HTMLElement | null {
  const text = cell.querySelector<HTMLElement>(CELL_TEXT);
  return text && !fieldAsleep(text) ? text : null;
}

/**
 * Enter on a chosen cell opens its editor or picker and does nothing more:
 * whatever else that press sends — until the key is let go — reaches nothing,
 * so a picker it opened (a relation's, a person's, a choice's or a status's)
 * picks only from the next press, its first row merely highlighted. True when
 * it opened one.
 */
export function editChosenCellByKey(cell: HTMLElement, key: string): boolean {
  if (!editChosenCell(cell)) return false;
  const swallow = (event: KeyboardEvent) => {
    if (event.key !== key) return;
    if (event.type === "keyup") { letGo(); return; }
    event.preventDefault();
    event.stopImmediatePropagation();
  };
  const types = ["keydown", "keypress", "keyup"] as const;
  const letGo = () => {
    for (const type of types) window.removeEventListener(type, swallow, true);
    window.removeEventListener("blur", letGo);
  };
  for (const type of types) window.addEventListener(type, swallow, true);
  window.addEventListener("blur", letGo);
  return true;
}

/** Starts editing a chosen cell's value, its caret at the end; false when there is nothing to edit. */
export function editChosenCell(cell: HTMLElement): boolean {
  releaseCellComposition(cell);
  noteCellHeight(cell);
  const text = cellText(cell);
  if (text instanceof HTMLInputElement) {
    text.focus();
    showFieldEnd(text);
    return true;
  }
  if (text) {
    text.focus();
    const selection = window.getSelection();
    selection?.selectAllChildren(text);
    selection?.collapseToEnd();
    return true;
  }
  const control = cell.querySelector<HTMLElement>(CELL_CONTROL);
  if (!control) return false;
  control.click();
  return true;
}

/**
 * A press on an editable cell's empty room, beside or under its value in a
 * row taller than it, does what a press on the value does: a title or a
 * text takes the caret at its end, a checkbox turns, and the others open
 * their editor or picker. True when it did.
 */
export function openCellFromRoom(cell: HTMLElement, target: EventTarget | null): boolean {
  if (cell.dataset.cellOpens !== "true" || !(target instanceof HTMLElement)) return false;
  if (target !== cell && !target.matches("[data-cell-editor]")) return false;
  // A press begun on one of the cell's own buttons ("열기", a sub-item's
  // triangle), which took the focus, and let go on its room is that button's,
  // not the room's: the click comes to the cell when the two differ.
  const pressed = document.activeElement;
  if (pressed instanceof HTMLButtonElement && pressed.parentElement === cell) return false;
  const picker = cell.dataset.cellTyping === "text" ? null : cell.querySelector<HTMLElement>(CELL_OPENER);
  if (picker) {
    picker.click();
    return true;
  }
  // Without one, a value that takes typing or clears is edited as Enter edits
  // it; a worked-out value whose editor is closed to the reader stays as it is.
  return Boolean(cell.dataset.cellTyping || cell.dataset.cellClears === "true") && editChosenCell(cell);
}

// What opens a cell's picker or editor where its value's own control does
// something else first (a choice's chips, a formula's text).
const CELL_OPENER = "[data-cell-editor] [aria-haspopup], [data-cell-editor] [data-formula-cell-editor]";

const TYPED_IN_PLACE = new Set(["title", "rich_text"]);
const TYPED_INTO_EDITOR = new Set(["number", "url", "email", "phone", "select", "status", "multi_select", "person", "relation"]);
// What a press on an editable cell's room opens or changes, as a press on its
// value: what takes typing, and the values that take none.
const OPENED_FROM_ROOM = new Set([...TYPED_IN_PLACE, ...TYPED_INTO_EDITOR,
  "date", "files", "checkbox", "formula", "place", "verification"]);

/** Whether a press on an editable cell of this property type's room opens it, for its `data-cell-opens`. */
export function cellOpensFromRoom(type: string): boolean {
  return OPENED_FROM_ROOM.has(type);
}

// A value Leafen keeps itself and nobody writes — an ID, when and by whom the
// row was made or last edited: a press on its cell chooses the row as the
// row's box does, not the cell — a finger's on its tap, and not on a phone, where an
// ID's tap copies it (TableGridRow); the arrow keys still choose the cell.
const PRESS_CHOOSES_ROW = new Set(["unique_id", "created_time", "created_by", "last_edited_time", "last_edited_by"]);

/** Whether a press on a cell of this property type chooses its row in place of the cell. */
export function cellPressChoosesRow(type: string): boolean {
  return PRESS_CHOOSES_ROW.has(type);
}

/** How an editable cell of this property type takes typing, for its `data-cell-typing`: a status by its letters alone, not Space. */
export function cellTyping(type: string): "text" | "editor" | "letters" | undefined {
  if (TYPED_IN_PLACE.has(type)) return "text";
  if (type === "status") return "letters";
  if (TYPED_INTO_EDITOR.has(type)) return "editor";
  return undefined;
}

/**
 * Whether a key put down on a focused cell is left alone, the cell not being
 * a chosen one: a phone's, a button that opens its value's sheet at a tap
 * and at Enter and takes no other plain key. A key held with ⌘, Ctrl or
 * Option, Tab and the menu keys go on as on a desktop.
 */
export function phoneCellLeavesKey(cell: HTMLElement, event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey">): boolean {
  if (event.ctrlKey || event.metaKey || event.altKey || PHONE_CELL_KEYS.has(event.key)) return false;
  return Boolean(cell.closest('[data-phone="true"]'));
}

const PHONE_CELL_KEYS = new Set(["Enter", "Tab", "ContextMenu", "F10"]);

/** Starts editing a chosen cell with the key typed on it; true when the key went to an editor. */
export function typeIntoChosenCell(
  cell: HTMLElement,
  event: Pick<KeyboardEvent, "key" | "keyCode" | "ctrlKey" | "metaKey" | "altKey" | "preventDefault"> & { getModifierState?: (key: "AltGraph") => boolean },
): boolean {
  const typing = cell.dataset.cellTyping;
  if (!typing || shortcutModifierHeld(event)) return false;
  const character = event.key.length === 1 && takesTyped(cell, event.key) ? event.key : null;
  // An input method's first key where the cell takes no composition itself
  // (chosenCellComposition.ts): it goes on in the editor where it can (a
  // title's or a text's), else the editor opens for the next.
  if (!character && !imeComposing(event)) return false;
  const typed = typeTextIntoChosenCell(cell, character ?? "");
  if (typed && (character || typing !== "text")) event.preventDefault();
  return typed;
}

/**
 * Starts editing a chosen cell with `text` typed on it — a letter, or what an
 * input method composed on it — in place of its value; then `after`, once
 * the text is in. Space empties the value and leaves its editor open, no
 * space standing in it: closed so, a title is empty, not a space. A choice's
 * search takes it as any letter. `typed` may still come meanwhile (a function):
 * the cell then takes it until the editor has the focus. True when it went to
 * an editor.
 */
export function typeTextIntoChosenCell(cell: HTMLElement, typed: string | (() => string), after?: () => void): boolean {
  const text = typeof typed === "string" ? typed : typed(), words = cell.dataset.cellTyping === "text";
  if (text && !takesTyped(cell, text)) return false;
  if (words || typed === text) releaseCellComposition(cell);
  noteCellHeight(cell);
  if (words) {
    const field = cellText(cell);
    if (!field) return false;
    noteLetterOpened(cell);
    field.focus();
    selectAllOf(field);
    if (text && !typeOver(text)) writeFieldWords(field, text === " " ? "" : text);
    after?.();
    return true;
  }
  const control = cell.querySelector<HTMLElement>('[data-cell-editor] button');
  if (!control) {
    // Keys typed before the editor the first key opened took focus go on in
    // it, so a number typed fast is taken whole.
    const editor = text ? cell.querySelector<HTMLElement>(CELL_TEXT) : null;
    if (!editor) return false;
    editor.focus();
    document.execCommand("insertText", false, text);
    after?.();
    return true;
  }
  if (text) typeIntoNextEditor(cell, typed, after);
  control.click();
  return true;
}

// Whether a chosen cell takes this typed on it: a status opens at a letter, and Space leaves it as it is.
function takesTyped(cell: HTMLElement, text: string) {
  return text !== " " || cell.dataset.cellTyping !== "letters";
}

// What is typed on a chosen cell in place of the value selected in its editor: Space, of which none stays, empties it.
const typeOver = (text: string) => text === " " ? document.execCommand("delete") : document.execCommand("insertText", false, text);

function selectAllOf(target: HTMLElement) {
  if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) target.select();
  else window.getSelection()?.selectAllChildren(target);
}

// The editor a cell opens takes focus as it draws, maybe a frame later; what
// was typed goes in place of what it holds then. Only an editor in the cell or
// in the picker it opens takes it, and only for a moment.
function typeIntoNextEditor(cell: HTMLElement, text: string | (() => string), after?: () => void) {
  const stop = () => {
    document.removeEventListener("focusin", typed, true);
    window.clearTimeout(timer);
  };
  const typed = (event: FocusEvent) => {
    const target = event.target;
    if (!(target instanceof HTMLElement) || !takesText(target)) return;
    if (!cell.contains(target) && !target.closest('[role="dialog"]')) return;
    stop();
    const now = typeof text === "string" ? text : text();
    selectAllOf(target);
    // A value's own editor stands in its cell, a choice's search over it.
    if (cell.contains(target)) typeOver(now);
    else document.execCommand("insertText", false, now);
    after?.();
  };
  document.addEventListener("focusin", typed, true);
  const timer = window.setTimeout(stop, 1000);
}

function takesText(target: HTMLElement) {
  if (target instanceof HTMLTextAreaElement) return true;
  if (target instanceof HTMLInputElement) return !["checkbox", "radio", "hidden", "button", "submit"].includes(target.type);
  return target.isContentEditable;
}

// What Backspace and Delete clear: a value of these kinds (a place too), a
// checkbox unchecking, and a status, which then reads as its default (valueAsRead);
// not a value worked out (a formula, a rollup, a time or person kept by
// Leafen).
const CLEARED = new Set(["title", "rich_text", "number", "url", "email", "phone", "select", "multi_select", "person", "relation", "date", "files", "checkbox", "status", "place"]);

/** Whether an editable cell of this property type clears with Backspace and Delete, for its `data-cell-clears`. */
export function cellClears(type: string): boolean {
  return CLEARED.has(type);
}


/** Whether a cell of this property type takes the value its column's chosen cell's corner dot pulls over it: what clears. */
export function cellFills(type: string): boolean {
  return CLEARED.has(type);
}

/** Whether a key clears the chosen cell's value. */
export function clearsChosenCell(cell: HTMLElement, event: Pick<KeyboardEvent, "key" | "ctrlKey" | "metaKey" | "altKey" | "shiftKey">): boolean {
  return cell.dataset.cellClears === "true" && (event.key === "Backspace" || event.key === "Delete")
    && !event.ctrlKey && !event.metaKey && !event.altKey && !event.shiftKey;
}

/**
 * Tab on a chosen cell itself moves the choice, not the focus: the cell after
 * it along the table — a row's last to the next row's first, the table's last
 * staying (TableGrid's moveFocus) — and Shift+Tab keeps it, no button in the
 * cell ever ringed. Whether the table moves the choice on (the key is taken
 * either way).
 */
export function tabChoosesNextCell(event: {
  key: string; ctrlKey: boolean; metaKey: boolean; altKey: boolean; shiftKey: boolean;
  target: EventTarget | null; currentTarget: EventTarget | null; nativeEvent?: { isComposing?: boolean }; preventDefault(): void;
}): boolean {
  if (event.key !== "Tab" || event.target !== event.currentTarget || event.ctrlKey || event.metaKey || event.altKey || imeComposing(event)) return false;
  event.preventDefault();
  return !event.shiftKey;
}
