import type { Dispatch, SetStateAction } from "react";
import { placeChoice } from "./blockOccurrences";
import type { EditorSelection } from "./editorRuntimeTypes";
import { caretBesideLine } from "./caretBesideLine";
import { dropTextRangeIn, editorRootOf } from "./editorScope";

/**
 * A press on the gap between two columns that drags nothing chooses their
 * list, the whole list washed as chosen and a letter typed next going
 * nowhere; it once chose nothing, the caret staying where it
 * had been. Chosen, the list leaves no caret, as a block a press chooses
 * (BlockFrame). A press in a column's room under its blocks goes to the
 * column's end (columnRoomPress).
 */
export function chooseListFromGap(gap: HTMLElement, listId: string | null, setSelection: Dispatch<SetStateAction<EditorSelection>>) {
  if (!listId) return;
  const at = gap.closest<HTMLElement>("[data-native-column-list]")?.dataset.nativeOccurrence || listId;
  setSelection(placeChoice(new Set([listId]), [[listId, at]]));
  if (document.activeElement instanceof HTMLElement && document.activeElement.isContentEditable) document.activeElement.blur();
  dropTextRangeIn(editorRootOf(gap));
}

// A line's text boxes, or its own box where it holds no text.
function textBoxes(line: HTMLElement): DOMRect[] {
  const boxes: DOMRect[] = [];
  const walker = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const range = document.createRange();
    range.selectNodeContents(node);
    boxes.push(...[...range.getClientRects()].filter((box) => box.width > 0 && box.height > 0));
  }
  return boxes.length ? boxes : [line.getBoundingClientRect()];
}

const away = (box: DOMRect, x: number, y: number) => Math.hypot(
  x < box.left ? box.left - x : x > box.right ? x - box.right : 0,
  y < box.top ? box.top - y : y > box.bottom ? y - box.bottom : 0);

/**
 * A right press on the gap between two columns drags nothing and chooses
 * nothing: the blocks chosen are let go, no menu opens, and the caret goes to
 * the columns' text nearest the press, as a press beside that text puts it —
 * the start of a line just right of the gap, the end of one just left of it.
 * Another button than the main one or the right does nothing there.
 */
export function letGoFromGap(gap: HTMLElement, point: { x: number; y: number }, button: number,
  setSelection: Dispatch<SetStateAction<EditorSelection>>) {
  if (button !== 2) return;
  setSelection((chosen) => chosen.size ? new Set() : chosen);
  const list = gap.closest<HTMLElement>("[data-native-column-list]");
  const lines = [...list?.querySelectorAll<HTMLElement>(".node-nativeText, .node-nativeCode") ?? []]
    .filter((line) => line.isConnected && !line.querySelector(".node-nativeText, .node-nativeCode") && line.getClientRects().length > 0);
  const nearest = lines.flatMap((line) => textBoxes(line).map((box) => ({ line, box, away: away(box, point.x, point.y) })))
    .sort((one, other) => one.away - other.away)[0];
  // Across from the press on that text's line.
  if (nearest) caretBesideLine(nearest.line, { x: point.x, y: (nearest.box.top + nearest.box.bottom) / 2 });
}
