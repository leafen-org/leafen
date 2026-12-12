// How far in from the window's sides a cell's value box stands at the nearest.
const WINDOW_GAP = 12;

/**
 * How far right (negative: left) the box a table cell's value is written in,
 * standing from `left` and `width` wide, moves to stand inside the window,
 * 12px in from its right edge, and 12px in from its left edge, where a table
 * rolled sideways has its cell running past the window's start. A box too
 * wide for both keeps its left side in sight. Its cell's box as it opens
 * (fitCellEditor) and the box raised over its view's window
 * (heldEditorOverWindow) both stand by it.
 */
export function cellBoxIntoWindow(left: number, width: number, windowWidth = document.documentElement.clientWidth) {
  return Math.max(Math.min(0, windowWidth - WINDOW_GAP - (left + width)), WINDOW_GAP - left);
}
