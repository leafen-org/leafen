import type { KeyboardEvent } from "react";
import { inlineEndKey, inlineStartKey } from "@/lib/readingDirection";

const STEP = 12;

/**
 * The width a column head's resize handle asks for at a key, as its label
 * says: the arrow toward the reading direction's end widens the column by a
 * step, the other narrows it, Shift makes the step four times as long, and
 * Home puts back `unresized`, the width of a column nobody resized. Null at
 * any other key.
 */
export function columnWidthAfterKey(event: KeyboardEvent<HTMLElement>, width: number, unresized: number): number | null {
  if (event.key === "Home") return unresized;
  const way = event.key === inlineEndKey(event.currentTarget) ? 1 : event.key === inlineStartKey(event.currentTarget) ? -1 : 0;
  return way ? width + way * STEP * (event.shiftKey ? 4 : 1) : null;
}
