/**
 * The picture view's zoom and its shift: the zoom in percent from 50 to 200, and the shift a translation in
 * the window's pixels laid before the zoom (translate, then scale about the
 * picture's middle, which stands at the window's middle).
 */
export const minimumZoom = 50;
export const maximumZoom = 200;
export const zoomStep = 50;

export type PictureShift = { x: number; y: number };
export const unshifted: PictureShift = { x: 0, y: 0 };

export function heldZoom(zoom: number) {
  return Math.max(minimumZoom, Math.min(maximumZoom, zoom));
}

/** A press on the picture: under 100% to 100%, under 150% to 150%, and back to 100% from any more (120 → 150, 160 → 100). */
export function pressedZoom(zoom: number) {
  return zoom < 100 ? 100 : zoom < 150 ? 150 : 100;
}

/**
 * The zoom buttons and keys go to the next half step at least a quarter
 * step away (160% out to 100%, 180% in to 200%).
 */
export function zoomedIn(zoom: number) {
  let to = Math.floor((zoom + zoomStep) / zoomStep) * zoomStep;
  if (to - zoom < zoomStep / 2) to += zoomStep;
  return heldZoom(to);
}
export function zoomedOut(zoom: number) {
  let to = Math.ceil((zoom - zoomStep) / zoomStep) * zoomStep;
  if (zoom - to < zoomStep / 2) to -= zoomStep;
  return heldZoom(to);
}

/**
 * The shift is held within a quarter of the window each way at every zoom,
 * (360 and 180.75 at 1440×723, at 150% and 200%, for a picture
 * filling the view and a 400px one alike).
 */
export function heldShift(shift: PictureShift): PictureShift {
  const x = window.innerWidth / 4, y = window.innerHeight / 4;
  return { x: Math.max(-x, Math.min(x, shift.x)), y: Math.max(-y, Math.min(y, shift.y)) };
}

/**
 * A press zooms toward where it lands: the shift is (the window's middle −
 * the press) × (z − 1) / z (a press at (1100, 600) to 150%
 * shifts it −126.67, −79.5; one at (300, 200) 140, 53.83), and none at 100%
 * or under.
 */
export function pressedShift(zoom: number, x: number, y: number): PictureShift {
  if (zoom <= 100) return unshifted;
  const toward = (zoom / 100 - 1) / (zoom / 100);
  return heldShift({ x: (window.innerWidth / 2 - x) * toward, y: (window.innerHeight / 2 - y) * toward });
}

/**
 * A wheel over the view: with Control (a trackpad's pinch) it
 * zooms 0.4% a pixel, with Command 0.2%, the shift kept; else it moves a
 * zoomed picture the wheel's way, and nothing at 100% or under.
 */
export function wheelZoomBy(event: Pick<WheelEvent, "ctrlKey" | "metaKey" | "deltaX" | "deltaY">) {
  if (!event.ctrlKey && !event.metaKey) return null;
  return (event.ctrlKey ? -0.4 : -0.2) * (event.deltaY || event.deltaX);
}
