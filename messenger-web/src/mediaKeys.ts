// A clip's keys ("Media" in the shortcuts): Space plays or pauses it, M mutes
// or unmutes it, J slows it down and L speeds it up by a step of its speeds.
// Heard where it plays in a message, and over the file window's (whose ← → go
// to the file before or after, ViewerFrame.tsx).

/** The speeds a clip plays at (ClipPlayer.tsx's menu). */
export const SPEEDS = [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2];

/** Does what the key asks of the clip; whether it was one of its keys. A
 * button or a field keeps its own Space. */
export function mediaKey(event: KeyboardEvent, media: HTMLMediaElement | null | undefined): boolean {
  if (!media || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey || event.isComposing) return false;
  const target = event.target instanceof Element ? event.target : null;
  if (target?.closest("input, textarea, select, [contenteditable=true]")) return false;
  const key = event.code;
  if (key === "Space") {
    if (target?.closest("button, a[href]")) return false;
    if (media.paused) void media.play().catch(() => undefined);
    else media.pause();
  } else if (key === "KeyM") media.muted = !media.muted;
  else if (key === "KeyJ" || key === "KeyL") {
    const at = SPEEDS.indexOf(media.playbackRate);
    const step = key === "KeyJ" ? -1 : 1;
    media.playbackRate = SPEEDS[Math.min(Math.max((at < 0 ? SPEEDS.indexOf(1) : at) + step, 0), SPEEDS.length - 1)];
  } else return false;
  return true;
}
