// What a thing was and what it is now, one after the other: "Reader → Editor".
import { aheadArrow, readsFromRight } from "./readingSides";

/**
 * The steps from one value to the next in a line, an arrow between them. On a screen read from the right the first stands at the
 * right and the arrow points left; each is set apart (U+2068 … U+2069), or two names in Latin letters would stand from the left
 * around an arrow that points back at the first; and the line is marked (U+200F) as read from the right, for the names say nothing
 * of its way. With no first, the arrow leads to the next alone.
 */
export function fromTo(...steps: string[]): string {
  const arrow = ` ${aheadArrow()} `;
  return readsFromRight() ? `\u200f${steps.map((step) => step && `\u2068${step}\u2069`).join(arrow).trim()}` : steps.join(arrow).trim();
}
