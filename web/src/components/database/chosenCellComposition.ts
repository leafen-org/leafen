import { imeComposing } from "@/lib/fieldKeyBoundary";
import { shortcutModifierHeld } from "@/lib/keyboardShortcuts";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { afterNextPaint } from "@/lib/afterPress";
import { cellTakesComposition, holdCellComposition, releaseCellComposition } from "./cellCompositionRelease";
import { chosenCellTakesPaste } from "./chosenCellPaste";
import { chosenCellTakesTextWithoutKey } from "./chosenCellTextWithoutKey";
import { writeFieldWords } from "./cellFieldWords";
import { cellTextField, fitCellEditor, typeTextIntoChosenCell } from "./tableCellKeys";
import styles from "./chosenCellComposition.module.css";

/**
 * A chosen cell takes what an input method composes on it — Korean,
 * Japanese, Chinese, Vietnamese — as it takes a letter: it starts the cell's
 * editing with it, in place of the value (typeIntoChosenCell). The chosen
 * cell holds the focus itself, and an element that takes no text has no
 * input method: the first key came as a plain letter, "ㅂ" as "q", and the
 * composition started only in the editor that letter opened ("복사용 클립"
 * written "qㅗㄱ사용 클립", a real input method in Chrome on Linux,
 * 2026-11-29). Moving the focus into the editor at the input method's first
 * key ends the composition there instead ("ㅂㅗㄱ사용"). So where the
 * browser has an EditContext (Chrome, Edge) the chosen cell takes the text
 * itself, drawn in its place as it is composed, and hands it to its editor
 * at the first key the input method does not take — that key then goes on
 * there — or as the focus leaves it. Elsewhere the cell's keys are as before,
 * and text that comes with no key of its own starts its editing
 * (chosenCellTextWithoutKey.ts).
 */

/** The browser's EditContext, as much of it as a cell uses. */
type CellEditContext = EventTarget & {
  readonly text: string;
  updateText(start: number, end: number, text: string): void;
  updateControlBounds(bounds: DOMRect): void;
  updateSelectionBounds(bounds: DOMRect): void;
};
const EditContextMade = (globalThis as { EditContext?: new () => CellEditContext }).EditContext;

// Keys whose work the browser does in the editor the text went into: the caret's, deleting, and Tab's move on.
const BROWSER_KEYS = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown", "Backspace", "Delete", "Tab"]);

/**
 * Lets a chosen cell, holding the focus itself, take an input method's text
 * until it lets the focus go — from the frame after the one that shows it
 * chosen: given in the press's own frame, an arrow's choice painted 8 ms later
 * (16 → 24 ms at CPU ×2). A title cell holding the focus for its row, as its
 * row's menu gives it back (chosenItemFocus.ts), takes no typing and so no
 * input method's text either: it stays the row's control, with none of the
 * page's selection in it and the keyboard's ring only where the keys left it
 * (taking the text, the cell was ringed after a press beside the menu, and
 * the page's caret stood at its start). A paste on it is the table's, in
 * every browser (chosenCellPaste.ts).
 */
export function chosenCellTakesComposition(cell: HTMLElement) {
  chosenCellTakesPaste(cell);
  if (!EditContextMade) chosenCellTakesTextWithoutKey(cell);
  else if (cell.dataset.cellTyping && !rowHoldsCellFocus(cell)) afterNextPaint(() => takeComposition(cell));
}

function takeComposition(cell: HTMLElement) {
  if (!EditContextMade || cellTakesComposition(cell) || document.activeElement !== cell || !cell.dataset.cellTyping
    || rowHoldsCellFocus(cell)) return;
  // A phone's cell opens a sheet instead, and a touch screen's keyboard would rise for a cell that takes text.
  if (cell.closest('[data-phone="true"]') || !window.matchMedia("(pointer: fine)").matches) return;
  const context = new EditContextMade();
  const host = cell as HTMLElement & { editContext?: CellEditContext | null };
  host.editContext = context;
  cell.setAttribute("virtualkeyboardpolicy", "manual");
  // Given to the cell that holds the focus already, the input method wakes for
  // it only as the page's selection comes into it (Chrome on Linux: the keys
  // after an arrow moved the choice came as plain letters). The cell, taking
  // text now, would draw that selection as a caret blinking at its start (Chrome
  // and the Windows app's Edge, after Enter, Escape or an arrow): it draws
  // none, as Notion's chosen cell shows its ring alone, the focus on its page
  // (seen 2026-12-07 in Chrome at 1440 in two tabs at different times and in
  // Notion's Windows app, looked at after the key only).
  cell.dataset.cellTakesText = "";
  window.getSelection()?.collapse(cell, 0);
  const shown = cell.querySelector<HTMLElement>(":scope > [data-cell-editor]");
  const words = cell.dataset.cellTyping === "text";
  let composedFrom: number | null = null, closeField: (() => void) | null = null;

  const undraw = () => {
    if (shown) { shown.classList.remove(styles.composed, styles.composedValue); delete shown.dataset.cellComposed; delete shown.dataset.cellComposing; }
    closeField?.();
    closeField = null;
  };
  // What is typed shows in place of the value — a title's or a text's in its
  // editor's box drawn open — the letters still composed underlined, and the
  // input method's window stands at them.
  const draw = () => {
    const text = context.text;
    if (!shown || !text || rowHoldsCellFocus(cell)) { undraw(); return; }
    if (words && !closeField) closeField = holdFieldOpen(cell);
    const from = Math.min(composedFrom ?? text.length, text.length);
    shown.dataset.cellComposed = text.slice(0, from);
    shown.dataset.cellComposing = text.slice(from);
    shown.classList.add(styles.composed);
    if (!words) shown.classList.add(styles.composedValue);
    context.updateControlBounds(shown.getBoundingClientRect());
    context.updateSelectionBounds(caretBox(shown, text));
  };
  const keyDown = (event: KeyboardEvent) => {
    // The input method's keys compose here; nothing else takes them.
    if (imeComposing(event)) { event.stopPropagation(); return; }
    const text = context.text;
    if (!text) return;
    // A title cell holding the focus for its rows takes no typing (chosenItemFocus.ts): what was composed goes nowhere.
    if (rowHoldsCellFocus(cell)) { context.updateText(0, text.length, ""); undraw(); return; }
    event.stopPropagation();
    if (event.key.length === 1 && !shortcutModifierHeld(event)) {
      event.preventDefault();
      typeTextIntoChosenCell(cell, text + event.key);
    } else if (words && BROWSER_KEYS.has(event.key)) {
      typeTextIntoChosenCell(cell, text);
    } else {
      // Enter, Escape and the shortcuts do in the editor what they do
      // there; in a picker's search once its list has been drawn for the text.
      event.preventDefault();
      const key = new KeyboardEvent("keydown", event);
      const goOn = () => document.activeElement?.dispatchEvent(key);
      typeTextIntoChosenCell(cell, text, words ? goOn : () => window.requestAnimationFrame(goOn));
    }
  };
  // A press lets the text go before it moves the focus — let go as the focus
  // moved away by a press, the EditContext left the page's editing commands
  // off (Chrome: insertText refused in every field after, a letter typed on a
  // held cell lost). One on the cell's own fields, which take no focus while
  // it takes the text, gives them what was typed; one elsewhere writes it, as
  // leaving the cell's editor would. The cell takes the text again after the
  // press if it keeps the focus.
  const press = (event: PointerEvent) => {
    const text = context.text;
    releaseCellComposition(cell);
    if (text && event.target instanceof Node && cell.contains(event.target)) { typeTextIntoChosenCell(cell, text); return; }
    if (text) writeLeft(text);
    const again = () => {
      window.removeEventListener("pointerup", again, true);
      window.removeEventListener("pointercancel", again, true);
      chosenCellTakesComposition(cell);
    };
    window.addEventListener("pointerup", again, true);
    window.addEventListener("pointercancel", again, true);
  };
  // What was typed in a title or a text goes into its editor as the cell is
  // left, the focus going on where it goes, as leaving its editor would; a
  // picker's search typed into is let go, as a picker closed with nothing chosen.
  const writeLeft = (text: string) => {
    if (words && !rowHoldsCellFocus(cell)) writeFieldWords(cellTextField(cell), text);
  };
  // The focus leaving the cell by a key or the page's own move (another
  // window): it lets the text go once its blur is over, as above.
  const left = () => {
    const text = context.text;
    queueMicrotask(() => releaseCellComposition(cell));
    if (text) writeLeft(text);
  };
  context.addEventListener("textupdate", draw);
  context.addEventListener("compositionstart", () => { composedFrom = context.text.length; });
  context.addEventListener("compositionend", () => { composedFrom = null; draw(); });
  cell.addEventListener("keydown", keyDown, true);
  window.addEventListener("pointerdown", press, true);
  cell.addEventListener("blur", left);
  holdCellComposition(cell, () => {
    host.editContext = null;
    delete cell.dataset.cellTakesText;
    cell.removeAttribute("virtualkeyboardpolicy");
    cell.removeEventListener("keydown", keyDown, true);
    window.removeEventListener("pointerdown", press, true);
    cell.removeEventListener("blur", left);
    undraw();
  });
}

// A title's or a text's editor drawn open without the focus, as a held cell's is (chosenCellHeld.ts).
function holdFieldOpen(cell: HTMLElement) {
  const field = cellTextField(cell);
  if (!field) return null;
  field.dataset.fieldHeld = "true";
  fitCellEditor(cell);
  return () => { delete field.dataset.fieldHeld; };
}

let measure: CanvasRenderingContext2D | null | undefined;

// Where the caret stands after the drawn text, for the input method's window.
function caretBox(shown: HTMLElement, text: string) {
  const box = shown.getBoundingClientRect(), own = getComputedStyle(shown), drawn = getComputedStyle(shown, "::before");
  if (measure === undefined) measure = document.createElement("canvas").getContext("2d");
  if (measure) measure.font = drawn.font;
  const start = parseFloat(own.paddingInlineStart) || 0, width = Math.min(measure?.measureText(text).width ?? 0, box.width - start);
  const x = own.direction === "rtl" ? box.right - start - width : box.left + start + width;
  return new DOMRect(x, box.top + (parseFloat(own.paddingTop) || 0), 0, parseFloat(drawn.lineHeight) || box.height);
}
