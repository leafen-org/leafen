import type { MouseEvent } from "react";

/** Where a menu a button asks for opens: at the pointer, or under the button when a key pressed it. */
export function pointOf(event: MouseEvent): { x: number; y: number } {
  if (event.detail > 0) return { x: event.clientX, y: event.clientY };
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  return { x: box.left, y: box.bottom + 4 };
}
