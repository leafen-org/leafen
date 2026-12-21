// The screens open now with no page editor of their own that keep what is
// changed on them for ⌘Z (surfaceUndo.ts), by the keys their histories go by:
// "내 작업" or People while it is drawn, and, for the home, the library and
// every other screen, which keep none, the app's frame's, made with the first
// change there.

/** The app's frame's own, for a screen that keeps no history itself. */
export const FRAME_SURFACE = "screen";

const open: string[] = [];
let openFrame: (() => void) | null = null;

/** Holds a screen open by its key, until what it gives is called. */
export function holdSurface(key: string) {
  open.push(key);
  return () => {
    const at = open.lastIndexOf(key);
    if (at >= 0) open.splice(at, 1);
  };
}

/** How the app's frame's history is made (surfaceUndo.ts). */
export function makeFrameHistoryBy(make: () => void) { openFrame = make; }

/** The screen whose history takes a change made now, where no page is open. */
export function surfaceOpenNow(): string | null {
  const own = open.filter((key) => key !== FRAME_SURFACE).at(-1);
  if (own) return own;
  if (!open.length) openFrame?.();
  return open.at(-1) ?? null;
}
