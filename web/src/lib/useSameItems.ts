import { useRef } from "react";

/**
 * A list made again with the same items, kept as drawn: what is made anew at
 * each drawing from what didn't change — a view's columns and their settings,
 * a timeline's table's lines — is the list it was, and what is worked out from
 * it or drawn with it is so again only once an item differs.
 */
export function useSameItems<T>(items: readonly T[]): readonly T[] {
  const kept = useRef(items);
  const last = kept.current;
  if (last !== items && (last.length !== items.length || items.some((item, index) => item !== last[index]))) kept.current = items;
  return kept.current;
}
