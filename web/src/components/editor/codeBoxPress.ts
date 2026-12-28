import type { MouseEvent } from "react";
import { pressedByFinger } from "@/lib/lastPress";
import { togglesBlockChoice } from "./blockChoiceTogglePress";
import { caretBlockIn } from "./caretShiftPress";
import { editorRootOf } from "./editorScope";

type Point = { x: number; y: number };

/**
 * What a press in a code block's box, off the text the editor draws there,
 * is on: the bar its long lines scroll by ("bar"); the block itself
 * ("block") — the room between the box's edge and the start of its lines, or
 * a press that takes the block in with others; or its words, at the point of
 * them nearest the press, its colored copy's and the room past its lines'
 * ends and under them alike.
 */
export type CodeBoxPress = "bar" | "block" | Point;

/**
 * `lines` is what scrolls with the code in it, the room around it the box's
 * own; `reads` the side the code's lines start on; `typing` whether the caret
 * is in this code.
 */
export function codeBoxPress(event: MouseEvent<HTMLElement>, lines: HTMLElement, reads: "ltr" | "rtl", typing: boolean): CodeBoxPress {
  const box = lines.getBoundingClientRect();
  const left = box.left + lines.clientLeft, top = box.top + lines.clientTop;
  const right = left + lines.clientWidth, bottom = top + lines.clientHeight;
  const { clientX: x, clientY: y } = event;
  if (event.target === lines && y >= bottom) return "bar";
  // A finger's tap anywhere on a line's block puts the caret in its text (BlockFrame).
  if (!pressedByFinger() && (reads === "rtl" ? x > right : x < left)) return "block";
  // Shift from the caret's block to this one, and ⌘⇧ with blocks chosen, choose blocks here as on any block's text; with
  // the caret in this code both take its words.
  if (!typing && (togglesBlockChoice(event) || event.button === 0 && event.shiftKey && caretBlockIn(editorRootOf(lines)))) return "block";
  return { x: Math.min(Math.max(x, left + 1), right - 1), y: Math.min(Math.max(y, top + 1), bottom - 1) };
}
