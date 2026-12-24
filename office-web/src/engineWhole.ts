// When an editor's engine is shown whole, its own title bar and ribbon with it, and not under the page's
// bar (Editor.tsx's `cropped`): while a slideshow plays, its File screen shows, or one of its own windows
// is up. The engine puts a window of its own in the middle of its whole canvas, whose top the page's bar
// stands over, so one taller than what shows under the bar had its title, its close and its tabs there —
// a spreadsheet's Format Cells and Insert Function, a presentation's Symbol, in a laptop's window. Shown
// whole, all of it is there, and the page's bar is back as it closes; the page's menus and toolbar
// aren't used while one is up. The spreadsheet and the presentations tell which of their windows is up;
// the word processor on the web doesn't, and its stay as they are.
import type { EngineControl, Kind } from "./engine";
import { coverAround } from "./engineCover";

/**
 * Tells `cropped` whether the engine is shown under the page's bar, now and then and soon after a key or
 * a press that may open or close one of its windows, and keeps its ribbon folded there; a slideshow over
 * the screen (`stage`, full screen) leaves it with the show, and the show ends as the full screen is left: a
 * browser keeps the Escape that leaves it to itself, and the show went on in the page's window till another.
 * Answers what stops it.
 */
export function watchWhole(control: EngineControl, stage: () => HTMLElement | null, cropped: (now: boolean) => void, kind: Kind | null = null): () => void {
  let live = true;
  // A slideshow seen playing: the full screen goes with it once it ends. A show still starting, and the full
  // screen the person asked for alone (View › Full screen), keep it: it was taken away at once, before the show
  // had begun and as soon as View › Full screen had been pressed.
  let played = false;
  const look = async () => {
    const seen = await control.uiInspect().catch(() => null);
    if (!seen || !live) return;
    // Word's engine lists its open dialogs (on the web, that a modal one is open) instead.
    const under = !(seen.showing || seen.backstage || seen.ui?.backstage || seen.dialog || seen.dialogs?.length);
    cropped(under);
    // Shown whole for one of its windows, its own bars around the window are covered (engineCover.ts).
    coverAround(stage(), kind, under || seen.showing ? null : seen);
    // Its ribbon stays folded under the bar, whose rows are cut away with it: pressed open meanwhile, as shown whole, it is folded again.
    if (under && seen.ui?.ribbonCollapsed === false) void control.request("ui.set", { ribbonCollapsed: true }).catch(() => undefined);
    const shown = stage();
    if (seen.showing) played = true;
    else if (played) {
      played = false;
      if (shown && document.fullscreenElement === shown) void document.exitFullscreen().catch(() => undefined);
    }
  };
  const every = window.setInterval(() => void look(), 400);
  const timers = new Set<number>();
  // A letter typed opens or closes none; a key with a modifier, a function key, Enter or Escape may, as a press may.
  const soon = (event: Event) => {
    if (event instanceof KeyboardEvent && event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) return;
    for (const wait of [20, 60, 200]) {
      const timer = window.setTimeout(() => (timers.delete(timer), void look()), wait);
      timers.add(timer);
    }
  };
  // Whether the stage has the screen, as a show over it starts there.
  let over = false;
  const turned = () => {
    const was = over;
    over = document.fullscreenElement !== null && document.fullscreenElement === stage();
    if (was && !over) void control.uiInspect().then((seen) => seen.showing && control.execute("show.end")).catch(() => undefined);
  };
  document.addEventListener("fullscreenchange", turned);
  window.addEventListener("keydown", soon, true);
  window.addEventListener("pointerup", soon, true);
  return () => {
    live = false;
    coverAround(stage(), kind, null);
    document.removeEventListener("fullscreenchange", turned);
    window.clearInterval(every);
    for (const timer of timers) window.clearTimeout(timer);
    window.removeEventListener("keydown", soon, true);
    window.removeEventListener("pointerup", soon, true);
  };
}

/**
 * Starts a slideshow over the screen (`stage`, full screen): the show once the full screen is in, or refused. Begun
 * while the screen was still going full, the show had a Mac's WebKit never get there and leave the page out of its
 * window (the Leafen app's window lost its page).
 */
export function showWhole(stage: HTMLElement | null, start: () => void): void {
  const full = stage?.requestFullscreen?.();
  if (full) void full.then(start, start);
  else start();
}
