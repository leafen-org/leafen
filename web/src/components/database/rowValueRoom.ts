import type { MouseEvent, PointerEvent } from "react";
import { readsRightToLeft } from "@/lib/readingDirection";
import { caretAtEndOfPressedText, cellOpensFromRoom } from "./tableCellKeys";
import styles from "./rowValueRoom.module.css";

// A page's property value is pressed from 4px into its cell, 6 before its words (`.rowPropertyValueInset`).
const ROOM_FROM = 4;

// The press that went down on a value's bare room: whether its value was being written then.
let pressed: { line: HTMLElement; written: boolean } | null = null;

/**
 * A press on the room a page's property value leaves in its line — before
 * and after it, over and under it — does what a press on the value does: a
 * text takes the caret at its end, the others open their editor or picker. A
 * narrow value, a number's "1", is easily missed by a few px, and its line did
 * nothing there. A checkbox's box is the whole line already, and a value read
 * alone, or worked out by Leafen, has no room to press.
 */
export function valueRoom(type: string, editable: boolean) {
  if (!editable || type === "checkbox" || !cellOpensFromRoom(type)) return { onPointerDown: caretAtEndOfPressedText };
  return {
    "data-value-room": type === "rich_text" ? "text" : "value",
    className: styles.room,
    onPointerDown(event: PointerEvent<HTMLElement>) {
      const line = event.currentTarget;
      pressed = event.button === 0 && event.target === line ? { line, written: line.contains(document.activeElement) } : null;
      caretAtEndOfPressedText(event);
    },
    onClick: openFromRoom,
  };
}

function openFromRoom(event: MouseEvent<HTMLElement>) {
  const line = event.currentTarget, press = pressed;
  pressed = null;
  // Not words chosen by a drag that let go here.
  if (press?.line !== line || event.target !== line || event.defaultPrevented) return;
  const { left, right } = line.getBoundingClientRect();
  if ((readsRightToLeft(line) ? right - event.clientX : event.clientX - left) < ROOM_FROM) return;
  const value = line.firstElementChild;
  if (!(value instanceof HTMLElement)) return;
  if (value.isContentEditable) {
    writeIn(value, press.written ? event.clientY : null);
    return;
  }
  // One whose own field the press closed stays closed.
  if (!press.written) (value.querySelector<HTMLElement>('[role="group"], [aria-haspopup]') ?? value).click();
}

// The caret at the text's end, or in one being written on the line pressed beside.
function writeIn(field: HTMLElement, y: number | null) {
  field.focus({ preventScroll: true });
  const selection = window.getSelection();
  const { left, right } = field.getBoundingClientRect();
  const beside = y === null ? null : document.caretRangeFromPoint?.(readsRightToLeft(field) ? right - 1 : left + 1, y);
  if (beside && field.contains(beside.startContainer)) selection?.collapse(beside.startContainer, beside.startOffset);
  else {
    selection?.selectAllChildren(field);
    selection?.collapseToEnd();
  }
}
