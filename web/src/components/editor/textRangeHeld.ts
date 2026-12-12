/**
 * Whether the page holds a text range, as its selection's changes tell. A
 * block drawing chosen asks whether one runs through it (BlockFrame), and
 * reading the selection makes the browser work out the page's styles first:
 * each block's view draws and marks itself in turn, so each read worked them
 * out again — every chosen block of 10,000 lines turned into headings spent
 * 1.5 s on it, with no text range held at all. The selection is read only
 * when it changes, and the blocks only while it holds text.
 */
let rangeHeld: boolean | null = null;

function textRangeHeld() {
  if (rangeHeld === null) {
    document.addEventListener("selectionchange", () => { rangeHeld = selectionHoldsText(); });
    rangeHeld = selectionHoldsText();
  }
  return rangeHeld;
}

function selectionHoldsText() {
  const selection = document.getSelection();
  return !!selection && !selection.isCollapsed && selection.rangeCount > 0;
}

/** Whether the page's text range, when it holds any text, runs through this block group. */
export function textRangeRunsThrough(group: Element): boolean {
  if (!textRangeHeld()) return false;
  const selection = document.getSelection();
  return !!selection && !selection.isCollapsed && selection.rangeCount > 0 && selection.getRangeAt(0).intersectsNode(group);
}
