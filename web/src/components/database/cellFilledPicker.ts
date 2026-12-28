import { flushSync } from "react-dom";
import { wordsWidth } from "./chosenCellText";

/**
 * A chosen cell's picker — a choice's, a status's, a person's or a relation's
 * — open while an input method makes letters on the cell
 * (chosenCellComposition.ts). The focus moved into the picker's search ends
 * what is being made there ("바나" came apart, "ㅂㅏ나"), and left until the
 * word was done the picker stayed shut: "김" showed nobody, and Enter picked
 * the first person unseen. So the cell keeps the focus, and the search is
 * filled with what is typed, its list found by it from the first letter on.
 * The search takes the focus, its words in it, at the first key the input
 * method does not take.
 */
export type CellFilledPicker = {
  readonly search: HTMLInputElement;
  /** Whether it is still open. */
  readonly open: boolean;
  /** Fills the search with what is typed so far; where the caret drawn after it stands. */
  fill(text: string): DOMRect;
  /** The search takes the focus, holding `text`, the caret at its end. */
  take(text: string): void;
  /** Closes it, nothing picked. */
  close(): void;
  /** The cell fills it no more. */
  end(): void;
};

// The cell filling its picker now.
let filling: HTMLElement | null = null;

/** Whether the picker `opener` opens is filled from its cell, which keeps the focus: nothing in it takes it as it opens. */
export const pickerFilledFromCell = (opener: Element | null | undefined) => Boolean(opener && filling?.contains(opener));

const OPENER = '[data-cell-editor] button[aria-haspopup="dialog"]';
const SEARCH = "input[data-cell-picker-search]";

/** Opens the picker of the chosen `cell`, the focus staying on the cell; null for one with no picker to search in. */
export function openFilledPicker(cell: HTMLElement): CellFilledPicker | null {
  const opener = cell.querySelector<HTMLElement>(OPENER);
  if (!opener || document.querySelector(SEARCH)) return null;
  filling = cell;
  // Drawn at once, as the letter being made is.
  flushSync(() => opener.click());
  const search = document.querySelector<HTMLInputElement>(SEARCH);
  if (!search) { filling = null; return null; }
  // The browser's own setter, which React doesn't hear until the field says it was typed in.
  const put = (text: string) => Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set?.call(search, text);
  const write = (text: string) => {
    if (search.value === text) return;
    put(text);
    search.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertText" }));
  };
  // Its picker over it, the cell draws no ring, as when the search has the focus (DatabaseTableRows.module.css).
  cell.dataset.cellFills = "";
  const end = () => {
    if (filling === cell) filling = null;
    delete cell.dataset.cellFills;
    delete search.dataset.cellTyped;
    search.style.removeProperty("--typed-caret");
  };
  return {
    search,
    get open() { return search.isConnected; },
    fill(text) {
      write(text);
      search.dataset.cellTyped = "";
      return drawCaret(search, text);
    },
    take(text) {
      end();
      // As one typing of its own, which the search's ⌘Z takes back; written plainly where the browser refuses that.
      put("");
      search.focus({ preventScroll: true });
      if (text) document.execCommand("insertText", false, text);
      write(text);
      search.setSelectionRange(text.length, text.length);
    },
    close() {
      end();
      search.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape", bubbles: true, cancelable: true }));
    },
    end,
  };
}

// The caret a field without the focus draws none of, after its words (chosenCellComposition.module.css).
function drawCaret(search: HTMLInputElement, text: string) {
  const box = search.getBoundingClientRect(), own = getComputedStyle(search);
  const start = parseFloat(own.paddingInlineStart) || 0, room = box.width - start - (parseFloat(own.paddingInlineEnd) || 0) - 1;
  const at = start + Math.max(0, Math.min(wordsWidth(own, text), room)), x = own.direction === "rtl" ? box.width - at - 1 : at;
  search.style.setProperty("--typed-caret", `${x}px`);
  const height = parseFloat(own.lineHeight) || parseFloat(own.fontSize) * 1.5;
  return new DOMRect(box.left + x, box.top + (box.height - height) / 2, 0, height);
}
