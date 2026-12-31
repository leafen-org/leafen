// Fields whose caret lives inside them, out of the document's own selection, and a chosen cell taking the text typed on
// it, whose own unseen place holds the caret (chosenCellText.ts): WebKit (Safari and the desktop app) tells either as
// standing beside the field or the cell, in its parent.
const CARET_INSIDE = 'textarea, input:not([type="checkbox"]):not([type="radio"]):not([type="button"]):not([type="submit"]):not([type="reset"]):not([type="range"]):not([type="color"]):not([type="file"]), [data-cell-takes-text]';

/**
 * Whether the page's caret, told at `anchor`, is the focused element's own, not one another field left behind; with
 * `within`, only where the focus stands inside that.
 * Whatever lets go of a caret left behind asks this once the focus has moved: taken from the element the keys are for,
 * the caret takes the input method with it, and the next word comes with its first letter apart, or not at all (Safari).
 */
export function caretOfFocus(anchor: Node, within?: Element): boolean {
  const active = document.activeElement;
  return Boolean(active && active !== document.body && (!within || within.contains(active)) && (active.contains(anchor) || active.matches(CARET_INSIDE)));
}
