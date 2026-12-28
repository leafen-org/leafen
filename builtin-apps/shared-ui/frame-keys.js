// Whether the keys go to the screen's frame. Leafen gives an editor's frame the
// focus as its window shows; a browser that runs the frame in a process of its
// own tells it so only as the first key comes, and until then the page inside
// says it has no focus. An editor that waited for that word put its caret
// where it belongs only after the first letter, which found nothing to go to
// and was lost. So Leafen tells the screen too, as it gives the focus
// (web AppFileOpener.tsx), and the editor has its place ready for the first key.
// Putting it there takes the focus from nothing in Leafen around the frame,
// wherever that has gone since.
let given = false;
const waiting = new Set();
// What the person typed over the window before this screen was there to have the
// keys, which Leafen kept (web useTypedToFrame.ts) and tells just before them;
// and, `late`, a key that still came to the window right after.
let typed = null, takeTyped = null;

addEventListener("message", (event) => {
  if (event.source !== window.parent) return;
  if (event.data?.leafenFrame === "typed" && Array.isArray(event.data.kept)) {
    if (takeTyped) takeTyped(event.data.kept, event.data.late === true);
    else (typed ??= []).push(...event.data.kept);
  }
  if (event.data?.leafenFrame !== "focus") return;
  given = true;
  for (const tell of waiting) tell();
});
// A key that comes here says so itself, before the browser does: one pressed as the frame was given the focus came before
// Leafen's word of it, and was let go of. From then on, the browser's own word is right.
addEventListener("keydown", (event) => { given ||= event.isTrusted; }, true);
addEventListener("blur", (event) => { if (event.target === window) given = false; });

/** Whether what is typed comes to this screen. */
export const hasKeys = () => given || document.hasFocus();

/**
 * Hands `take` what was typed before the screen had the keys, as shared-web's keptKeys.js keeps it — nothing, where Leafen
 * says that nothing was —, and what came to the window late.
 */
export function whenTyped(take) {
  takeTyped = take;
  if (typed) take(typed.splice(0), false);
}

/** Calls `tell` each time Leafen gives the frame the focus. */
export const whenGivenKeys = (tell) => void waiting.add(tell);
