/**
 * What a screen reader hears of a width handle (a separator dragged or moved
 * with the arrow keys): where the width stands between its narrowest and its
 * widest, in hundredths, from 0 to 100 — the sidebar's, a side peek's and the
 * inbox panel's alike.
 */
export function widthHandleValues(width: number, narrowest: number, widest: number) {
  const share = (width - narrowest) / (widest - narrowest || 1);
  return { "aria-valuemin": 0, "aria-valuemax": 100, "aria-valuenow": Math.round(Math.min(1, Math.max(0, share)) * 100) };
}
