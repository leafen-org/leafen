import type { MouseEvent } from "react";
import { startOf } from "@leafen/shared-web/readingSides";

/** Where a menu a button asks for opens: at the pointer — `below` it by so much —, or under the button when a key pressed it. */
export function pointOf(event: MouseEvent, below = 0): { x: number; y: number } {
  if (event.detail > 0) return { x: event.clientX, y: event.clientY + below };
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  return { x: startOf(box), y: box.bottom + 4 };
}
