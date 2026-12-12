/**
 * On a touch screen the caret's line shows its "+ ⋮⋮" (EditorBlockHandles),
 * but not while it is typed in: a letter, a space, Enter or a delete from the
 * keyboard puts the caret line's away, and the line it moves on to keeps them
 * away, until the next press in the page shows them again. Only the caret's
 * row is marked (`data-touch-typed`), so a key restyles one row, not the page.
 */
const ROW = "[data-block-id] > [role='group'][data-type]";
const PAGE_TEXT = "[data-native-editor-content]";

let typing = false;
let marked: HTMLElement | null = null;
let watching = false;

function caretRow(): HTMLElement | null {
  const anchor = document.getSelection()?.anchorNode;
  const at = anchor instanceof Element ? anchor : anchor?.parentElement;
  return at?.closest("[data-caret-block='true']")?.closest<HTMLElement>(ROW) ?? null;
}

function mark(row: HTMLElement | null) {
  if (row === marked) return;
  marked?.removeAttribute("data-touch-typed");
  row?.setAttribute("data-touch-typed", "");
  marked = row;
}

/** Whether a row's "+ ⋮⋮" is put away by typing (drawnHandles.ts rowsShowingHandles). */
export function touchTypedRow(row: Element | null) {
  return row !== null && row === marked;
}

/** Starts hearing the keyboard's typing in the page on a touch screen (watchPersonFocus). */
export function watchTouchTyping(touch: () => boolean) {
  if (watching || typeof document === "undefined") return;
  watching = true;
  // The line is marked once the change is drawn: Enter's new line is the caret's then.
  const markSoon = () => window.requestAnimationFrame(() => { if (typing) mark(caretRow()); });
  document.addEventListener("beforeinput", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    if (!touch() || !target?.closest(PAGE_TEXT)) return;
    typing = true;
    markSoon();
  }, true);
  // The caret moved by the keys while typing takes the mark with it.
  document.addEventListener("selectionchange", () => { if (typing) markSoon(); });
  document.addEventListener("pointerdown", () => {
    if (!typing) return;
    typing = false;
    mark(null);
  }, true);
}
