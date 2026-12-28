/**
 * Moves a fixed element drawn with the window's own `left` and `top` to where
 * they are in the window. Inside a box that a transform places or a
 * containment keeps — a page opened beside another, over it or whole — a
 * fixed element is laid from that box's corner, not the window's: the line a
 * drag lands on stood 650px off, out of the window, on a page opened beside.
 * Asked of the element as it is drawn, so it holds whatever box it is in, and
 * before it is painted (a layout effect), each time it is drawn.
 */
export function putFixedInWindow(element: HTMLElement | null, box: { left: number; top: number }) {
  if (!element) return;
  const drawn = element.getBoundingClientRect(), x = box.left - drawn.left, y = box.top - drawn.top;
  if (Math.abs(x) >= 0.05) element.style.left = `${(Number.parseFloat(element.style.left) || 0) + x}px`;
  if (Math.abs(y) >= 0.05) element.style.top = `${(Number.parseFloat(element.style.top) || 0) + y}px`;
}
