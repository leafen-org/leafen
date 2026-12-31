// A browser keeps one history of typing for the whole document. ⌘Z that no
// part of the page takes goes to whatever was typed last anywhere, however far
// from the focus: with the search window open and nothing written in it, the
// first ⌘Z took words out of the page's text behind it, past the page's own
// history, and one more left half a syllable. The same went on behind a
// question and in the name field of a column's menu, which lost the focus to
// the page too.
//
// So the browser takes back only what is where the person is. It names the
// field a step belongs to before it changes it (beforeinput), and a step of a
// text drawn by an editor is let through only with the caret in it — in itself,
// not in a field drawn among its lines, as a table's search is: those texts
// keep histories of their own. A plain field left a moment ago still has its last
// words taken back, unless a window is open over it.
const EDITED = "input, textarea";

/** Whether a step of the browser's own history may change `field`. */
function takenBackHere(field: Element): boolean {
  if (field === document.activeElement) return true;
  return field.matches(EDITED) && ![...document.querySelectorAll('[aria-modal="true"]')].some((window) => !window.contains(field));
}

/** Keeps the browser's undo and redo from changing what is typed elsewhere on the page, from now on. */
export function keepUndoInPlace(target: Window): void {
  target.addEventListener("beforeinput", (event) => {
    if ((event.inputType === "historyUndo" || event.inputType === "historyRedo") && event.target instanceof Element && !takenBackHere(event.target)) event.preventDefault();
  }, true);
}

if (typeof window !== "undefined") keepUndoInPlace(window);
