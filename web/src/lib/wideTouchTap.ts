import { phoneScreen, touchScreen } from "./screenKind";

/** A touch screen wider than a phone's: a tablet's, an opened fold's. */
export const wideTouchScreen = () => touchScreen() && !phoneScreen();

// A press held this long is a long press, not a tap.
const LONG_PRESS_MS = 500;
// A finger that moved this far was dragging or scrolling, not tapping.
const TAP_SLOP_PX = 10;

/** Where and when a finger's press began. */
export type FingerDown = { pointer: number; x: number; y: number; at: number };

export function fingerDown(event: PointerEvent): FingerDown {
  return { pointer: event.pointerId, x: event.clientX, y: event.clientY, at: event.timeStamp };
}

/** Whether a finger lifted at `up` made a tap: short and still, not a long press or a drag. */
export function fingerTapped(down: FingerDown, up: PointerEvent) {
  return down.pointer === up.pointerId && up.timeStamp - down.at < LONG_PRESS_MS
    && Math.hypot(up.clientX - down.x, up.clientY - down.y) < TAP_SLOP_PX;
}

/**
 * Where an iPhone's or iPad's tap puts the caret in a line being written,
 * `offset` the place under the finger: within a word (or a run of spaces),
 * at its start when the finger was on its first letter, else at its end; at
 * the line's end, there. A tap the page places itself (into a field, from a
 * field) follows it, so the caret lands where the system would have put it.
 */
export function tappedWordEdge(text: string, offset: number) {
  if (offset >= text.length || typeof Intl.Segmenter !== "function") return offset;
  const word = new Intl.Segmenter(undefined, { granularity: "word" }).segment(text).containing(offset);
  if (!word) return offset;
  return offset - word.index <= 1 ? word.index : word.index + word.segment.length;
}
