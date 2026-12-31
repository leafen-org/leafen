import { imeComposing, makesWordsApart, wordEndedApart } from "@/lib/fieldKeyBoundary";
import { joinHangul } from "@/lib/hangulJoin";
import { pointersDown } from "@/lib/openingPress";
import { chordLetter, primaryModifier, shortcutModifierHeld } from "@/lib/keyboardShortcuts";
import { rowHoldsCellFocus } from "@/lib/chosenItemFocus";
import { composedWordsGo } from "@/lib/composedWordsGo";
import { TYPING_PAUSE_MS } from "@/lib/typedWrites";
import { requestPageUndo } from "../editor/pageUndo";
import { waitsHere } from "../../../../shared-web/src/waitingWords";
import { type CellFilledPicker, openFilledPicker } from "./cellFilledPicker";
import { cellTakesComposition, holdCellComposition, releaseCellComposition, takeCompositionOncePainted } from "./cellCompositionRelease";
import { chosenCellTakesPaste } from "./chosenCellPaste";
import { CELL_HAS_CONTEXT, takeChosenCellText, wordsWidth } from "./chosenCellText";
import { chosenCellTakesTextWithoutKey } from "./chosenCellTextWithoutKey";
import { cellWordsWriter, holdWordsOver, sayWordsOver, undoFieldWords, writeFieldWords } from "./cellFieldWords";
import { cellTextField, cellTextFieldAwake, fitCellEditor, noteCellHeight, typeTextIntoChosenCell } from "./tableCellKeys";
import { noteTypedOver } from "./tableCellUndoneChoice";
import { growForDrawn } from "./wrappedCellGrowth";
import styles from "./chosenCellComposition.module.css";

/**
 * A chosen cell takes what an input method composes on it — Korean, Japanese,
 * Chinese, Vietnamese — as it takes a letter: it starts the cell's editing
 * with it, in place of the value (typeIntoChosenCell). The chosen cell holds
 * the focus itself, and an element that takes no text has no input method:
 * the first key came as a plain letter, "ㅂ" as "q", and the composition
 * started only in the editor that letter opened ("복사용 클립" written "qㅗㄱ사용 클립",
 * a real input method in Chrome on Linux). Moving the focus into the editor
 * at the input method's first key ends the composition there instead
 * ("ㅂㅗㄱ사용"; "ㅂㅏ로" in every cell of Firefox on a Mac). So the chosen cell
 * takes the text itself (chosenCellText.ts), drawn in its place as it is
 * composed, and hands it to its editor at the first key the input method does
 * not take — that key then goes on there — or as the focus leaves it. A value
 * edited in a picker opens it at the first letter, its search filled as it is
 * composed (cellFilledPicker.ts). A title's or a text's is saved meanwhile as
 * its editor saves what is typed there, written into it under the drawn text,
 * and a link's, an address's or a number's as its editor would write it:
 * once the typing pauses, letters still being made waiting for their end, and
 * whole as the page goes or is hidden — left on the cell alone until the next
 * key, a word nobody pressed Enter after was on this screen only, and gone with
 * its tab. Text that
 * comes whole starts the editing at once, as a letter does: the emoji window's,
 * a voice's, and what macOS's Korean input method writes in WebKit, each letter
 * over the last with no composition, which goes on in the editor. A cell that
 * takes no text keeps it from the page's words (chosenCellTextWithoutKey.ts).
 */

// Pressed for the letter to come, which may still be the input method's: the text waits for it, as for any key pressed
// alone while a syllable is still composed.
const FOR_A_LETTER = new Set(["Shift", "CapsLock"]);
const PRESSED_ALONE = new Set([...FOR_A_LETTER, "Control", "Alt", "Meta", "Fn", "OS"]);
// Keys whose work the browser does in the editor the text went into: the caret's, and deleting.
const BROWSER_KEYS = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown", "Backspace", "Delete"]);
// The same in a picker's search, whose list takes the arrows up and down.
const SEARCH_KEYS = new Set(["ArrowLeft", "ArrowRight", "Home", "End", "Backspace", "Delete"]);

/**
 * Lets a chosen cell, holding the focus itself, take an input method's text
 * until it lets the focus go: at once where a key chose it, as the next key
 * may already be on its way — with that frame late (a slow computer, a
 * table's first), what was composed for this cell went on in the words just
 * left, or came with its first letter apart — and once it is painted chosen
 * where a press did. A title cell holding the focus for its row, as its
 * row's menu gives it back (chosenItemFocus.ts), takes no typing and so no
 * input method's text either: it stays the row's control, with none of the
 * page's selection in it and the keyboard's ring only where the keys left it
 * (taking the text, the cell was ringed after a press beside the menu, and
 * the page's caret stood at its start). A paste on it is the table's, in
 * every browser (chosenCellPaste.ts).
 */
export function chosenCellTakesComposition(cell: HTMLElement) {
  chosenCellTakesPaste(cell);
  const keyed = !pointersDown(), takes = takesText(cell);
  if (takes && keyed && takeComposition(cell)) return;
  const letGo = CELL_HAS_CONTEXT ? undefined : chosenCellTakesTextWithoutKey(cell);
  if (takes && !keyed) takeCompositionOncePainted(() => {
    if (!takesText(cell)) return;
    letGo?.();
    takeComposition(cell);
  });
}

/** Whether the chosen `cell` holds the focus and takes typing where it stands: a phone's opens a sheet instead. */
const takesText = (cell: HTMLElement) => document.activeElement === cell && Boolean(cell.dataset.cellTyping)
  && !rowHoldsCellFocus(cell) && !cell.closest('[data-phone="true"]') && waitsHere();

// Whether the cell takes it now.
function takeComposition(cell: HTMLElement) {
  if (cellTakesComposition(cell)) return true;
  const shown = cell.querySelector<HTMLElement>(":scope > [data-cell-editor]");
  const words = cell.dataset.cellTyping === "text";
  let composedFrom: number | null = null, closeField: (() => void) | null = null;
  // What an input method starting over left composed (startedOver), ahead of the context's own text; what it composed
  // before this update, and the letter its key is.
  let kept = "", composed = "", letter = "";
  // Text that came whole is opening the cell's editor; what is composed goes nowhere once its composition ends.
  let opens = false, takenBack = false;
  // What of it the cell's editor was given already, the typing going on; the pause it is given after.
  let given = "", pause = 0;
  // The value's picker, open and filled as it is composed; null for a value edited in the cell.
  let picker: CellFilledPicker | null = null;
  const context = takeChosenCellText(cell, {
    typed(whole) {
      if (whole && !picker) {
        // Once the edit it came by is over, which WebKit is still in. More may come before a picker has the focus.
        if (!opens) queueMicrotask(() => { opens = document.activeElement === cell && Boolean(typed()) && typeTextIntoChosenCell(cell, typed); });
        return;
      }
      if (startedOver()) kept += composed;
      composed = composedFrom === null ? "" : context!.text.slice(composedFrom);
      letter = "";
      draw();
      goOn();
    },
    composes() { composedFrom = context!.text.length; composed = ""; },
    composed() {
      composedFrom = null;
      composed = "";
      if (takenBack) window.setTimeout(letGoTyped);
      draw();
      goOn();
      wordEndedApart();
    },
  });
  if (!context) return false;
  makesWordsApart(cell, () => composedFrom !== null);
  // What was typed, still told once the cell took no more of it: a picker's search may take the focus after another field.
  let ended: string | null = null;
  const typed = () => ended ?? (kept ? joinHangul(kept + context.text) : context.text);

  // How much of `text` the input method is done with.
  const doneIn = (text: string) => composedFrom === null ? text.length : Math.max(0, text.length - (context.text.length - composedFrom));
  // Whether its value is written as it is typed: any but one picked in a list.
  const written = () => words || cellWordsWriter(cell) !== undefined;
  // What was typed so far goes into the cell's editor, which saves it, the focus and the letters staying on the cell.
  const save = (text: string) => {
    window.clearTimeout(pause);
    // Saved whole as its window was hidden, it isn't cut back to what the input method is done with.
    if (!written() || !text || text === given || composedFrom !== null && given.startsWith(text) || rowHoldsCellFocus(cell)) return;
    if (!given) noteTypedOver(cell);
    if (!words) cellWordsWriter(cell)?.(text);
    else if (!writeFieldWords(cellTextField(cell), text)) return;
    given = text;
    if (words) sayWordsOver(cellTextField(cell), typed());
  };
  const going = composedWordsGo(() => save(typed()));
  const goOn = () => {
    window.clearTimeout(pause);
    const text = typed();
    if (!text || !written()) going.ended(); else going.made();
    if (!text) takeBackGiven();
    else if (written()) pause = window.setTimeout(() => save(typed().slice(0, doneIn(typed()))), TYPING_PAUSE_MS);
  };
  // What the editor was given goes back out of it, as ⌘Z in it would: a step of its page's history, or its own.
  const takeBackGiven = () => {
    if (!given) return;
    given = "";
    const pageId = cell.closest<HTMLElement>("[data-page-id]")?.dataset.pageId;
    if (!pageId || !requestPageUndo(pageId)) undoFieldWords(cellTextField(cell));
  };

  const undraw = () => {
    if (words) sayWordsOver(cellTextFieldAwake(cell), null);
    if (shown) { shown.classList.remove(styles.composed, styles.composedValue); delete shown.dataset.cellComposed; delete shown.dataset.cellComposing; }
    closeField?.();
    closeField = null;
  };
  // What is typed shows in place of the value — a title's or a text's in its
  // editor's box drawn open — the letters still composed underlined, and the
  // input method's window stands at them.
  const draw = () => {
    const text = typed();
    if (picker && !picker.open) { picker.end(); picker = null; }
    if (!words && text && !picker && !rowHoldsCellFocus(cell)) picker = openFilledPicker(cell);
    if (picker) { undraw(); context.drawnAt(picker.search, getComputedStyle(picker.search, "::before"), picker.fill(text)); return; }
    if (!shown || !text || rowHoldsCellFocus(cell)) { undraw(); return; }
    if (words && !closeField) closeField = holdFieldOpen(cell);
    if (words) sayWordsOver(cellTextField(cell), text);
    const from = doneIn(text);
    shown.dataset.cellComposed = text.slice(0, from);
    shown.dataset.cellComposing = text.slice(from);
    shown.classList.add(styles.composed);
    if (!words) shown.classList.add(styles.composedValue);
    if (words) growForDrawn(cell, shown, text);
    context.drawnAt(shown, getComputedStyle(shown, "::before"), caretBox(shown, text));
  };
  // What was typed goes nowhere, the cell chosen with its value as it was.
  const letGoTyped = () => {
    takenBack = false;
    if (ended !== null) return;
    kept = "";
    context.clear();
    undraw();
    picker?.close();
    picker = null;
    goOn();
  };
  // What was typed goes into the cell's editor, or its open picker's search, the focus with it; then `after`.
  const give = (text: string, after?: () => void) => {
    const open = picker?.open ? picker : null;
    if (!open) { typeTextIntoChosenCell(cell, text, after); return; }
    releaseCellComposition(cell);
    open.take(text);
    after?.();
  };
  const keyDown = (event: KeyboardEvent) => {
    // ⌘Z takes back what no editor has yet. An input method composing ends its syllable at that key, written over the
    // value taken back where the page's own step came first ("바로" typed on "값" left "값로").
    takenBack = typed() !== "" && primaryModifier(event) && !event.shiftKey && !event.altKey && chordLetter(event) === "z";
    if (takenBack) {
      event.preventDefault();
      event.stopPropagation();
      if (composedFrom === null) letGoTyped();
      return;
    }
    // The input method's keys compose here; nothing else takes them.
    if (imeComposing(event)) { letter = event.key; event.stopPropagation(); return; }
    const text = typed();
    if (!text && !picker?.open || (composedFrom === null ? FOR_A_LETTER : PRESSED_ALONE).has(event.key)) return;
    // A title cell holding the focus for its rows takes no typing (chosenItemFocus.ts): what was composed goes nowhere.
    if (rowHoldsCellFocus(cell)) { letGoTyped(); return; }
    event.stopPropagation();
    if (event.key.length === 1 && !shortcutModifierHeld(event)) {
      event.preventDefault();
      give(text + event.key);
    } else if (words ? BROWSER_KEYS.has(event.key) : picker?.open && text && SEARCH_KEYS.has(event.key)) {
      give(text);
    } else {
      // Enter, Escape, Tab (on to the next cell: tabLeavesCellField) and the
      // shortcuts do in the editor what they do there; in a search the text
      // opens only now, once its list has been drawn for it.
      event.preventDefault();
      const key = new KeyboardEvent("keydown", event);
      const goOn = () => document.activeElement?.dispatchEvent(key);
      give(text, words || picker?.open ? goOn : () => window.requestAnimationFrame(goOn));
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
    const text = typed();
    if (picker?.open && event.target instanceof Node && picker.search.closest('[role="dialog"]')?.contains(event.target)) { give(text); return; }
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
  // What was typed goes into its editor, or its value, as the cell is
  // left, the focus going on where it goes, as leaving its editor would; a
  // picker's search typed into is let go, as a picker closed with nothing chosen.
  const writeLeft = (text: string) => {
    save(text);
  };
  // The focus leaving the cell by a key or the page's own move (another
  // window): it lets the text go once its blur is over, as above. A picker
  // open takes it for when the window comes back.
  const left = () => {
    const text = typed(), open = picker?.open && document.activeElement === cell ? picker : null;
    queueMicrotask(() => {
      releaseCellComposition(cell);
      if (open?.open && document.activeElement === cell) open.take(text);
    });
    if (text) writeLeft(text);
  };
  // Letters typed before the browser had seen the focus come here (a slow frame) come as a composition, and macOS's
  // input method then starts over without ending it: the next letter alone took its place, "마바" leaving "바". A
  // syllable it started over in is joined again.
  const startedOver = () => CELL_HAS_CONTEXT && composedFrom === 0 && composed !== "" && context.text !== composed && context.text === letter;
  cell.addEventListener("keydown", keyDown, true);
  window.addEventListener("pointerdown", press, true);
  cell.addEventListener("blur", left);
  holdCellComposition(cell, () => {
    window.clearTimeout(pause);
    going.ended();
    makesWordsApart(cell, null);
    ended = typed();
    context.end();
    cell.removeEventListener("keydown", keyDown, true);
    window.removeEventListener("pointerdown", press, true);
    cell.removeEventListener("blur", left);
    undraw();
    picker?.end();
  });
  return true;
}

// A title's or a text's editor drawn open without the focus, as a held cell's is (chosenCellHeld.ts); what another
// person saves meanwhile waits for what is composed (holdWordsOver).
function holdFieldOpen(cell: HTMLElement) {
  const field = cellTextField(cell);
  if (!field) return null;
  noteCellHeight(cell);
  field.dataset.fieldHeld = "true";
  fitCellEditor(cell);
  const letGo = holdWordsOver(field);
  return () => { delete field.dataset.fieldHeld; letGo(); };
}

// Where the caret stands after the drawn text, for the input method's window.
function caretBox(shown: HTMLElement, text: string) {
  const box = shown.getBoundingClientRect(), own = getComputedStyle(shown), drawn = getComputedStyle(shown, "::before");
  const start = parseFloat(own.paddingInlineStart) || 0, width = Math.min(wordsWidth(drawn, text), box.width - start);
  const x = own.direction === "rtl" ? box.right - start - width : box.left + start + width;
  return new DOMRect(x, box.top + (parseFloat(own.paddingTop) || 0), 0, parseFloat(drawn.lineHeight) || box.height);
}
