/**
 * Where a property stands in the order its database's API lists them, by
 * their public IDs, as the server marks each one it reads (publicOrder); one
 * not marked yet stands after them.
 */
export function publicOrderOf(property: object) {
  const place = (property as { publicOrder?: unknown }).publicOrder;
  return typeof place === "number" ? place : Number.MAX_SAFE_INTEGER;
}

/**
 * Orders properties as their API lists them: the order a view's
 * first property of a kind in — a new or API-made board's group, a
 * calendar's or timeline's date, a chart's X axis, a new list's shown
 * property — and the fallback of a view whose property went, neither their
 * names' nor their columns' order. Those marked alike keep the order given.
 */
export function inPublicOrder<T extends object>(properties: readonly T[]): T[] {
  return [...properties].sort((left, right) => publicOrderOf(left) - publicOrderOf(right));
}
