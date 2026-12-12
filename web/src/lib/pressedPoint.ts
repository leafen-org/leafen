import type { PopoverRect } from "./popoverPlacement";

/**
 * Where a pointer pressed, which a menu the press opens hangs from
 * (placeAtPoint): the pixel under the pointer, a 1px box, the menu whole —
 * its top 1px under the point where it fits under it, else its bottom at the
 * point where it fits over it, else under it moved up into the window (a
 * database row's or a sidebar row's right click, a sidebar row's "⋯", a
 * synced block's head "⋯", the selection toolbar's "⋯"). A point
 * worked out from a box (a key's, a field's) is no press and stays where given.
 */
export type PressedPoint = { x: number; y: number; pressed: true };

export function pressedPoint(event: { clientX: number; clientY: number }): PressedPoint {
  return { x: event.clientX, y: event.clientY, pressed: true };
}

/** The box a press's menu hangs from: the pixel under the pointer. */
export function pressedBox(point: { x: number; y: number; contextElement?: Element }): PopoverRect {
  return { left: point.x, right: point.x, top: point.y, bottom: point.y + 1, contextElement: point.contextElement };
}
